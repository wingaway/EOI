package authn

import (
	"crypto/subtle"
	"net/http"
	"strings"
	"time"
)

const TenantHeader = "X-Tenant-ID"

// StaticAuthenticator is the local/staging guard retained for demos and
// tests. Production should use JWT/OIDC or mTLS-backed service identity.
type StaticAuthenticator struct {
	Token       string
	TenantID    string
	ActorType   string
	ActorID     string
	Roles       []string
	Permissions []string
	Assurance   string
}

func (a StaticAuthenticator) Authenticate(r *http.Request) error {
	_, err := a.AuthenticatePrincipal(r)
	return err
}

func (a StaticAuthenticator) AuthenticatePrincipal(r *http.Request) (*Principal, error) {
	if strings.TrimSpace(a.Token) == "" {
		return &Principal{
			TenantID:        strings.TrimSpace(a.TenantID),
			ActorType:       strings.TrimSpace(a.ActorType),
			ActorID:         strings.TrimSpace(a.ActorID),
			Roles:           append([]string(nil), a.Roles...),
			Permissions:     append([]string(nil), a.Permissions...),
			Method:          "static",
			AssuranceLevel:  firstNonEmpty(a.Assurance, "service_token"),
			AuthenticatedAt: time.Now().UTC(),
		}, nil
	}
	header := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if !strings.HasPrefix(header, prefix) {
		return nil, ErrUnauthenticated
	}
	provided := strings.TrimSpace(strings.TrimPrefix(header, prefix))
	if subtle.ConstantTimeCompare([]byte(provided), []byte(a.Token)) != 1 {
		return nil, ErrUnauthenticated
	}
	tenant := strings.TrimSpace(r.Header.Get(TenantHeader))
	if tenant != "" && strings.TrimSpace(a.TenantID) != "" && tenant != strings.TrimSpace(a.TenantID) {
		return nil, ErrTenantForbidden
	}
	return &Principal{
		TenantID:        firstNonEmpty(tenant, strings.TrimSpace(a.TenantID)),
		ActorType:       strings.TrimSpace(a.ActorType),
		ActorID:         strings.TrimSpace(a.ActorID),
		Roles:           append([]string(nil), a.Roles...),
		Permissions:     append([]string(nil), a.Permissions...),
		Method:          "static",
		AssuranceLevel:  firstNonEmpty(a.Assurance, "service_token"),
		AuthenticatedAt: time.Now().UTC(),
	}, nil
}

func (a StaticAuthenticator) AllowsRole(role string) bool {
	return a.HasAnyRole(role)
}

func (a StaticAuthenticator) HasAnyRole(roles ...string) bool {
	if len(a.Roles) == 0 {
		return false
	}
	for _, role := range roles {
		role = strings.TrimSpace(role)
		for _, allowed := range a.Roles {
			if role == strings.TrimSpace(allowed) {
				return true
			}
		}
	}
	return false
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
