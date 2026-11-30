package kms

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestLocalKMSRoundTripAndRotation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keys", "kms.json")
	l, err := LoadLocal(path, true)
	if err != nil {
		t.Fatal(err)
	}
	ciphertext, keyID, err := l.Encrypt(t.Context(), []byte("secret"), "tenant|provider|auth")
	if err != nil {
		t.Fatal(err)
	}
	plain, err := l.Decrypt(t.Context(), ciphertext, keyID, "tenant|provider|auth")
	if err != nil || string(plain) != "secret" {
		t.Fatalf("decrypt = %q err=%v", plain, err)
	}
	if _, err := l.Decrypt(t.Context(), ciphertext, keyID, "other"); err == nil {
		t.Fatal("AAD mismatch must fail")
	}
	oldID := keyID
	newID, err := l.Rotate(t.Context())
	if err != nil || newID == oldID {
		t.Fatalf("rotate id=%s err=%v", newID, err)
	}
	if _, err := l.Decrypt(t.Context(), ciphertext, oldID, "tenant|provider|auth"); err != nil {
		t.Fatalf("old key must remain decryptable: %v", err)
	}
	reloaded, err := LoadLocal(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reloaded.Decrypt(t.Context(), ciphertext, oldID, "tenant|provider|auth"); err != nil {
		t.Fatalf("reload lost old key: %v", err)
	}
}

func TestLocalKMSRejectsCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kms.json")
	if err := os.WriteFile(path, []byte(`{"active":"v1","keys":{"v1":"short"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadLocal(path, false); err == nil {
		t.Fatal("short key must be rejected")
	}
}

func TestVaultTransitAdapter(t *testing.T) {
	var seenToken string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenToken = r.Header.Get("X-Vault-Token")
		switch r.URL.Path {
		case "/v1/transit/encrypt/eoi":
			var in map[string]string
			_ = json.NewDecoder(r.Body).Decode(&in)
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]string{"ciphertext": "vault:v1:" + in["plaintext"]}})
		case "/v1/transit/decrypt/eoi":
			var in map[string]string
			_ = json.NewDecoder(r.Body).Decode(&in)
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]string{"plaintext": "c2VjcmV0"}})
		case "/v1/transit/keys/eoi/rotate":
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	v, err := NewVault(server.URL, "token", "eoi", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	cipher, keyID, err := v.Encrypt(t.Context(), []byte("secret"), "")
	if err != nil || keyID == "" || cipher == "" {
		t.Fatalf("encrypt cipher=%q id=%q err=%v", cipher, keyID, err)
	}
	plain, err := v.Decrypt(t.Context(), cipher, keyID, "")
	if err != nil || string(plain) != "secret" {
		t.Fatalf("decrypt = %q err=%v", plain, err)
	}
	if _, err := v.Rotate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if seenToken != "token" {
		t.Fatalf("token = %q", seenToken)
	}
}

func TestVaultRequiresHTTPSOutsideLoopback(t *testing.T) {
	if _, err := NewVault("http://vault.example.com", "t", "k", nil); err == nil {
		t.Fatal("non-loopback http must be rejected")
	}
}
