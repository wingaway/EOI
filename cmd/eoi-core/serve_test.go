package main

import "testing"

func TestValidateTenantID(t *testing.T) {
	for _, ok := range []string{"demo", "tenant-a", "tenant_b", "abc123"} {
		if err := validateTenantID(ok); err != nil {
			t.Fatalf("%q rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "A", "has space", "tenant!", "../x"} {
		if err := validateTenantID(bad); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
}

func TestBuildAuthenticatorRequiresCredentials(t *testing.T) {
	if _, _, err := buildAuthenticator("static", "", "actor", nil, nil, "", "", "", "", "", ""); err == nil {
		t.Fatal("static without token must fail")
	}
	if _, _, err := buildAuthenticator("jwt", "", "actor", nil, nil, "", "", "", "", "", ""); err == nil {
		t.Fatal("jwt without key material must fail")
	}
	if _, _, err := buildAuthenticator("unknown", "token", "actor", nil, nil, "", "", "", "", "", ""); err == nil {
		t.Fatal("unknown auth mode must fail")
	}
}
