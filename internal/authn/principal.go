// Package authn turns an inbound request into an authenticated principal.
//
// P2 uses JWT/OIDC-style bearer tokens for identity and optional mTLS for the
// transport. Authentication never trusts a tenant or actor supplied elsewhere
// in the request: callers must compare the body/header values with this
// principal.
package authn

import (
	"context"
	"errors"
	"strings"
	"time"
)

var (
	ErrUnauthenticated = errors.New("invalid or missing bearer token")
	ErrTenantForbidden = errors.New("authenticated principal is not valid for this tenant")
	ErrForbidden       = errors.New("principal lacks the required permission")
	ErrNoPrincipal     = errors.New("request has no authenticated principal")
)

type Principal struct {
	TenantID        string    `json:"tenant_id"`
	ActorType       string    `json:"actor_type"`
	ActorID         string    `json:"actor_id"`
	Roles           []string  `json:"roles,omitempty"`
	Permissions     []string  `json:"permissions,omitempty"`
	Issuer          string    `json:"issuer,omitempty"`
	Subject         string    `json:"subject,omitempty"`
	Audience        string    `json:"audience,omitempty"`
	Method          string    `json:"method"`
	AssuranceLevel  string    `json:"assurance_level,omitempty"`
	AuthenticatedAt time.Time `json:"authenticated_at"`
	ExpiresAt       time.Time `json:"expires_at"`
	CSRF            string    `json:"-"`
}

func (p *Principal) HasRole(role string) bool {
	if p == nil {
		return false
	}
	role = strings.TrimSpace(role)
	for _, candidate := range p.Roles {
		if strings.TrimSpace(candidate) == role {
			return true
		}
	}
	return false
}

func (p *Principal) HasAnyRole(roles ...string) bool {
	for _, role := range roles {
		if p.HasRole(role) {
			return true
		}
	}
	return false
}

// Allows applies exact-match plus prefix wildcards. A role catalog may grant
// "c2c:*" or "*" while a capability Grant may not contain wildcards.
func (p *Principal) Allows(required string) bool {
	required = strings.TrimSpace(required)
	if required == "" {
		return true
	}
	if p == nil {
		return false
	}
	for _, permission := range p.Permissions {
		permission = strings.TrimSpace(permission)
		if permission == required || permission == "*" {
			return true
		}
		if strings.HasSuffix(permission, ":*") {
			prefix := strings.TrimSuffix(permission, "*")
			if strings.HasPrefix(required, prefix) {
				return true
			}
		}
	}
	return false
}

func MergePermissions(base []string, additions ...[]string) []string {
	seen := map[string]bool{}
	for _, list := range append([][]string{base}, additions...) {
		for _, raw := range list {
			permission := strings.TrimSpace(raw)
			if permission == "" || seen[permission] {
				continue
			}
			seen[permission] = true
			base = append(base, permission)
		}
	}
	return base
}

type principalContextKey struct{}

func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, principalContextKey{}, p)
}

func PrincipalFrom(ctx context.Context) *Principal {
	if ctx == nil {
		return nil
	}
	p, _ := ctx.Value(principalContextKey{}).(*Principal)
	return p
}
