package authn

import (
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func signHS256(t *testing.T, payload map[string]any, secret []byte) string {
	t.Helper()
	header, _ := json.Marshal(map[string]any{"alg": "HS256", "typ": "JWT"})
	body, _ := json.Marshal(payload)
	input := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(body)
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(input))
	return input + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func TestJWTHS256PrincipalAndTenantBinding(t *testing.T) {
	secret := []byte(strings.Repeat("s", 32))
	auth, err := NewJWTAuthenticator(JWTConfig{
		Issuer: "https://id.example.test", Audience: "eoi-api", Keys: NewHMACKeySet(secret),
	})
	if err != nil {
		t.Fatal(err)
	}
	token := signHS256(t, map[string]any{
		"iss": "https://id.example.test", "aud": "eoi-api", "sub": "user-42",
		"tenant_id": "tenant_demo", "actor_type": "human", "actor_id": "sales_01",
		"roles": []any{"sales_ops"}, "permissions": []any{"c2c:write"},
		"exp": time.Now().Add(time.Hour).Unix(),
	}, secret)
	req := httptest.NewRequest(http.MethodPost, "/c2c/v1/orders", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set(TenantHeader, "tenant_demo")
	principal, err := auth.AuthenticatePrincipal(req)
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	if principal.TenantID != "tenant_demo" || principal.ActorID != "sales_01" || principal.ActorType != "human" {
		t.Fatalf("principal = %+v", principal)
	}
	if !principal.HasRole("sales_ops") || !principal.Allows("c2c:write") {
		t.Fatalf("claims missing: %+v", principal)
	}

	req.Header.Set(TenantHeader, "tenant_other")
	if _, err := auth.AuthenticatePrincipal(req); err != ErrTenantForbidden {
		t.Fatalf("tenant mismatch err = %v, want ErrTenantForbidden", err)
	}
}

func TestJWTRejectsExpiredAndWrongAudience(t *testing.T) {
	secret := []byte(strings.Repeat("k", 32))
	auth, _ := NewJWTAuthenticator(JWTConfig{Audience: "eoi-api", Keys: NewHMACKeySet(secret)})
	base := map[string]any{
		"sub": "svc", "tenant_id": "tenant_demo", "actor_type": "business_software",
		"actor_id": "svc_1", "aud": "eoi-api", "exp": time.Now().Add(-time.Minute).Unix(),
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+signHS256(t, base, secret))
	if _, err := auth.AuthenticatePrincipal(req); err != ErrUnauthenticated {
		t.Fatalf("expired err = %v", err)
	}
	base["exp"] = time.Now().Add(time.Hour).Unix()
	base["aud"] = "other"
	req.Header.Set("Authorization", "Bearer "+signHS256(t, base, secret))
	if _, err := auth.AuthenticatePrincipal(req); err != ErrUnauthenticated {
		t.Fatalf("audience err = %v", err)
	}
}

func signRS256(t *testing.T, payload map[string]any, key *rsa.PrivateKey, kid string) string {
	t.Helper()
	header, _ := json.Marshal(map[string]any{"alg": "RS256", "typ": "JWT", "kid": kid})
	body, _ := json.Marshal(payload)
	input := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(body)
	digest := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, cryptoHash, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return input + "." + base64.RawURLEncoding.EncodeToString(sig)
}

var cryptoHash = crypto.SHA256

func TestJWTRS256AndRemoteJWKS(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	payload := map[string]any{
		"sub": "svc-1", "tenant_id": "tenant_demo", "actor_type": "business_software",
		"actor_id": "inventory.local", "aud": "eoi-api", "exp": time.Now().Add(time.Hour).Unix(),
	}
	// Static RSA key path.
	auth, err := NewJWTAuthenticator(JWTConfig{Audience: "eoi-api", Keys: NewRSAKeySet(map[string]*rsa.PublicKey{"k1": &key.PublicKey})})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+signRS256(t, payload, key, "k1"))
	if _, err := auth.AuthenticatePrincipal(req); err != nil {
		t.Fatalf("static RS256: %v", err)
	}

	// Remote JWKS path with key id lookup and cache.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := base64.RawURLEncoding.EncodeToString(key.PublicKey.N.Bytes())
		e := base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.PublicKey.E)).Bytes())
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]any{
			"kty": "RSA", "kid": "k1", "use": "sig", "alg": "RS256", "n": n, "e": e,
		}}})
	}))
	defer srv.Close()
	remote, err := NewRemoteJWKSet(srv.URL, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	auth, _ = NewJWTAuthenticator(JWTConfig{Audience: "eoi-api", Keys: remote})
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+signRS256(t, payload, key, "k1"))
	if _, err := auth.AuthenticatePrincipal(req); err != nil {
		t.Fatalf("remote JWKS: %v", err)
	}
}

func TestOIDCDiscoveryPinsIssuer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/openid-configuration" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"issuer": "http://" + r.Host, "jwks_uri": "http://" + r.Host + "/jwks"})
	}))
	defer srv.Close()
	url, err := ResolveOIDCJWKSURL(context.Background(), srv.URL, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	if url != srv.URL+"/jwks" {
		t.Fatalf("jwks url = %q", url)
	}
}
