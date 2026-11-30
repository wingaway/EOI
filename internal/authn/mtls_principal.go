package authn

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
)

// MTLSPrincipalBinding maps a verified client certificate to a tenant-scoped
// principal. The fingerprint is the SHA-256 of the DER-encoded certificate,
// compared after removing separators and lowercasing.
type MTLSPrincipalBinding struct {
	FingerprintSHA256 string   `json:"fingerprint_sha256"`
	TenantID          string   `json:"tenant_id"`
	ActorType         string   `json:"actor_type"`
	ActorID           string   `json:"actor_id"`
	Roles             []string `json:"roles,omitempty"`
	Permissions       []string `json:"permissions,omitempty"`
}

type mtlsPrincipalFile struct {
	Principals []MTLSPrincipalBinding `json:"principals"`
}

// MTLSAuthenticator derives the caller identity from the TLS client
// certificate that the server already verified against its client CA. A
// bearer token is not required and is ignored when present.
type MTLSAuthenticator struct {
	bindings       map[string]MTLSPrincipalBinding
	expectedTenant string
	now            func() time.Time
}

func NewMTLSAuthenticator(path, expectedTenant string) (*MTLSAuthenticator, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, fmt.Errorf("mTLS principal file is required")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read mTLS principal file: %w", err)
	}
	return ParseMTLSPrincipals(raw, expectedTenant)
}

func ParseMTLSPrincipals(raw []byte, expectedTenant string) (*MTLSAuthenticator, error) {
	var file mtlsPrincipalFile
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("parse mTLS principal file: %w", err)
	}
	if len(file.Principals) == 0 {
		return nil, fmt.Errorf("mTLS principal file has no principals")
	}
	bindings := make(map[string]MTLSPrincipalBinding, len(file.Principals))
	for i, binding := range file.Principals {
		fingerprint := normalizeFingerprint(binding.FingerprintSHA256)
		if fingerprint == "" {
			return nil, fmt.Errorf("principal[%d] has an empty fingerprint", i)
		}
		if len(fingerprint) != 64 {
			return nil, fmt.Errorf("principal[%d] fingerprint must be a SHA-256 hex digest", i)
		}
		if strings.TrimSpace(binding.TenantID) == "" {
			return nil, fmt.Errorf("principal[%d] has an empty tenant_id", i)
		}
		if strings.TrimSpace(binding.ActorType) == "" || strings.TrimSpace(binding.ActorID) == "" {
			return nil, fmt.Errorf("principal[%d] must set actor_type and actor_id", i)
		}
		if _, exists := bindings[fingerprint]; exists {
			return nil, fmt.Errorf("principal[%d] duplicates fingerprint %s", i, fingerprint)
		}
		binding.FingerprintSHA256 = fingerprint
		binding.TenantID = strings.TrimSpace(binding.TenantID)
		binding.ActorType = strings.TrimSpace(binding.ActorType)
		binding.ActorID = strings.TrimSpace(binding.ActorID)
		binding.Roles = trimmedRoles(binding.Roles)
		bindings[fingerprint] = binding
	}
	return &MTLSAuthenticator{
		bindings:       bindings,
		expectedTenant: strings.TrimSpace(expectedTenant),
		now:            func() time.Time { return time.Now().UTC() },
	}, nil
}

func (a *MTLSAuthenticator) Authenticate(r *http.Request) error {
	_, err := a.AuthenticatePrincipal(r)
	return err
}

func (a *MTLSAuthenticator) AuthenticatePrincipal(r *http.Request) (*Principal, error) {
	if r == nil || r.TLS == nil || len(r.TLS.PeerCertificates) == 0 {
		return nil, ErrUnauthenticated
	}
	cert := r.TLS.PeerCertificates[0]
	fingerprint := CertificateFingerprint(cert)
	binding, ok := a.bindings[fingerprint]
	if !ok {
		return nil, ErrUnauthenticated
	}
	if headerTenant := strings.TrimSpace(r.Header.Get(TenantHeader)); headerTenant != "" && headerTenant != binding.TenantID {
		return nil, ErrTenantForbidden
	}
	if a.expectedTenant != "" && a.expectedTenant != binding.TenantID {
		return nil, ErrTenantForbidden
	}
	now := a.now()
	return &Principal{
		TenantID:        binding.TenantID,
		ActorType:       binding.ActorType,
		ActorID:         binding.ActorID,
		Roles:           append([]string(nil), binding.Roles...),
		Permissions:     append([]string(nil), binding.Permissions...),
		Subject:         binding.ActorID,
		Method:          "mtls-cert-fingerprint",
		AssuranceLevel:  "service_mtls",
		AuthenticatedAt: now,
	}, nil
}

func (a *MTLSAuthenticator) HasAnyRole(roles ...string) bool {
	// mTLS bindings are request-scoped; the legacy process-wide role seam fails
	// closed, exactly like JWTAuthenticator.
	return false
}

// CertificateFingerprint returns the lowercase hex SHA-256 of the certificate
// DER bytes.
func CertificateFingerprint(cert *x509.Certificate) string {
	if cert == nil {
		return ""
	}
	sum := sha256.Sum256(cert.Raw)
	return hex.EncodeToString(sum[:])
}

func normalizeFingerprint(raw string) string {
	replacer := strings.NewReplacer(":", "", " ", "", "-", "")
	return strings.ToLower(strings.TrimSpace(replacer.Replace(raw)))
}

func trimmedRoles(roles []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(roles))
	for _, role := range roles {
		role = strings.TrimSpace(role)
		if role == "" || seen[role] {
			continue
		}
		seen[role] = true
		out = append(out, role)
	}
	sort.Strings(out)
	return out
}
