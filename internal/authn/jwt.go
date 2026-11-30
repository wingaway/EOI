package authn

import (
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const maxJWTBytes = 8 << 10

type JWTConfig struct {
	Issuer            string
	Audience          string
	ExpectedTenant    string
	Keys              KeySet
	ClockSkew         time.Duration
	Now               func() time.Time
	TenantClaim       string
	ActorClaim        string
	ActorTypeClaim    string
	RolesClaim        string
	PermissionsClaim  string
	RequireTenant     bool
	RequireActor      bool
	AllowedActorTypes []string
}

type JWTAuthenticator struct {
	cfg JWTConfig
}

func NewJWTAuthenticator(cfg JWTConfig) (*JWTAuthenticator, error) {
	if cfg.Keys == nil {
		return nil, fmt.Errorf("JWT key set is required")
	}
	if cfg.ClockSkew < 0 {
		return nil, fmt.Errorf("JWT clock skew must be non-negative")
	}
	if cfg.ClockSkew == 0 {
		cfg.ClockSkew = 30 * time.Second
	}
	if cfg.Now == nil {
		cfg.Now = func() time.Time { return time.Now().UTC() }
	}
	if cfg.TenantClaim == "" {
		cfg.TenantClaim = "tenant_id"
	}
	if cfg.ActorClaim == "" {
		cfg.ActorClaim = "actor_id"
	}
	if cfg.ActorTypeClaim == "" {
		cfg.ActorTypeClaim = "actor_type"
	}
	if cfg.RolesClaim == "" {
		cfg.RolesClaim = "roles"
	}
	if cfg.PermissionsClaim == "" {
		cfg.PermissionsClaim = "permissions"
	}
	if len(cfg.AllowedActorTypes) == 0 {
		cfg.AllowedActorTypes = []string{"human", "ai_agent", "business_software", "external_service", "physical_device"}
	}
	return &JWTAuthenticator{cfg: cfg}, nil
}

func (a *JWTAuthenticator) Authenticate(r *http.Request) error {
	_, err := a.AuthenticatePrincipal(r)
	return err
}

func (a *JWTAuthenticator) AuthenticatePrincipal(r *http.Request) (*Principal, error) {
	header := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if !strings.HasPrefix(header, prefix) {
		return nil, ErrUnauthenticated
	}
	token := strings.TrimSpace(strings.TrimPrefix(header, prefix))
	if token == "" || len(token) > maxJWTBytes {
		return nil, ErrUnauthenticated
	}
	principal, err := a.verify(r.Context(), token)
	if err != nil {
		return nil, err
	}
	headerTenant := strings.TrimSpace(r.Header.Get(TenantHeader))
	if headerTenant != "" && headerTenant != principal.TenantID {
		return nil, ErrTenantForbidden
	}
	if strings.TrimSpace(a.cfg.ExpectedTenant) != "" && strings.TrimSpace(a.cfg.ExpectedTenant) != principal.TenantID {
		return nil, ErrTenantForbidden
	}
	return principal, nil
}

func (a *JWTAuthenticator) HasAnyRole(roles ...string) bool {
	// JWT roles are request-scoped; this method exists only for compatibility
	// with the old static RoleAuthorizer seam and always fails closed.
	return false
}

func (a *JWTAuthenticator) verify(ctx context.Context, token string) (*Principal, error) {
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
	key, err := a.cfg.Keys.Key(ctx, header.Kid, header.Alg)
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
	default:
		return nil, ErrUnauthenticated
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
	now := a.cfg.Now().UTC()
	if err := a.validateTimeClaims(claims, now); err != nil {
		return nil, err
	}
	if a.cfg.Issuer != "" {
		issuer := claimString(claims, "iss")
		if issuer == "" || strings.TrimRight(issuer, "/") != strings.TrimRight(a.cfg.Issuer, "/") {
			return nil, ErrUnauthenticated
		}
	}
	if a.cfg.Audience != "" && !claimAudienceContains(claims["aud"], a.cfg.Audience) {
		return nil, ErrUnauthenticated
	}
	subject := claimString(claims, "sub")
	if subject == "" {
		return nil, ErrUnauthenticated
	}
	tenant := claimString(claims, a.cfg.TenantClaim)
	if tenant == "" {
		tenant = claimString(claims, "tenant")
	}
	if tenant == "" {
		return nil, ErrUnauthenticated
	}
	actorType := claimString(claims, a.cfg.ActorTypeClaim)
	if actorType == "" {
		actorType = "human"
	}
	if !containsString(a.cfg.AllowedActorTypes, actorType) {
		return nil, ErrUnauthenticated
	}
	actorID := claimString(claims, a.cfg.ActorClaim)
	if actorID == "" {
		actorID = subject
	}
	if actorID == "" && a.cfg.RequireActor {
		return nil, ErrUnauthenticated
	}
	roles := claimStrings(claims[a.cfg.RolesClaim])
	permissions := claimStrings(claims[a.cfg.PermissionsClaim])
	if scope := claimString(claims, "scope"); scope != "" {
		permissions = MergePermissions(permissions, strings.Fields(scope))
	}
	expires := claimTime(claims, "exp")
	return &Principal{
		TenantID:        tenant,
		ActorType:       actorType,
		ActorID:         actorID,
		Roles:           roles,
		Permissions:     permissions,
		Issuer:          claimString(claims, "iss"),
		Subject:         subject,
		Audience:        claimString(claims, "aud"),
		Method:          "jwt",
		AssuranceLevel:  claimString(claims, "assurance_level"),
		AuthenticatedAt: claimTime(claims, "iat"),
		ExpiresAt:       expires,
	}, nil
}

func (a *JWTAuthenticator) validateTimeClaims(claims map[string]any, now time.Time) error {
	skew := a.cfg.ClockSkew
	exp := claimTime(claims, "exp")
	if exp.IsZero() {
		return ErrUnauthenticated
	}
	if now.After(exp.Add(skew)) {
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

func claimString(claims map[string]any, key string) string {
	value, ok := claims[key]
	if !ok {
		return ""
	}
	text, _ := value.(string)
	return strings.TrimSpace(text)
}

func claimStrings(value any) []string {
	switch v := value.(type) {
	case string:
		if strings.TrimSpace(v) == "" {
			return nil
		}
		return strings.Fields(v)
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if text, ok := item.(string); ok && strings.TrimSpace(text) != "" {
				out = append(out, strings.TrimSpace(text))
			}
		}
		return out
	}
	return nil
}

func claimAudienceContains(value any, audience string) bool {
	audience = strings.TrimSpace(audience)
	if audience == "" {
		return true
	}
	switch v := value.(type) {
	case string:
		return strings.TrimSpace(v) == audience
	case []any:
		for _, item := range v {
			if text, ok := item.(string); ok && strings.TrimSpace(text) == audience {
				return true
			}
		}
	}
	return false
}

func claimTime(claims map[string]any, key string) time.Time {
	value, ok := claims[key]
	if !ok {
		return time.Time{}
	}
	var seconds int64
	switch v := value.(type) {
	case json.Number:
		parsed, err := strconv.ParseFloat(string(v), 64)
		if err != nil {
			return time.Time{}
		}
		seconds = int64(math.Round(parsed))
	case float64:
		seconds = int64(math.Round(v))
	case int64:
		seconds = v
	default:
		return time.Time{}
	}
	if seconds <= 0 {
		return time.Time{}
	}
	return time.Unix(seconds, 0).UTC()
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if strings.TrimSpace(value) == want {
			return true
		}
	}
	return false
}
