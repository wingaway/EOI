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
	"errors"
	"strings"
	"time"
)

// VerifyToken validates a JWT signature and standard claims without imposing
// tenant/actor policy. It is used by the API authenticator and by the OIDC
// authorization-code flow to verify an id_token.
func VerifyToken(ctx context.Context, token string, keys KeySet, issuer, audience string) (map[string]any, error) {
	return VerifyTokenAt(ctx, token, keys, issuer, audience, 30*time.Second, time.Now().UTC())
}

func VerifyTokenAt(ctx context.Context, token string, keys KeySet, issuer, audience string, skew time.Duration, now time.Time) (map[string]any, error) {
	if keys == nil {
		return nil, errors.New("JWT key set is required")
	}
	if token == "" || len(token) > maxJWTBytes {
		return nil, ErrUnauthenticated
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, ErrUnauthenticated
	}
	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, ErrUnauthenticated
	}
	var header struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
		Typ string `json:"typ"`
	}
	if err := json.Unmarshal(headerBytes, &header); err != nil {
		return nil, ErrUnauthenticated
	}
	if header.Alg != "HS256" && header.Alg != "RS256" {
		return nil, ErrUnauthenticated
	}
	key, err := keys.Key(ctx, header.Kid, header.Alg)
	if err != nil {
		return nil, ErrUnauthenticated
	}
	signingInput := parts[0] + "." + parts[1]
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, ErrUnauthenticated
	}
	switch header.Alg {
	case "HS256":
		secret, ok := key.([]byte)
		if !ok {
			return nil, ErrUnauthenticated
		}
		mac := hmac.New(sha256.New, secret)
		_, _ = mac.Write([]byte(signingInput))
		if !hmac.Equal(mac.Sum(nil), signature) {
			return nil, ErrUnauthenticated
		}
	case "RS256":
		publicKey, ok := key.(*rsa.PublicKey)
		if !ok {
			return nil, ErrUnauthenticated
		}
		digest := sha256.Sum256([]byte(signingInput))
		if err := rsa.VerifyPKCS1v15(publicKey, crypto.SHA256, digest[:], signature); err != nil {
			return nil, ErrUnauthenticated
		}
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, ErrUnauthenticated
	}
	var claims map[string]any
	decoder := json.NewDecoder(strings.NewReader(string(payloadBytes)))
	decoder.UseNumber()
	if err := decoder.Decode(&claims); err != nil {
		return nil, ErrUnauthenticated
	}
	if err := validateTokenTime(claims, now.UTC(), skew); err != nil {
		return nil, err
	}
	if strings.TrimSpace(issuer) != "" {
		got := claimString(claims, "iss")
		if got == "" || strings.TrimRight(got, "/") != strings.TrimRight(issuer, "/") {
			return nil, ErrUnauthenticated
		}
	}
	if strings.TrimSpace(audience) != "" && !claimAudienceContains(claims["aud"], audience) {
		return nil, ErrUnauthenticated
	}
	return claims, nil
}

func validateTokenTime(claims map[string]any, now time.Time, skew time.Duration) error {
	exp := claimTime(claims, "exp")
	if exp.IsZero() || now.After(exp.Add(skew)) {
		return ErrUnauthenticated
	}
	if nbf := claimTime(claims, "nbf"); !nbf.IsZero() && now.Before(nbf.Add(-skew)) {
		return ErrUnauthenticated
	}
	if iat := claimTime(claims, "iat"); !iat.IsZero() && now.Before(iat.Add(-skew)) {
		return ErrUnauthenticated
	}
	return nil
}

func tokenHash(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func ClaimString(claims map[string]any, key string) string { return claimString(claims, key) }

func ClaimStrings(claims map[string]any, key string) []string { return claimStrings(claims[key]) }

func ClaimStringsAtPath(claims map[string]any, path string) []string {
	parts := strings.Split(path, ".")
	var current any = claims
	for _, part := range parts {
		obj, ok := current.(map[string]any)
		if !ok {
			return nil
		}
		current, ok = obj[part]
		if !ok {
			return nil
		}
	}
	return claimStrings(current)
}
