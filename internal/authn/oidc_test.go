package authn

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestOIDCRoleClaimsDeduplicates(t *testing.T) {
	claims := map[string]any{
		"groups": []any{"admin", "admin"},
		"roles":  map[string]any{"realm_access": map[string]any{"roles": []any{"admin", "viewer"}}},
	}
	roles := OIDCRoleClaims(claims, []string{"groups", "roles.realm_access.roles"})
	if len(roles) != 2 || roles[0] != "admin" || roles[1] != "viewer" {
		t.Fatalf("roles = %#v", roles)
	}
}

func TestOIDCDiscoveryAndRemoteJWKSRotation(t *testing.T) {
	key1, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	key2, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	activeKeys := map[string]*rsa.PublicKey{"oidc-key-1": &key1.PublicKey}
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]string{
				"issuer":   server.URL,
				"jwks_uri": server.URL + "/jwks",
			})
		case "/jwks":
			mu.Lock()
			keys := make([]map[string]string, 0, len(activeKeys))
			for kid, pub := range activeKeys {
				keys = append(keys, rsaJWK(kid, pub))
			}
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": keys})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	jwksURL, err := ResolveOIDCJWKSURL(t.Context(), server.URL, server.Client())
	if err != nil {
		t.Fatalf("resolve discovery: %v", err)
	}
	if jwksURL != server.URL+"/jwks" {
		t.Fatalf("jwks url = %s", jwksURL)
	}
	set, err := NewRemoteJWKSet(jwksURL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	authenticator, err := NewJWTAuthenticator(JWTConfig{
		Issuer: server.URL, Audience: "eoi-api", Keys: set, RequireTenant: true, RequireActor: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	claims := map[string]any{
		"iss": server.URL, "aud": "eoi-api", "sub": "user-1",
		"tenant_id": "tenant_demo", "actor_id": "user-1", "actor_type": "human",
		"exp": time.Now().Add(time.Hour).Unix(),
	}
	request := httptest.NewRequest(http.MethodGet, "/c2c/v1/orders", nil)
	request.Header.Set("Authorization", "Bearer "+signOIDCRS256(t, "oidc-key-1", key1, claims))
	principal, err := authenticator.AuthenticatePrincipal(request)
	if err != nil {
		t.Fatalf("authenticate key 1: %v", err)
	}
	if principal.TenantID != "tenant_demo" || principal.ActorID != "user-1" || principal.Method == "" {
		t.Fatalf("principal = %+v", principal)
	}

	mu.Lock()
	activeKeys["oidc-key-2"] = &key2.PublicKey
	mu.Unlock()
	set.mu.Lock()
	set.fetchedAt = time.Now().Add(-2 * time.Minute)
	set.mu.Unlock()

	request = httptest.NewRequest(http.MethodGet, "/c2c/v1/orders", nil)
	request.Header.Set("Authorization", "Bearer "+signOIDCRS256(t, "oidc-key-2", key2, claims))
	if _, err := authenticator.AuthenticatePrincipal(request); err != nil {
		t.Fatalf("authenticate rotated key: %v", err)
	}

	badIssuer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{
			"issuer": "https://evil.example", "jwks_uri": "https://evil.example/jwks",
		})
	}))
	defer badIssuer.Close()
	if _, err := ResolveOIDCJWKSURL(t.Context(), badIssuer.URL, badIssuer.Client()); err == nil ||
		!strings.Contains(err.Error(), "issuer mismatch") {
		t.Fatalf("issuer mismatch err = %v", err)
	}
}

func rsaJWK(kid string, key *rsa.PublicKey) map[string]string {
	return map[string]string{
		"kty": "RSA", "kid": kid, "use": "sig", "alg": "RS256",
		"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
		"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
	}
}

func signOIDCRS256(t *testing.T, kid string, key *rsa.PrivateKey, claims map[string]any) string {
	t.Helper()
	header, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": kid, "typ": "JWT"})
	payload, _ := json.Marshal(claims)
	input := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload)
	digest := sha256.Sum256([]byte(input))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return input + "." + base64.RawURLEncoding.EncodeToString(signature)
}
