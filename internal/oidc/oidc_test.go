package oidc

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"eoi/internal/authn"
)

type memorySessions struct {
	mu   sync.Mutex
	data map[string]authn.SessionRecord
}

func (m *memorySessions) CreateSession(_ context.Context, rec authn.SessionRecord) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.data == nil {
		m.data = map[string]authn.SessionRecord{}
	}
	raw, _ := authn.NewOpaqueToken()
	m.data[raw] = rec
	return raw, nil
}

func (m *memorySessions) LookupSession(_ context.Context, raw string) (*authn.Principal, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.data[raw]
	if !ok {
		return nil, authn.ErrUnauthenticated
	}
	return authn.SessionPrincipal(rec), nil
}

func (m *memorySessions) RevokeSession(_ context.Context, raw string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.data, raw)
	return nil
}

func TestDisabledAuthEndpoints(t *testing.T) {
	h, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h.Handler())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/auth/config")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("config status = %d", resp.StatusCode)
	}
	var cfg map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&cfg); err != nil {
		t.Fatal(err)
	}
	if cfg["enabled"] != false {
		t.Fatalf("disabled config = %+v", cfg)
	}

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/auth/session", nil)
	req.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "stale-session"})
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("disabled session status = %d", resp.StatusCode)
	}
	if contentType := resp.Header.Get("Content-Type"); !strings.Contains(contentType, "application/json") {
		t.Fatalf("disabled session content type = %s", contentType)
	}

	req, _ = http.NewRequest(http.MethodPost, srv.URL+"/auth/logout", nil)
	req.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "stale-session"})
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("disabled logout status = %d", resp.StatusCode)
	}

	resp, err = http.Get(srv.URL + "/auth/oidc/start")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("disabled start status = %d", resp.StatusCode)
	}
}

func TestAuthorizationCodeFlow(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var server *httptest.Server
	var nonceMu sync.Mutex
	nonce := ""
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"issuer": server.URL, "authorization_endpoint": server.URL + "/authorize",
				"token_endpoint": server.URL + "/token", "jwks_uri": server.URL + "/jwks",
				"code_challenge_methods_supported": []string{"S256"},
			})
		case "/jwks":
			n := base64.RawURLEncoding.EncodeToString(key.PublicKey.N.Bytes())
			e := base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.PublicKey.E)).Bytes())
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{"kty": "RSA", "kid": "k1", "use": "sig", "alg": "RS256", "n": n, "e": e}}})
		case "/token":
			if err := r.ParseForm(); err != nil {
				http.Error(w, "bad form", 400)
				return
			}
			if r.Form.Get("code") != "good-code" || r.Form.Get("code_verifier") == "" {
				http.Error(w, "bad code", 400)
				return
			}
			nonceMu.Lock()
			n := nonce
			nonceMu.Unlock()
			claims := map[string]any{
				"iss": server.URL, "aud": "eoi-client", "sub": "user-1", "nonce": n,
				"tenant_id": "tenant_demo", "preferred_username": "alice", "roles": []string{"admin"},
				"exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix(),
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"id_token": sign(t, key, claims), "token_type": "Bearer", "access_token": "a"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	discovery, err := authn.DiscoverOIDC(t.Context(), server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	keys, err := authn.NewRemoteJWKSet(discovery.JWKSURI, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	store := &memorySessions{}
	h, err := New(Config{
		Enabled: true, Discovery: discovery, ClientID: "eoi-client", ClientSecret: "secret",
		RedirectURL: server.URL + "/auth/oidc/callback", StateSecret: []byte("0123456789abcdef0123456789abcdef"),
		Store: store, Keys: keys, DefaultTenant: "tenant_demo", SessionTTL: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	handler := httptest.NewServer(h.Handler())
	defer handler.Close()

	jar, _ := newJar()
	client := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	startURL := handler.URL + "/auth/oidc/start?tenant=tenant_demo&return=/ui/"
	resp, err := client.Get(startURL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("start status = %d", resp.StatusCode)
	}
	loc, _ := url.Parse(resp.Header.Get("Location"))
	state := loc.Query().Get("state")
	nonce = loc.Query().Get("nonce")
	nonceMu.Lock()
	nonce = loc.Query().Get("nonce")
	nonceMu.Unlock()
	if state == "" || loc.Query().Get("code_challenge") == "" {
		t.Fatalf("authorization URL lacks state/PKCE: %s", loc)
	}
	resp, err = client.Get(handler.URL + "/auth/oidc/callback?code=good-code&state=" + url.QueryEscape(state))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("callback status = %d", resp.StatusCode)
	}
	resp, err = client.Get(handler.URL + "/auth/session")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("session status = %d", resp.StatusCode)
	}
	var session map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&session); err != nil {
		t.Fatal(err)
	}
	if session["tenant_id"] != "tenant_demo" || session["actor_id"] != "alice" {
		t.Fatalf("session = %+v", session)
	}
	if session["csrf"] == "" {
		t.Fatalf("session has no csrf token")
	}
}

func newJar() (http.CookieJar, error) {
	return newSimpleJar(), nil
}

type simpleJar struct {
	mu      sync.Mutex
	cookies map[string]*http.Cookie
}

func newSimpleJar() *simpleJar { return &simpleJar{cookies: map[string]*http.Cookie{}} }

func (j *simpleJar) SetCookies(_ *url.URL, cookies []*http.Cookie) {
	j.mu.Lock()
	defer j.mu.Unlock()
	for _, c := range cookies {
		if c.MaxAge < 0 {
			delete(j.cookies, c.Name)
			continue
		}
		j.cookies[c.Name] = c
	}
}

func (j *simpleJar) Cookies(_ *url.URL) []*http.Cookie {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := make([]*http.Cookie, 0, len(j.cookies))
	for _, c := range j.cookies {
		out = append(out, c)
	}
	return out
}

func sign(t *testing.T, key *rsa.PrivateKey, claims map[string]any) string {
	t.Helper()
	header, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": "k1", "typ": "JWT"})
	payload, _ := json.Marshal(claims)
	input := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload)
	digest := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return input + "." + base64.RawURLEncoding.EncodeToString(sig)
}
