// Package preflight rejects configurations that are safe for local pilots but
// unsafe for a production deployment. It intentionally checks environment
// variables rather than flags so the same contract works for `serve -config`
// and for a standalone release gate.
package preflight

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Finding struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Warning bool   `json:"warning,omitempty"`
}

type Report struct {
	OK       bool      `json:"ok"`
	Findings []Finding `json:"findings"`
}

func (r Report) Errors() []Finding {
	out := []Finding{}
	for _, f := range r.Findings {
		if !f.Warning {
			out = append(out, f)
		}
	}
	return out
}

func (r Report) Warnings() []Finding {
	out := []Finding{}
	for _, f := range r.Findings {
		if f.Warning {
			out = append(out, f)
		}
	}
	return out
}

// ProductionProfile reports whether serve should enforce the production gate.
func ProductionProfile() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("EOI_ENV")), "production") ||
		strings.EqualFold(strings.TrimSpace(os.Getenv("EOI_PROFILE")), "production")
}

// FromEnviron is the production gate used by the CLI and serve startup.
func FromEnviron() Report {
	env := map[string]string{}
	for _, item := range os.Environ() {
		key, value, ok := strings.Cut(item, "=")
		if ok {
			env[key] = value
		}
	}
	return Production(env)
}

// Production checks a complete production environment. Warnings describe
// rollout gaps that do not make the process unsafe to start; every error is a
// hard stop.
func Production(env map[string]string) Report {
	get := func(key string) string { return strings.TrimSpace(env[key]) }
	lower := func(key string) string { return strings.ToLower(get(key)) }
	report := Report{OK: true}
	addError := func(code, message string) {
		report.Findings = append(report.Findings, Finding{Code: code, Message: message})
	}
	addWarning := func(code, message string) {
		report.Findings = append(report.Findings, Finding{Code: code, Message: message, Warning: true})
	}

	if lower("EOI_INSECURE_DEV") == "1" || lower("EOI_INSECURE_DEV") == "true" {
		addError("insecure_dev", "EOI_INSECURE_DEV must be off in production")
	}

	authMode := lower("EOI_AUTH")
	if authMode == "" || authMode == "static" {
		addError("auth_static", "EOI_AUTH=static is local-only; use jwt or mtls with an external identity provider")
	}
	if token := get("EOI_STATIC_TOKEN"); token == "config-test-token-0123456789abcdef" {
		addError("default_static_token", "the default static token is present; remove it from production")
	}
	if authMode == "jwt" {
		if get("EOI_JWT_ISSUER") == "" && get("EOI_OIDC_ISSUER") == "" && get("EOI_JWKS_URL") == "" {
			addError("jwt_issuer_missing", "JWT authentication requires an issuer or JWKS URL")
		}
		if get("EOI_JWT_HMAC_SECRET") != "" {
			addWarning("jwt_hmac", "HS256 shared secret is staging-only; prefer RS256/JWKS in production")
		}
	}

	oidcEnabled := get("EOI_OIDC_CLIENT_ID") != ""
	sessionSecret := get("EOI_SESSION_SECRET")
	if oidcEnabled {
		if get("EOI_OIDC_CLIENT_SECRET") == "" {
			addError("oidc_client_secret_missing", "OIDC login requires a client secret")
		}
		if get("EOI_OIDC_REDIRECT_URL") == "" {
			addError("oidc_redirect_missing", "OIDC login requires a redirect URL")
		} else if !strings.HasPrefix(lower("EOI_OIDC_REDIRECT_URL"), "https://") {
			addError("oidc_redirect_insecure", "OIDC redirect URL must use https in production")
		}
		if lower("EOI_SECURE_COOKIES") != "1" && lower("EOI_SECURE_COOKIES") != "true" {
			addError("cookies_insecure", "EOI_SECURE_COOKIES must be enabled with OIDC in production")
		}
		if len(sessionSecret) < 32 {
			addError("session_secret_weak", "EOI_SESSION_SECRET must be at least 32 bytes")
		} else if weakSecret(sessionSecret) {
			addError("session_secret_default", "EOI_SESSION_SECRET is a known/default value")
		}
	}

	kmsMode := lower("EOI_KMS")
	switch kmsMode {
	case "vault":
		if get("EOI_VAULT_ADDR") == "" || get("EOI_VAULT_TOKEN") == "" || get("EOI_VAULT_KEY") == "" {
			addError("vault_config_incomplete", "Vault KMS requires EOI_VAULT_ADDR, EOI_VAULT_TOKEN and EOI_VAULT_KEY")
		}
		if strings.HasPrefix(lower("EOI_VAULT_ADDR"), "http://") {
			addError("vault_plaintext", "Vault address must use https in production")
		}
	case "aws":
		region := get("EOI_AWS_REGION")
		if region == "" {
			region = get("AWS_REGION")
		}
		if region == "" || (get("EOI_AWS_KMS_KEY_ID") == "" && get("EOI_AWS_KMS_ENDPOINT") == "") {
			addError("aws_kms_incomplete", "AWS KMS requires a region and key id")
		}
	default:
		addError("kms_not_production", "EOI_KMS must be vault or aws; local key files are not HSM-backed")
	}

	if lower("EOI_REQUIRE_SIGNED_MODEL") != "1" && lower("EOI_REQUIRE_SIGNED_MODEL") != "true" {
		addError("unsigned_models", "EOI_REQUIRE_SIGNED_MODEL must be enabled in production")
	}
	if weakSecret(get("EOI_MODEL_SIGNING_KEY")) {
		addError("model_signing_key", "EOI_MODEL_SIGNING_KEY is missing or a known/default value")
	}
	if weakSecret(get("EOI_GRANT_SIGNING_KEY")) {
		addError("grant_signing_key", "EOI_GRANT_SIGNING_KEY is missing or a known/default value")
	}
	if get("EOI_MODEL_KEY_ID") == "" {
		addError("model_key_id", "EOI_MODEL_KEY_ID is required")
	}
	if lower("EOI_ALLOW_LEGACY_GRANTS") == "1" || lower("EOI_ALLOW_LEGACY_GRANTS") == "true" {
		addError("legacy_grants", "EOI_ALLOW_LEGACY_GRANTS must be off in production")
	}

	archive := get("EOI_AUDIT_ARCHIVE_DIR")
	if archive == "" {
		addError("audit_archive_missing", "EOI_AUDIT_ARCHIVE_DIR is required for WORM audit retention")
	} else if err := writableDir(archive); err != nil {
		addError("audit_archive_unwritable", fmt.Sprintf("audit archive %q is not writable: %v", archive, err))
	}
	if days := get("EOI_AUDIT_RETENTION_DAYS"); days != "" {
		retention, err := strconv.Atoi(days)
		if err != nil || retention <= 0 {
			addError("audit_retention_invalid", "EOI_AUDIT_RETENTION_DAYS must be a positive integer")
		} else if retention < 365 {
			addWarning("audit_retention_short", "EOI_AUDIT_RETENTION_DAYS is below 365; confirm the compliance requirement")
		}
	}

	tenants := get("EOI_TENANTS")
	if tenants == "" {
		addError("tenants_missing", "EOI_TENANTS must list the served tenants explicitly")
	}
	for _, tenant := range strings.Split(tenants, ",") {
		if strings.TrimSpace(tenant) == "*" {
			addError("tenants_wildcard", "wildcard tenant serving is not allowed in production")
		}
	}

	if lower("EOI_RATE_STORE") == "memory" {
		addError("rate_store_memory", "EOI_RATE_STORE=memory is single-process only; use postgres")
	}
	dsn := get("EOI_PG_DSN")
	if dsn == "" {
		addError("pg_dsn_missing", "EOI_PG_DSN is required")
	} else {
		if u, err := url.Parse(dsn); err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
			addError("pg_dsn_invalid", "EOI_PG_DSN must be a postgres:// DSN")
		}
		if strings.Contains(dsn, "postgres:postgres@") || strings.Contains(dsn, "eoi_app:eoi_app@") {
			addError("pg_default_credentials", "EOI_PG_DSN still uses the local default credentials")
		}
	}

	stripeKey := get("EOI_STRIPE_SECRET_KEY")
	if stripeKey != "" {
		if strings.HasPrefix(stripeKey, "sk_test_") || strings.HasPrefix(stripeKey, "rk_test_") {
			addError("stripe_test_key", "Stripe test key is configured in production")
		}
		if get("EOI_STRIPE_WEBHOOK_SECRET") == "" {
			addError("stripe_webhook_missing", "Stripe requires EOI_STRIPE_WEBHOOK_SECRET")
		}
		if strings.Contains(lower("EOI_STRIPE_API_BASE"), "127.0.0.1") || strings.Contains(lower("EOI_STRIPE_API_BASE"), "localhost") {
			addError("stripe_test_endpoint", "EOI_STRIPE_API_BASE points at a local test server")
		}
		if !strings.HasPrefix(lower("EOI_BILLING_SUCCESS_URL"), "https://") {
			addError("billing_url_insecure", "EOI_BILLING_SUCCESS_URL must use https in production")
		}
	} else {
		addWarning("stripe_manual", "no Stripe key; invoices remain a manual ledger")
	}

	if get("EOI_ALERT_WEBHOOK_URL") == "" {
		addWarning("alert_webhook_missing", "no alert webhook; failures will not page anyone")
	}
	if get("EOI_TLS_CERT") == "" && get("EOI_TLS_KEY") == "" {
		addWarning("tls_external", "no in-process TLS; ensure a TLS-terminating proxy is in front")
	}
	if lower("EOI_REQUIRE_DEVICE_SIGNATURE") != "1" && lower("EOI_REQUIRE_DEVICE_SIGNATURE") != "true" {
		addWarning("device_signature_optional", "EOI_REQUIRE_DEVICE_SIGNATURE is off; legacy devices may act unsigned")
	}

	report.OK = len(report.Errors()) == 0
	return report
}

func weakSecret(value string) bool {
	value = strings.TrimSpace(value)
	if len(value) < 16 {
		return true
	}
	switch value {
	case "local-model-signing-key-v1", "eoi-local-grant-signing-key-v1",
		"0123456789abcdef0123456789abcdef", "change-me", "changeme", "secret":
		return true
	}
	allSame := true
	for i := 1; i < len(value); i++ {
		if value[i] != value[0] {
			allSame = false
			break
		}
	}
	return allSame
}

func writableDir(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("not a directory")
	}
	probe, err := os.CreateTemp(filepath.Clean(path), ".preflight-*")
	if err != nil {
		return err
	}
	name := probe.Name()
	_ = probe.Close()
	return os.Remove(name)
}
