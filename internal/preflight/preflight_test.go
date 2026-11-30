package preflight

import (
	"testing"
)

func safeEnv(t *testing.T) map[string]string {
	t.Helper()
	return map[string]string{
		"EOI_ENV":                  "production",
		"EOI_AUTH":                 "jwt",
		"EOI_JWT_ISSUER":           "https://id.example.com",
		"EOI_JWT_AUDIENCE":         "eoi-core",
		"EOI_SESSION_SECRET":       "prod-session-secret-0123456789abcdef",
		"EOI_KMS":                  "vault",
		"EOI_VAULT_ADDR":           "https://vault.example.com",
		"EOI_VAULT_TOKEN":          "vault-token",
		"EOI_VAULT_KEY":            "eoi-core",
		"EOI_REQUIRE_SIGNED_MODEL": "1",
		"EOI_MODEL_SIGNING_KEY":    "prod-model-signing-key-0123456789",
		"EOI_MODEL_KEY_ID":         "prod-key-1",
		"EOI_GRANT_SIGNING_KEY":    "prod-grant-signing-key-0123456789",
		"EOI_AUDIT_ARCHIVE_DIR":    t.TempDir(),
		"EOI_AUDIT_RETENTION_DAYS": "365",
		"EOI_TENANTS":              "clinic",
		"EOI_RATE_STORE":           "postgres",
		"EOI_PG_DSN":               "postgres://eoi_prod:strong-password@db.example.com:5432/eoi?sslmode=require",
	}
}

func codes(report Report) map[string]bool {
	out := map[string]bool{}
	for _, f := range report.Findings {
		out[f.Code] = true
	}
	return out
}

func TestProductionSafeConfigPasses(t *testing.T) {
	report := Production(safeEnv(t))
	if !report.OK {
		t.Fatalf("safe config failed: %+v", report.Errors())
	}
	if len(report.Warnings()) == 0 {
		t.Fatal("expected advisory warnings for missing Stripe/alert/TLS/device signature")
	}
}

func TestProductionRejectsUnsafeConfig(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(map[string]string)
		code   string
	}{
		{"static_auth", func(env map[string]string) { env["EOI_AUTH"] = "static" }, "auth_static"},
		{"local_kms", func(env map[string]string) { env["EOI_KMS"] = "local" }, "kms_not_production"},
		{"default_model_key", func(env map[string]string) { env["EOI_MODEL_SIGNING_KEY"] = "local-model-signing-key-v1" }, "model_signing_key"},
		{"missing_archive", func(env map[string]string) { env["EOI_AUDIT_ARCHIVE_DIR"] = t.TempDir() + "/missing" }, "audit_archive_unwritable"},
		{"stripe_test_key", func(env map[string]string) { env["EOI_STRIPE_SECRET_KEY"] = "sk_test_123" }, "stripe_test_key"},
		{"wildcard_tenant", func(env map[string]string) { env["EOI_TENANTS"] = "*" }, "tenants_wildcard"},
		{"memory_rate", func(env map[string]string) { env["EOI_RATE_STORE"] = "memory" }, "rate_store_memory"},
		{"default_dsn", func(env map[string]string) { env["EOI_PG_DSN"] = "postgres://eoi_app:eoi_app@127.0.0.1:5432/eoi" }, "pg_default_credentials"},
		{"legacy_grants", func(env map[string]string) { env["EOI_ALLOW_LEGACY_GRANTS"] = "1" }, "legacy_grants"},
		{"unsigned_models", func(env map[string]string) { env["EOI_REQUIRE_SIGNED_MODEL"] = "0" }, "unsigned_models"},
		{"weak_session", func(env map[string]string) {
			env["EOI_OIDC_CLIENT_ID"] = "eoi"
			env["EOI_OIDC_CLIENT_SECRET"] = "secret"
			env["EOI_OIDC_REDIRECT_URL"] = "https://eoi.example.com/auth/callback"
			env["EOI_SECURE_COOKIES"] = "1"
			env["EOI_SESSION_SECRET"] = "0123456789abcdef0123456789abcdef"
		}, "session_secret_default"},
		{"insecure_cookies", func(env map[string]string) {
			env["EOI_OIDC_CLIENT_ID"] = "eoi"
			env["EOI_OIDC_CLIENT_SECRET"] = "secret"
			env["EOI_OIDC_REDIRECT_URL"] = "https://eoi.example.com/auth/callback"
		}, "cookies_insecure"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := safeEnv(t)
			tc.mutate(env)
			report := Production(env)
			if report.OK {
				t.Fatalf("unsafe config passed: %+v", env)
			}
			if !codes(report)[tc.code] {
				t.Fatalf("missing %s: %+v", tc.code, report.Findings)
			}
		})
	}
}
