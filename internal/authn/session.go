package authn

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
)

const (
	SessionCookieName = "eoi_session"
	APIKeyPrefix      = "eoi_sk_"
	SessionMethod     = "session"
	APIKeyMethod      = "api_key"
)

type SessionRecord struct {
	TenantID    string
	ActorID     string
	ActorType   string
	Roles       []string
	Permissions []string
	Issuer      string
	Subject     string
	CSRF        string
	CreatedAt   time.Time
	ExpiresAt   time.Time
	LastSeenAt  time.Time
}

type APIKeyRecord struct {
	TenantID    string
	ActorID     string
	ActorType   string
	Roles       []string
	Permissions []string
	Prefix      string
	Name        string
	CreatedAt   time.Time
	ExpiresAt   time.Time
	LastUsedAt  time.Time
}

// OpaqueStore resolves server-side sessions and API keys. Implementations must
// compare hashes, never raw credentials, and must fail closed when revoked or
// expired.
type OpaqueStore interface {
	LookupSession(ctx context.Context, rawToken string) (*Principal, error)
	LookupAPIKey(ctx context.Context, rawToken string) (*Principal, error)
}

// CompositeAuthenticator accepts, in order:
//  1. an API key bearer token (eoi_sk_...),
//  2. a JWT/static bearer token handled by Primary,
//  3. an HttpOnly session cookie.
//
// An invalid Authorization header never falls back to a cookie.
type CompositeAuthenticator struct {
	Primary    PrincipalAuthenticator
	Store      OpaqueStore
	CookieName string
}

func (c *CompositeAuthenticator) Authenticate(r *http.Request) error {
	_, err := c.AuthenticatePrincipal(r)
	return err
}

func (c *CompositeAuthenticator) AuthenticatePrincipal(r *http.Request) (*Principal, error) {
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	if header != "" {
		if !strings.HasPrefix(header, "Bearer ") {
			return nil, ErrUnauthenticated
		}
		token := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
		if token == "" {
			return nil, ErrUnauthenticated
		}
		if strings.HasPrefix(token, APIKeyPrefix) {
			if c.Store == nil {
				return nil, ErrUnauthenticated
			}
			return c.Store.LookupAPIKey(r.Context(), token)
		}
		if c.Primary == nil {
			return nil, ErrUnauthenticated
		}
		return c.Primary.AuthenticatePrincipal(r)
	}
	if c.Store == nil {
		return nil, ErrUnauthenticated
	}
	cookieName := c.CookieName
	if cookieName == "" {
		cookieName = SessionCookieName
	}
	cookie, err := r.Cookie(cookieName)
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		return nil, ErrUnauthenticated
	}
	return c.Store.LookupSession(r.Context(), cookie.Value)
}

func HashOpaqueToken(raw string) string { return tokenHash(raw) }

func NewOpaqueToken() (string, error) { return randomToken(32) }

func NewOIDCState() (string, error) { return randomToken(24) }

func NewPKCEVerifier() (string, error) { return randomToken(32) }

func SessionPrincipal(rec SessionRecord) *Principal {
	return &Principal{
		TenantID:        rec.TenantID,
		ActorType:       rec.ActorType,
		ActorID:         rec.ActorID,
		Roles:           append([]string(nil), rec.Roles...),
		Permissions:     append([]string(nil), rec.Permissions...),
		Issuer:          rec.Issuer,
		Subject:         rec.Subject,
		Method:          SessionMethod,
		AuthenticatedAt: rec.CreatedAt,
		ExpiresAt:       rec.ExpiresAt,
		CSRF:            rec.CSRF,
	}
}

func APIKeyPrincipal(rec APIKeyRecord) *Principal {
	return &Principal{
		TenantID:        rec.TenantID,
		ActorType:       rec.ActorType,
		ActorID:         rec.ActorID,
		Roles:           append([]string(nil), rec.Roles...),
		Permissions:     append([]string(nil), rec.Permissions...),
		Method:          APIKeyMethod,
		AssuranceLevel:  "api_key",
		AuthenticatedAt: rec.CreatedAt,
		ExpiresAt:       rec.ExpiresAt,
	}
}

func ErrSessionInvalid() error { return errors.New("session is invalid or expired") }
