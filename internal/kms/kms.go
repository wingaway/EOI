// Package kms provides envelope encryption for provider credentials. Local
// mode keeps a versioned AES-256 key file; Vault mode delegates to Transit.
package kms

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Provider interface {
	Name() string
	Encrypt(ctx context.Context, plaintext []byte, aad string) (ciphertext, keyID string, err error)
	Decrypt(ctx context.Context, ciphertext, keyID, aad string) ([]byte, error)
}

type Rotator interface {
	Rotate(ctx context.Context) (string, error)
}

type Local struct {
	mu     sync.RWMutex
	path   string
	active string
	keys   map[string][]byte
}

type localFile struct {
	Active string            `json:"active"`
	Keys   map[string]string `json:"keys"`
}

func LoadLocal(path string, autoInit bool) (*Local, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("local KMS key file is required")
	}
	l := &Local{path: path, keys: map[string][]byte{}}
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) && autoInit {
		if _, err := l.Rotate(context.Background()); err != nil {
			return nil, err
		}
		return l, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read KMS key file: %w", err)
	}
	var doc localFile
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("decode KMS key file: %w", err)
	}
	if doc.Active == "" || len(doc.Keys) == 0 {
		return nil, fmt.Errorf("KMS key file has no active key")
	}
	for id, encoded := range doc.Keys {
		key, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil || len(key) != 32 {
			return nil, fmt.Errorf("KMS key %s must be 32 bytes", id)
		}
		l.keys[id] = key
	}
	if _, ok := l.keys[doc.Active]; !ok {
		return nil, fmt.Errorf("KMS active key %s is missing", doc.Active)
	}
	l.active = doc.Active
	return l, nil
}

func (l *Local) Name() string { return "local" }

func (l *Local) Encrypt(_ context.Context, plaintext []byte, aad string) (string, string, error) {
	l.mu.RLock()
	key := l.keys[l.active]
	keyID := l.active
	l.mu.RUnlock()
	if len(key) != 32 {
		return "", "", fmt.Errorf("active KMS key is unavailable")
	}
	gcm, err := newGCM(key)
	if err != nil {
		return "", "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", "", err
	}
	out := gcm.Seal(nonce, nonce, plaintext, []byte(aad))
	return "local:" + keyID + ":" + base64.RawURLEncoding.EncodeToString(out), keyID, nil
}

func (l *Local) Decrypt(_ context.Context, ciphertext, keyID, aad string) ([]byte, error) {
	parts := strings.SplitN(ciphertext, ":", 3)
	if len(parts) != 3 || parts[0] != "local" {
		return nil, fmt.Errorf("unsupported local KMS ciphertext")
	}
	if keyID == "" {
		keyID = parts[1]
	}
	l.mu.RLock()
	key := l.keys[keyID]
	l.mu.RUnlock()
	if len(key) != 32 {
		return nil, fmt.Errorf("KMS key %s is unavailable", keyID)
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, err
	}
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	if len(raw) < gcm.NonceSize() {
		return nil, fmt.Errorf("ciphertext is truncated")
	}
	return gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], []byte(aad))
}

func (l *Local) Rotate(_ context.Context) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return "", err
	}
	id := fmt.Sprintf("v%d", len(l.keys)+1)
	for {
		if _, exists := l.keys[id]; !exists {
			break
		}
		id += "x"
	}
	l.keys[id] = key
	l.active = id
	doc := localFile{Active: l.active, Keys: map[string]string{}}
	for k, v := range l.keys {
		doc.Keys[k] = base64.StdEncoding.EncodeToString(v)
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(l.path), 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(l.path, raw, 0o600); err != nil {
		return "", err
	}
	return id, nil
}

