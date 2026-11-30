package authn

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// KeySet resolves a verification key for a JWT. algorithm is HS256 or RS256.
type KeySet interface {
	Key(ctx context.Context, kid, algorithm string) (any, error)
	Close()
}

type staticKeySet struct {
	hmacSecret []byte
	rsaKeys    map[string]*rsa.PublicKey
	singleRSA  *rsa.PublicKey
}

func NewHMACKeySet(secret []byte) KeySet {
	return &staticKeySet{hmacSecret: append([]byte(nil), secret...)}
}

func NewRSAKeySet(keys map[string]*rsa.PublicKey) KeySet {
	set := &staticKeySet{rsaKeys: map[string]*rsa.PublicKey{}}
	for kid, key := range keys {
		if key == nil {
			continue
		}
		set.rsaKeys[kid] = key
		if len(keys) == 1 {
			set.singleRSA = key
		}
	}
	return set
}

func (s *staticKeySet) Key(_ context.Context, kid, algorithm string) (any, error) {
	switch algorithm {
	case "HS256":
		if len(s.hmacSecret) == 0 {
			return nil, fmt.Errorf("no HMAC key configured")
		}
		return s.hmacSecret, nil
	case "RS256":
		if kid != "" {
			if key, ok := s.rsaKeys[kid]; ok {
				return key, nil
			}
			if len(s.rsaKeys) == 1 {
				for _, key := range s.rsaKeys {
					return key, nil
				}
			}
			return nil, fmt.Errorf("unknown JWT key id %q", kid)
		}
		if s.singleRSA != nil {
			return s.singleRSA, nil
		}
		if len(s.rsaKeys) == 1 {
			for _, key := range s.rsaKeys {
				return key, nil
			}
		}
		return nil, fmt.Errorf("JWT key id is required when multiple RSA keys are configured")
	default:
		return nil, fmt.Errorf("unsupported JWT algorithm %q", algorithm)
	}
}

func (s *staticKeySet) Close() {}

func ParseRSAPublicKeyPEM(raw []byte) (*rsa.PublicKey, error) {
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, fmt.Errorf("public key is not PEM")
	}
	switch block.Type {
	case "PUBLIC KEY":
		key, err := x509.ParsePKIXPublicKey(block.Bytes)
		if err != nil {
			return nil, err
		}
		rsaKey, ok := key.(*rsa.PublicKey)
		if !ok {
			return nil, fmt.Errorf("PEM block is %T, want RSA public key", key)
		}
		return rsaKey, nil
	case "RSA PUBLIC KEY":
		return x509.ParsePKCS1PublicKey(block.Bytes)
	case "CERTIFICATE":
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, err
		}
		rsaKey, ok := cert.PublicKey.(*rsa.PublicKey)
		if !ok {
			return nil, fmt.Errorf("certificate public key is %T, want RSA", cert.PublicKey)
		}
		return rsaKey, nil
	default:
		return nil, fmt.Errorf("unsupported PEM block %q", block.Type)
	}
}

// RemoteJWKSet fetches an OIDC JWKS document and caches RSA keys.
type RemoteJWKSet struct {
	URL    string
	Client *http.Client
	TTL    time.Duration

	mu        sync.Mutex
	keys      map[string]*rsa.PublicKey
	single    *rsa.PublicKey
	fetchedAt time.Time
}

func NewRemoteJWKSet(endpoint string, client *http.Client) (*RemoteJWKSet, error) {
	parsed, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return nil, fmt.Errorf("invalid JWKS URL")
	}
	if parsed.Scheme != "https" && !isLoopbackHost(parsed.Hostname()) {
		return nil, fmt.Errorf("JWKS URL must use https outside loopback")
	}
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	return &RemoteJWKSet{URL: parsed.String(), Client: client, TTL: 5 * time.Minute}, nil
}

