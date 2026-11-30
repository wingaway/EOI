package authn

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"math/big"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testCertificate(t *testing.T, commonName string) *x509.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: commonName},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("parse certificate: %v", err)
	}
	return cert
}

func TestMTLSPrincipalFromCertificateFingerprint(t *testing.T) {
	cert := testCertificate(t, "wms-v2")
	other := testCertificate(t, "other-service")
	file := mtlsPrincipalFile{Principals: []MTLSPrincipalBinding{{
		FingerprintSHA256: CertificateFingerprint(cert),
		TenantID:          "tenant_n2",
		ActorType:         "business_software",
		ActorID:           "wms-v2",
		Roles:             []string{"operations", "operations"},
	}}}
	raw, err := json.Marshal(file)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	auth, err := ParseMTLSPrincipals(raw, "")
	if err != nil {
		t.Fatalf("parse principals: %v", err)
	}
	request := httptest.NewRequest("GET", "/c2c/v1/orders", nil)
	request.TLS = &tls.ConnectionState{PeerCertificates: []*x509.Certificate{cert}}
	principal, err := auth.AuthenticatePrincipal(request)
	if err != nil {
		t.Fatalf("authenticate bound certificate: %v", err)
	}
	if principal.TenantID != "tenant_n2" || principal.ActorType != "business_software" || principal.ActorID != "wms-v2" {
		t.Fatalf("principal = %+v", principal)
	}
	if len(principal.Roles) != 1 || principal.Roles[0] != "operations" || principal.Method != "mtls-cert-fingerprint" {
		t.Fatalf("principal roles/method = %+v", principal)
	}
	if principal.Allows("c2c:read") {
		t.Fatal("raw mTLS principal must not grant permissions before the role catalog applies")
	}

	request.Header.Set(TenantHeader, "tenant_other")
	if _, err := auth.AuthenticatePrincipal(request); err != ErrTenantForbidden {
		t.Fatalf("tenant mismatch error = %v", err)
	}

	request.Header.Del(TenantHeader)
	request.TLS = &tls.ConnectionState{PeerCertificates: []*x509.Certificate{other}}
	if _, err := auth.AuthenticatePrincipal(request); err != ErrUnauthenticated {
		t.Fatalf("unbound certificate error = %v", err)
	}
	request.TLS = nil
	if _, err := auth.AuthenticatePrincipal(request); err != ErrUnauthenticated {
		t.Fatalf("missing TLS error = %v", err)
	}
}

func TestMTLSPrincipalFileValidation(t *testing.T) {
	cert := testCertificate(t, "service")
	valid := CertificateFingerprint(cert)
	cases := []struct {
		name string
		body string
	}{
		{"empty", `{"principals":[]}`},
		{"short fingerprint", `{"principals":[{"fingerprint_sha256":"abcd","tenant_id":"t","actor_type":"human","actor_id":"u"}]}`},
		{"missing tenant", `{"principals":[{"fingerprint_sha256":"` + valid + `","actor_type":"human","actor_id":"u"}]}`},
		{"missing actor", `{"principals":[{"fingerprint_sha256":"` + valid + `","tenant_id":"t"}]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseMTLSPrincipals([]byte(tc.body), ""); err == nil {
				t.Fatal("invalid principal file accepted")
			}
		})
	}

	duplicate := `{"principals":[
		{"fingerprint_sha256":"` + valid + `","tenant_id":"t","actor_type":"human","actor_id":"u1"},
		{"fingerprint_sha256":"` + valid + `","tenant_id":"t","actor_type":"human","actor_id":"u2"}]}`
	if _, err := ParseMTLSPrincipals([]byte(duplicate), ""); err == nil {
		t.Fatal("duplicate fingerprint accepted")
	}
}

func TestLoadMTLSPrincipalFileWithColonFingerprint(t *testing.T) {
	cert := testCertificate(t, "service")
	colon := ""
	fingerprint := CertificateFingerprint(cert)
	for i := 0; i < len(fingerprint); i += 2 {
		if colon != "" {
			colon += ":"
		}
		colon += fingerprint[i : i+2]
	}
	body := `{"principals":[{"fingerprint_sha256":"` + colon + `","tenant_id":"t","actor_type":"human","actor_id":"u"}]}`
	path := filepath.Join(t.TempDir(), "principals.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	auth, err := NewMTLSAuthenticator(path, "t")
	if err != nil {
		t.Fatalf("load authenticator: %v", err)
	}
	request := httptest.NewRequest("GET", "/", nil)
	request.TLS = &tls.ConnectionState{PeerCertificates: []*x509.Certificate{cert}}
	if _, err := auth.AuthenticatePrincipal(request); err != nil {
		t.Fatalf("colon fingerprint not normalized: %v", err)
	}
}