func (l *Local) KeyIDs() []string {
	l.mu.RLock()
	defer l.mu.RUnlock()
	ids := make([]string, 0, len(l.keys))
	for id := range l.keys {
		ids = append(ids, id)
	}
	return ids
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

type Vault struct {
	Address string
	Token   string
	KeyName string
	Mount   string
	Client  *http.Client
}

func NewVault(address, token, keyName string, client *http.Client) (*Vault, error) {
	u, err := url.Parse(strings.TrimRight(address, "/"))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("invalid Vault address")
	}
	if u.Scheme != "https" && !isLoopback(u.Hostname()) {
		return nil, fmt.Errorf("Vault must use https outside loopback")
	}
	if strings.TrimSpace(token) == "" || strings.TrimSpace(keyName) == "" {
		return nil, fmt.Errorf("Vault token and key name are required")
	}
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &Vault{Address: strings.TrimRight(address, "/"), Token: token, KeyName: keyName, Mount: "transit", Client: client}, nil
}

func (v *Vault) Name() string { return "vault" }

func (v *Vault) Encrypt(ctx context.Context, plaintext []byte, _ string) (string, string, error) {
	body, _ := json.Marshal(map[string]string{"plaintext": base64.StdEncoding.EncodeToString(plaintext)})
	var out struct {
		Data struct {
			Ciphertext string `json:"ciphertext"`
		} `json:"data"`
	}
	if err := v.do(ctx, http.MethodPost, "/v1/"+v.Mount+"/encrypt/"+url.PathEscape(v.KeyName), body, &out); err != nil {
		return "", "", err
	}
	if out.Data.Ciphertext == "" {
		return "", "", fmt.Errorf("Vault returned empty ciphertext")
	}
	return out.Data.Ciphertext, "vault:" + v.KeyName, nil
}

func (v *Vault) Decrypt(ctx context.Context, ciphertext, keyID, _ string) ([]byte, error) {
	body, _ := json.Marshal(map[string]string{"ciphertext": ciphertext})
	var out struct {
		Data struct {
			Plaintext string `json:"plaintext"`
		} `json:"data"`
	}
	if err := v.do(ctx, http.MethodPost, "/v1/"+v.Mount+"/decrypt/"+url.PathEscape(v.KeyName), body, &out); err != nil {
		return nil, err
	}
	return base64.StdEncoding.DecodeString(out.Data.Plaintext)
}

func (v *Vault) Rotate(ctx context.Context) (string, error) {
	if err := v.do(ctx, http.MethodPost, "/v1/"+v.Mount+"/keys/"+url.PathEscape(v.KeyName)+"/rotate", []byte("{}"), nil); err != nil {
		return "", err
	}
	return "vault:" + v.KeyName, nil
}

func (v *Vault) do(ctx context.Context, method, path string, body []byte, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, v.Address+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("X-Vault-Token", v.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := v.Client.Do(req)
	if err != nil {
		return fmt.Errorf("Vault request: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Vault status %d", resp.StatusCode)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return err
		}
	}
	return nil
}

func isLoopback(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	return host == "localhost" || host == "127.0.0.1" || host == "::1" || strings.HasPrefix(host, "127.")
}

func FromEnv() (Provider, error) {
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("EOI_KMS")))
	switch mode {
	case "", "local":
		return LoadLocal(os.Getenv("EOI_KMS_KEY_FILE"), strings.EqualFold(os.Getenv("EOI_KMS_AUTO_INIT"), "true"))
	case "vault":
		return NewVault(os.Getenv("EOI_VAULT_ADDR"), os.Getenv("EOI_VAULT_TOKEN"), os.Getenv("EOI_VAULT_KEY"), nil)
	case "aws":
		region := os.Getenv("EOI_AWS_REGION")
		if region == "" {
			region = os.Getenv("AWS_REGION")
		}
		return NewAWS(region, os.Getenv("EOI_AWS_KMS_KEY_ID"),
			os.Getenv("EOI_AWS_ACCESS_KEY_ID"), os.Getenv("EOI_AWS_SECRET_ACCESS_KEY"),
			os.Getenv("EOI_AWS_SESSION_TOKEN"), os.Getenv("EOI_AWS_KMS_ENDPOINT"), nil)
	default:
		return nil, fmt.Errorf("unsupported EOI_KMS %q", mode)
	}
}