func (s *RemoteJWKSet) Key(ctx context.Context, kid, algorithm string) (any, error) {
	if algorithm != "RS256" {
		return nil, fmt.Errorf("remote JWKS only supports RS256, got %q", algorithm)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.keys != nil && time.Since(s.fetchedAt) < s.TTL {
		if key, ok := s.lookupLocked(kid); ok {
			return key, nil
		}
		if kid != "" && s.fetchedAt.Add(time.Minute).After(time.Now()) {
			return nil, fmt.Errorf("unknown JWT key id %q", kid)
		}
	}
	if err := s.fetchLocked(ctx); err != nil {
		return nil, err
	}
	if key, ok := s.lookupLocked(kid); ok {
		return key, nil
	}
	return nil, fmt.Errorf("unknown JWT key id %q", kid)
}

func (s *RemoteJWKSet) lookupLocked(kid string) (*rsa.PublicKey, bool) {
	if kid != "" {
		key, ok := s.keys[kid]
		return key, ok
	}
	if s.single != nil {
		return s.single, true
	}
	if len(s.keys) == 1 {
		for _, key := range s.keys {
			return key, true
		}
	}
	return nil, false
}

func (s *RemoteJWKSet) fetchLocked(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.URL, nil)
	if err != nil {
		return err
	}
	resp, err := s.Client.Do(req)
	if err != nil {
		return fmt.Errorf("fetch JWKS: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("fetch JWKS: status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("read JWKS: %w", err)
	}
	var doc struct {
		Keys []struct {
			Kty string `json:"kty"`
			Kid string `json:"kid"`
			Use string `json:"use"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return fmt.Errorf("decode JWKS: %w", err)
	}
	keys := map[string]*rsa.PublicKey{}
	var single *rsa.PublicKey
	for _, item := range doc.Keys {
		if item.Kty != "RSA" || (item.Use != "" && item.Use != "sig") {
			continue
		}
		n, err := base64.RawURLEncoding.DecodeString(item.N)
		if err != nil {
			continue
		}
		e, err := base64.RawURLEncoding.DecodeString(item.E)
		if err != nil {
			continue
		}
		key := &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
		if key.E < 3 || key.N.BitLen() < 2048 {
			continue
		}
		keys[item.Kid] = key
		if len(doc.Keys) == 1 {
			single = key
		}
	}
	if len(keys) == 0 {
		return fmt.Errorf("JWKS contains no usable RSA signing key")
	}
	s.keys = keys
	s.single = single
	s.fetchedAt = time.Now()
	return nil
}

func (s *RemoteJWKSet) Close() {}

func isLoopbackHost(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "localhost" || host == "127.0.0.1" || host == "::1" || host == "[::1]" {
		return true
	}
	return strings.HasPrefix(host, "127.")
}

// ResolveOIDCJWKSURL reads /.well-known/openid-configuration and returns the
// issuer's jwks_uri. The discovery document is not used as a trust anchor:
// the caller must still pin the expected issuer in JWTConfig.
func ResolveOIDCJWKSURL(ctx context.Context, issuer string, client *http.Client) (string, error) {
	issuer = strings.TrimRight(strings.TrimSpace(issuer), "/")
	parsed, err := url.Parse(issuer)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("invalid OIDC issuer")
	}
	if parsed.Scheme != "https" && !isLoopbackHost(parsed.Hostname()) {
		return "", fmt.Errorf("OIDC issuer must use https outside loopback")
	}
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, issuer+"/.well-known/openid-configuration", nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("fetch OIDC discovery: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("fetch OIDC discovery: status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("read OIDC discovery: %w", err)
	}
	var doc struct {
		Issuer  string `json:"issuer"`
		JWKSURI string `json:"jwks_uri"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return "", fmt.Errorf("decode OIDC discovery: %w", err)
	}
	if strings.TrimRight(doc.Issuer, "/") != issuer {
		return "", fmt.Errorf("OIDC discovery issuer mismatch")
	}
	if doc.JWKSURI == "" {
		return "", fmt.Errorf("OIDC discovery has no jwks_uri")
	}
	return doc.JWKSURI, nil
}
