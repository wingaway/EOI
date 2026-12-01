package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"eoi/internal/alert"
	"eoi/internal/api"
	"eoi/internal/authn"
	"eoi/internal/data"
	"eoi/internal/intelligence"
	"eoi/internal/kms"
	"eoi/internal/observability"
	"eoi/internal/oidc"
	"eoi/internal/oncall"
	"eoi/internal/payment"
	"eoi/internal/pg"
	"eoi/internal/preflight"
	"eoi/internal/provider"
	"eoi/internal/ratelimit"
	"eoi/internal/tenantstatus"
	"eoi/internal/ui"
	"eoi/web"
)

type csvFlag []string

func (f *csvFlag) String() string { return strings.Join(*f, ",") }
func (f *csvFlag) Set(v string) error {
	for _, part := range strings.Split(v, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			*f = append(*f, part)
		}
	}
	return nil
}

func splitCSV(value string) csvFlag {
	var out csvFlag
	_ = out.Set(value)
	return out
}

func envString(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && strings.TrimSpace(value) != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func envBool(key string, fallback bool) bool {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func envDuration(key string, fallback time.Duration) time.Duration {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return fallback
	}
	return parsed
}

// prescanConfig finds -config before flag defaults are evaluated so environment
// file values can act as defaults. Explicit flags still win.
func prescanConfig(args []string) string {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "-config" || arg == "--config" {
			if i+1 < len(args) {
				return args[i+1]
			}
			return ""
		}
		if strings.HasPrefix(arg, "-config=") {
			return strings.TrimPrefix(arg, "-config=")
		}
		if strings.HasPrefix(arg, "--config=") {
			return strings.TrimPrefix(arg, "--config=")
		}
	}
	return ""
}

func loadEnvFile(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read config file: %w", err)
	}
	for lineNo, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return fmt.Errorf("%s:%d: expected KEY=VALUE", path, lineNo+1)
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if len(value) >= 2 && ((value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'')) {
			value = value[1 : len(value)-1]
		}
		if key == "" {
			return fmt.Errorf("%s:%d: empty key", path, lineNo+1)
		}
		if _, exists := os.LookupEnv(key); !exists {
			if err := os.Setenv(key, value); err != nil {
				return err
			}
		}
	}
	return nil
}

func runServe(args []string) error {
	if configPath := prescanConfig(args); configPath != "" {
		if err := loadEnvFile(configPath); err != nil {
			return err
		}
	}
	if preflight.ProductionProfile() {
		report := preflight.FromEnviron()
		for _, warning := range report.Warnings() {
			log.Printf("preflight warning: %s: %s", warning.Code, warning.Message)
		}
		if !report.OK {
			for _, problem := range report.Errors() {
				log.Printf("preflight error: %s: %s", problem.Code, problem.Message)
			}
			return fmt.Errorf("production preflight failed with %d error(s)", len(report.Errors()))
		}
	}
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	config := fs.String("config", "", "KEY=VALUE environment file; values become defaults")
	addr := fs.String("addr", envString("EOI_ADDR", "127.0.0.1:8099"), "listen address")
	dsn := fs.String("dsn", os.Getenv("EOI_PG_DSN"), "PostgreSQL DSN (or EOI_PG_DSN)")
	tenants := splitCSV(os.Getenv("EOI_TENANTS"))
	fs.Var(&tenants, "tenants", "comma-separated tenant IDs to load")
	authMode := fs.String("auth", envString("EOI_AUTH", "static"), "authentication mode: static, jwt, mtls")
	token := fs.String("token", os.Getenv("EOI_STATIC_TOKEN"), "static bearer token")
	actorID := fs.String("actor", envString("EOI_ACTOR", "local-operator"), "static actor ID")
	roles := splitCSV(os.Getenv("EOI_ROLES"))
	permissions := splitCSV(os.Getenv("EOI_PERMISSIONS"))
	fs.Var(&roles, "roles", "static actor roles")
	fs.Var(&permissions, "permissions", "static actor permissions (use * for local only)")
	jwtIssuer := fs.String("jwt-issuer", os.Getenv("EOI_JWT_ISSUER"), "expected JWT issuer")
	jwtAudience := fs.String("jwt-audience", os.Getenv("EOI_JWT_AUDIENCE"), "expected JWT audience")
	jwksURL := fs.String("jwks-url", os.Getenv("EOI_JWKS_URL"), "JWKS URL for RS256")
	oidcIssuer := fs.String("oidc-issuer", os.Getenv("EOI_OIDC_ISSUER"), "OIDC issuer for discovery (preferred over jwks-url)")
	hmacSecret := fs.String("jwt-hmac-secret", os.Getenv("EOI_JWT_HMAC_SECRET"), "HS256 shared secret (staging only)")
	tlsCert := fs.String("tls-cert", os.Getenv("EOI_TLS_CERT"), "TLS certificate path")
	tlsKey := fs.String("tls-key", os.Getenv("EOI_TLS_KEY"), "TLS private key path")
	clientCA := fs.String("client-ca", os.Getenv("EOI_CLIENT_CA"), "client CA bundle for mTLS")
	mtlsPrincipals := fs.String("mtls-principals", os.Getenv("EOI_MTLS_PRINCIPALS"), "mTLS principal binding JSON")
	rateLimit := fs.Int("rate-limit", envInt("EOI_RATE_LIMIT", 100), "fallback per-tenant requests per second")
	rateBurst := fs.Int("rate-burst", envInt("EOI_RATE_BURST", 200), "fallback per-tenant burst")
	rateStore := fs.String("rate-store", envString("EOI_RATE_STORE", "postgres"), "rate limiter store: postgres (shared) or memory")
	tenantStatusTTL := fs.Duration("tenant-status-ttl", envDuration("EOI_TENANT_STATUS_TTL", 2*time.Second), "tenant lifecycle status cache TTL; 0 disables caching")
	tenantStatusListen := fs.Bool("tenant-status-listen", envBool("EOI_TENANT_STATUS_LISTEN", true), "listen for cross-instance tenant status invalidations")
	oidcClientID := fs.String("oidc-client-id", os.Getenv("EOI_OIDC_CLIENT_ID"), "OIDC client ID; enables browser SSO when set")
	oidcClientSecret := fs.String("oidc-client-secret", os.Getenv("EOI_OIDC_CLIENT_SECRET"), "OIDC client secret")
	oidcRedirect := fs.String("oidc-redirect-url", os.Getenv("EOI_OIDC_REDIRECT_URL"), "OIDC callback URL, e.g. https://host/auth/oidc/callback")
	oidcTenantClaim := fs.String("oidc-tenant-claim", envString("EOI_OIDC_TENANT_CLAIM", "tenant_id"), "ID token tenant claim")
	oidcDefaultTenant := fs.String("oidc-default-tenant", os.Getenv("EOI_OIDC_DEFAULT_TENANT"), "tenant to use when the ID token has no tenant claim")
	oidcActorClaim := fs.String("oidc-actor-claim", envString("EOI_OIDC_ACTOR_CLAIM", "preferred_username"), "ID token actor claim")
	oidcRolesClaims := splitCSV(envString("EOI_OIDC_ROLES_CLAIMS", "roles,realm_access.roles"))
	fs.Var(&oidcRolesClaims, "oidc-roles-claims", "comma-separated ID token role claims")
	oidcDefaultRoles := splitCSV(envString("EOI_OIDC_DEFAULT_ROLES", "viewer"))
	fs.Var(&oidcDefaultRoles, "oidc-default-roles", "roles for users without a role claim (default viewer)")
	oidcScopes := fs.String("oidc-scopes", envString("EOI_OIDC_SCOPES", "openid profile email"), "OIDC scopes")
	sessionSecret := fs.String("session-secret", os.Getenv("EOI_SESSION_SECRET"), "HMAC secret for OIDC state and session cookies (32+ bytes)")
	secureCookies := fs.Bool("secure-cookies", envBool("EOI_SECURE_COOKIES", false), "mark session cookies Secure; enable behind HTTPS")
	kmsMode := fs.String("kms", os.Getenv("EOI_KMS"), "provider credential KMS: local or vault")
	kmsKeyFile := fs.String("kms-key-file", os.Getenv("EOI_KMS_KEY_FILE"), "local KMS key file")
	kmsAutoInit := fs.Bool("kms-auto-init", envBool("EOI_KMS_AUTO_INIT", false), "create a local KMS key file when missing")
	providerWorker := fs.Bool("provider-worker", envBool("EOI_PROVIDER_WORKER", true), "run the outbound provider worker")
	providerInterval := fs.Int("provider-interval", envInt("EOI_PROVIDER_INTERVAL", 5), "provider worker poll interval in seconds")
	asyncWorker := fs.Bool("eep-async-worker", envBool("EOI_EEP_ASYNC_WORKER", true), "run the asynchronous EEP session worker")
	asyncInterval := fs.Int("eep-async-interval", envInt("EOI_EEP_ASYNC_INTERVAL", 2), "EEP async worker poll interval in seconds")
	operatingWorker := fs.Bool("operating-worker", envBool("EOI_OPERATING_WORKER", false), "run the objective runtime scheduler worker")
	operatingInterval := fs.Int("operating-interval", envInt("EOI_OPERATING_INTERVAL", 5), "objective scheduler poll interval in seconds")
	alertWebhook := fs.String("alert-webhook", os.Getenv("EOI_ALERT_WEBHOOK_URL"), "operational alert webhook URL; empty disables alerts")
	alertSecret := fs.String("alert-secret", os.Getenv("EOI_ALERT_WEBHOOK_SECRET"), "HMAC secret for alert webhook signatures")
	alertInterval := fs.Int("alert-interval", envInt("EOI_ALERT_INTERVAL", 60), "alert watcher interval in seconds")
	alertCooldown := fs.Int("alert-cooldown", envInt("EOI_ALERT_COOLDOWN", 15), "duplicate alert cooldown in minutes")
	oncallURL := fs.String("oncall-url", os.Getenv("EOI_ONCALL_URL"), "on-call pager relay URL; empty keeps a journal-only relay")
	oncallSecret := fs.String("oncall-secret", os.Getenv("EOI_ONCALL_SECRET"), "HMAC secret for on-call relay signatures")
	oncallJournal := fs.String("oncall-journal", envString("EOI_ONCALL_JOURNAL", "artifacts/oncall-relay.jsonl"), "append-only on-call relay journal")
	stripeSecret := fs.String("stripe-secret-key", os.Getenv("EOI_STRIPE_SECRET_KEY"), "Stripe secret key; enables online invoice payment")
	stripeWebhook := fs.String("stripe-webhook-secret", os.Getenv("EOI_STRIPE_WEBHOOK_SECRET"), "Stripe webhook signing secret")
	stripeBase := fs.String("stripe-api-base", envString("EOI_STRIPE_API_BASE", "https://api.stripe.com"), "Stripe API base URL (test sandbox override)")
	billingSuccess := fs.String("billing-success-url", envString("EOI_BILLING_SUCCESS_URL", "http://127.0.0.1:8099/ui/?checkout=success"), "Stripe checkout success URL")
	billingCancel := fs.String("billing-cancel-url", envString("EOI_BILLING_CANCEL_URL", "http://127.0.0.1:8099/ui/?checkout=cancel"), "Stripe checkout cancel URL")
	insecureDev := fs.Bool("insecure-dev", envBool("EOI_INSECURE_DEV", false), "allow weak local credentials; never enable in production")
	if err := fs.Parse(args); err != nil {
		return err
	}
	_ = config
	if len(tenants) == 0 {
		return errors.New("at least one -tenants value is required")
	}
	if strings.TrimSpace(*dsn) == "" {
		return errors.New("-dsn or EOI_PG_DSN is required for production serve")
	}
	for _, tenant := range tenants {
		if err := validateTenantID(tenant); err != nil {
			return err
		}
	}
	if !*insecureDev {
		if *token != "" && len(*token) < 24 {
			return errors.New("static token must be at least 24 characters; use -insecure-dev only for localhost")
		}
		if *authMode == "jwt" && *hmacSecret != "" && len(*hmacSecret) < 32 {
			return errors.New("HS256 secret must be at least 32 bytes")
		}
	}
	oidcEnabled := strings.TrimSpace(*oidcClientID) != ""
	if oidcEnabled {
		if strings.TrimSpace(*oidcIssuer) == "" {
			return errors.New("-oidc-issuer is required when -oidc-client-id is set")
		}
		if strings.TrimSpace(*oidcRedirect) == "" {
			return errors.New("-oidc-redirect-url is required when OIDC login is enabled")
		}
		if len(*sessionSecret) < 32 {
			return errors.New("-session-secret must be at least 32 bytes when OIDC login is enabled")
		}
		if *oidcDefaultTenant == "" && len(tenants) == 1 {
			*oidcDefaultTenant = tenants[0]
		}
		if *oidcDefaultTenant != "" {
			if err := validateTenantID(*oidcDefaultTenant); err != nil {
				return err
			}
		}
		if !*secureCookies {
			log.Printf("warning: OIDC session cookies are not marked Secure; enable -secure-cookies behind HTTPS")
		}
	}

	authenticator, closeAuth, err := buildAuthenticator(*authMode, *token, *actorID, roles, permissions, *jwtIssuer, *jwtAudience, *jwksURL, *oidcIssuer, *hmacSecret, *mtlsPrincipals)
	if err != nil {
		return err
	}
	defer closeAuth()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool, err := pg.Open(ctx, *dsn)
	if err != nil {
		return err
	}
	defer pool.Close()
	svc := pg.New(pool)
	var statusBackend api.TenantStatusBackend = svc
	var statusCache *tenantstatus.Cache
	if *tenantStatusTTL > 0 {
		statusCache = tenantstatus.New(svc, *tenantStatusTTL)
		statusBackend = statusCache
	}
	var kp kms.Provider
	if strings.TrimSpace(*kmsKeyFile) != "" || strings.EqualFold(*kmsMode, "local") || strings.EqualFold(*kmsMode, "vault") || strings.EqualFold(*kmsMode, "aws") {
		switch strings.ToLower(strings.TrimSpace(*kmsMode)) {
		case "", "local":
			kp, err = kms.LoadLocal(*kmsKeyFile, *kmsAutoInit)
		case "vault":
			kp, err = kms.NewVault(os.Getenv("EOI_VAULT_ADDR"), os.Getenv("EOI_VAULT_TOKEN"), os.Getenv("EOI_VAULT_KEY"), nil)
		case "aws":
			region := os.Getenv("EOI_AWS_REGION")
			if region == "" {
				region = os.Getenv("AWS_REGION")
			}
			kp, err = kms.NewAWS(region, os.Getenv("EOI_AWS_KMS_KEY_ID"), os.Getenv("EOI_AWS_ACCESS_KEY_ID"),
				os.Getenv("EOI_AWS_SECRET_ACCESS_KEY"), os.Getenv("EOI_AWS_SESSION_TOKEN"), os.Getenv("EOI_AWS_KMS_ENDPOINT"), nil)
		default:
			err = fmt.Errorf("unsupported -kms %q", *kmsMode)
		}
		if err != nil {
			return fmt.Errorf("configure KMS: %w", err)
		}
		svc.SetKMS(kp)
	}
	if _, ok := authenticator.(*authn.CompositeAuthenticator); !ok {
		authenticator = &authn.CompositeAuthenticator{Primary: authenticator, Store: svc, CookieName: authn.SessionCookieName}
	}
	oidcConfig := oidc.Config{
		Enabled: oidcEnabled, ClientID: *oidcClientID, ClientSecret: *oidcClientSecret,
		RedirectURL: *oidcRedirect, Scopes: strings.Fields(*oidcScopes), TenantClaim: *oidcTenantClaim,
		DefaultTenant: *oidcDefaultTenant, ActorClaim: *oidcActorClaim, RolesClaims: oidcRolesClaims,
		DefaultRoles: oidcDefaultRoles, SessionTTL: 8 * time.Hour,
		SecureCookies: *secureCookies, Store: svc, PermissionResolver: svc.RolePermissions,
	}
	if oidcEnabled {
		discovery, err := authn.DiscoverOIDC(ctx, *oidcIssuer, nil)
		if err != nil {
			return fmt.Errorf("OIDC discovery: %w", err)
		}
		keys, err := authn.NewRemoteJWKSet(discovery.JWKSURI, nil)
		if err != nil {
			return fmt.Errorf("OIDC JWKS: %w", err)
		}
		defer keys.Close()
		oidcConfig.Discovery = discovery
		oidcConfig.Keys = keys
		oidcConfig.StateSecret = []byte(*sessionSecret)
	}
	oidcHandler, err := oidc.New(oidcConfig)
	if err != nil {
		return err
	}
	for _, tenant := range tenants {
		if err := pg.VerifyTenantRLS(ctx, pool, tenant); err != nil {
			return fmt.Errorf("tenant %s RLS verification failed: %w", tenant, err)
		}
		if err := svc.LoadActive(ctx, tenant); err != nil {
			return fmt.Errorf("tenant %s active model: %w", tenant, err)
		}
	}

	metrics := observability.NewRegistry()
	if statusCache != nil {
		metrics.AddCollector(statusCache.PrometheusMetrics)
	}
	var limiter ratelimit.Decider = ratelimit.New(*rateLimit, *rateBurst)
	var sharedLimiter *pg.SharedLimiter
	switch strings.ToLower(strings.TrimSpace(*rateStore)) {
	case "", "postgres", "db":
		sharedLimiter = pg.NewSharedLimiter(pool, *rateLimit, *rateBurst)
		limiter = sharedLimiter
	case "memory", "local":
	default:
		return fmt.Errorf("unknown -rate-store %q (use postgres or memory)", *rateStore)
	}
	var payments payment.Provider
	if strings.TrimSpace(*stripeSecret) != "" || strings.TrimSpace(*stripeWebhook) != "" {
		payments, err = payment.NewStripe(*stripeSecret, *stripeWebhook, *stripeBase, *billingSuccess, *billingCancel)
		if err != nil {
			return fmt.Errorf("configure Stripe: %w", err)
		}
	}
	data.SetFixtureDir("domainpacks/fixtures")
	oncallRelay, err := oncall.NewRelay(*oncallURL, *oncallSecret, *oncallJournal)
	if err != nil {
		return fmt.Errorf("configure on-call relay: %w", err)
	}
	p5Runtime := api.NewP5Runtime()
	if endpoint, modelName := os.Getenv("EOI_LLM_ENDPOINT"), os.Getenv("EOI_LLM_MODEL"); endpoint != "" && modelName != "" {
		completer, err := intelligence.NewHTTPCompleter(endpoint, modelName, os.Getenv("EOI_LLM_API_KEY"))
		if err != nil {
			return fmt.Errorf("llm gateway: %w", err)
		}
		gateway, err := intelligence.NewPrivacyGateway(completer, intelligence.PrivacyPolicy{
			TenantID: "platform", Purpose: "enterprise_model_draft",
			MaxInputBytes: 64 << 10, MaxCalls: 200, MaxTotalTokens: 400000,
			RedactEmails: true, RedactPhones: true, RedactIDs: true, RedactSecrets: true,
		})
		if err != nil {
			return fmt.Errorf("llm privacy gateway: %w", err)
		}
		gateway.Audit = intelligence.NewJSONAuditSink(os.Stderr)
		p5Runtime.SetCompleter(gateway)
	}
	apiServer, err := api.New(api.Config{Backend: svc, Control: svc, Full: svc, Authenticator: authenticator, TenantStatus: statusBackend, Metrics: metrics, Payments: payments, RatePerSecond: *rateLimit, RateBurst: *rateBurst, RateLimiter: limiter, ToolRoot: ".", OnCall: oncallRelay, P5: p5Runtime, RequireDeviceSignature: strings.TrimSpace(os.Getenv("EOI_REQUIRE_DEVICE_SIGNATURE")) == "1"})
	if err != nil {
		return err
	}
	root := http.NewServeMux()
	root.Handle("/auth/", oidcHandler.Handler())
	root.Handle("/v1/", apiServer.Handler())
	root.Handle("/billing/", apiServer.Handler())
	root.Handle("/healthz", apiServer.Handler())
	root.Handle("/readyz", apiServer.Handler())
	root.Handle("/metrics", apiServer.Handler())
	root.Handle("/alerts/", apiServer.Handler())
	root.Handle("/ui", http.RedirectHandler("/ui/", http.StatusFound))
	root.Handle("/ui/", ui.Handler())
	root.Handle("/workspace", http.RedirectHandler("/workspace/", http.StatusFound))
	root.Handle("/workspace/", web.Handler())
	root.Handle("/", http.RedirectHandler("/workspace/", http.StatusFound))

	workerCtx, workerCancel := context.WithCancel(context.Background())
	defer workerCancel()
	if statusCache != nil && *tenantStatusListen {
		listener := &tenantstatus.Listener{Pool: pool, Cache: statusCache, Reconnect: time.Second}
		go func() {
			if err := listener.Run(workerCtx); err != nil {
				log.Printf("tenant status listener stopped: %v", err)
			}
		}()
	}
	if sharedLimiter != nil {
		go func() {
			ticker := time.NewTicker(10 * time.Minute)
			defer ticker.Stop()
			for {
				select {
				case <-workerCtx.Done():
					return
				case <-ticker.C:
					sweepCtx, cancel := context.WithTimeout(workerCtx, 10*time.Second)
					if err := sharedLimiter.Sweep(sweepCtx); err != nil {
						log.Printf("rate limiter sweep: %v", err)
					}
					cancel()
				}
			}
		}()
	}
	if *providerWorker {
		if kp == nil {
			log.Printf("provider worker enabled but KMS is not configured; worker not started")
		} else {
			worker := &provider.Worker{Store: svc, KMS: kp, UnknownSink: svc, MetricSink: svc, Batch: 10}
			go worker.Run(workerCtx, time.Duration(*providerInterval)*time.Second)
			log.Printf("provider worker started interval=%ds", *providerInterval)
		}
	}
	if *asyncWorker {
		go func() {
			ticker := time.NewTicker(time.Duration(*asyncInterval) * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-workerCtx.Done():
					return
				case <-ticker.C:
					for _, tenant := range tenants {
						jobCtx, cancel := context.WithTimeout(workerCtx, 30*time.Second)
						jobs, err := svc.ClaimAsyncJobs(jobCtx, tenant, 5, time.Minute)
						if err != nil {
							log.Printf("eep async claim %s: %v", tenant, err)
							cancel()
							continue
						}
						for _, job := range jobs {
							if err := svc.RunAsyncJob(jobCtx, job); err != nil {
								log.Printf("eep async job %s: %v", job.ID, err)
							}
						}
						cancel()
					}
				}
			}
		}()
		log.Printf("eep async worker started interval=%ds", *asyncInterval)
	}
	if *operatingWorker {
		go func() {
			ticker := time.NewTicker(time.Duration(*operatingInterval) * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-workerCtx.Done():
					return
				case <-ticker.C:
					for _, tenant := range tenants {
						stepCtx, cancel := context.WithTimeout(workerCtx, 30*time.Second)
						results, err := svc.StepActiveObjectives(stepCtx, tenant)
						if err != nil {
							log.Printf("operating scheduler %s: %v", tenant, err)
						}
						for _, result := range results {
							for task, failure := range result.Failures {
								log.Printf("operating scheduler %s task %s: %s", tenant, task, failure)
							}
						}
						cancel()
					}
				}
			}
		}()
		log.Printf("operating scheduler started interval=%ds", *operatingInterval)
	}
	svc.StartFailureSpoolReplay(workerCtx, 30*time.Second)
	if strings.TrimSpace(*alertWebhook) != "" {
		hook, err := alert.NewWebhook(*alertWebhook, *alertSecret)
		if err != nil {
			return fmt.Errorf("configure alert webhook: %w", err)
		}
		watcher := &alert.Watcher{
			Sender: hook, Interval: time.Duration(*alertInterval) * time.Second,
			Cooldown: time.Duration(*alertCooldown) * time.Minute,
			Check: func(ctx context.Context) []alert.Event {
				var events []alert.Event
				if err := svc.Ready(ctx); err != nil {
					events = append(events, alert.Event{Severity: "critical", Code: "database_unavailable", Message: "PostgreSQL readiness check failed", Fields: map[string]any{"error": err.Error()}})
					return events
				}
				for _, tenant := range tenants {
					pending, failed, err := svc.ProviderJobCounts(ctx, tenant)
					if err != nil {
						events = append(events, alert.Event{Severity: "warning", Code: "provider_job_count_failed", TenantID: tenant, Message: "cannot read provider job counts", Fields: map[string]any{"error": err.Error()}})
						continue
					}
					if failed > 0 {
						events = append(events, alert.Event{Severity: "warning", Code: "provider_dead_letter", TenantID: tenant, Message: "provider jobs are failed or dead-lettered", Fields: map[string]any{"failed": failed, "pending": pending}})
					}
				}
				return events
			},
		}
		go watcher.Run(workerCtx)
		log.Printf("alert watcher started interval=%ds cooldown=%dm", *alertInterval, *alertCooldown)
	}

	server := &http.Server{
		Addr:              *addr,
		Handler:           requestLogger(root),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	if *tlsCert != "" || *tlsKey != "" {
		if *tlsCert == "" || *tlsKey == "" {
			return errors.New("both -tls-cert and -tls-key are required")
		}
		cert, err := tls.LoadX509KeyPair(*tlsCert, *tlsKey)
		if err != nil {
			return fmt.Errorf("load TLS key pair: %w", err)
		}
		tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{cert}}
		if *clientCA != "" {
			pem, err := os.ReadFile(*clientCA)
			if err != nil {
				return fmt.Errorf("read client CA: %w", err)
			}
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(pem) {
				return errors.New("client CA bundle contains no certificates")
			}
			tlsCfg.ClientCAs = pool
			tlsCfg.ClientAuth = tls.RequireAndVerifyClientCert
		}
		server.TLSConfig = tlsCfg
	}

	stop, cancelStop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancelStop()
	errCh := make(chan error, 1)
	go func() {
		log.Printf("eoi-core listening on %s auth=%s tenants=%s", *addr, *authMode, strings.Join(tenants, ","))
		if server.TLSConfig != nil {
			errCh <- server.ListenAndServeTLS("", "")
		} else {
			errCh <- server.ListenAndServe()
		}
	}()
	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-stop.Done():
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer shutdownCancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown: %w", err)
		}
		return nil
	}
}

func buildAuthenticator(mode, token, actorID string, roles, permissions []string, jwtIssuer, jwtAudience, jwksURL, oidcIssuer, hmacSecret, mtlsPrincipals string) (authn.PrincipalAuthenticator, func(), error) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "static":
		if strings.TrimSpace(token) == "" {
			return nil, func() {}, errors.New("-token is required for static auth")
		}
		if strings.TrimSpace(actorID) == "" {
			return nil, func() {}, errors.New("-actor is required for static auth")
		}
		if len(roles) == 0 {
			roles = []string{"admin"}
		}
		if len(permissions) == 0 {
			permissions = []string{"model.read", "model.manage", "entity.read", "entity.write", "grant.issue", "execution.request", "execution.verify", "audit.read", "operating.read", "operating.manage", "capability.read", "capability.manage", "data.read", "data.manage", "agent.read", "agent.manage", "governance.read", "governance.manage", "governance.decide", "intelligence.read", "intelligence.manage", "intelligence.analyze", "organization.read", "organization.manage", "device.read", "device.manage", "capability.network.read", "capability.network.manage"}
		}
		return authn.StaticAuthenticator{Token: token, ActorType: "human", ActorID: actorID, Roles: roles, Permissions: permissions}, func() {}, nil
	case "jwt":
		var keys authn.KeySet
		if strings.TrimSpace(hmacSecret) != "" {
			keys = authn.NewHMACKeySet([]byte(hmacSecret))
		} else {
			endpoint := strings.TrimSpace(jwksURL)
			if strings.TrimSpace(oidcIssuer) != "" {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				resolved, err := authn.ResolveOIDCJWKSURL(ctx, oidcIssuer, nil)
				if err != nil {
					return nil, func() {}, err
				}
				endpoint = resolved
				if strings.TrimSpace(jwtIssuer) == "" {
					jwtIssuer = oidcIssuer
				}
			}
			if endpoint == "" {
				return nil, func() {}, errors.New("jwks-url, oidc-issuer, or jwt-hmac-secret is required for jwt auth")
			}
			remote, err := authn.NewRemoteJWKSet(endpoint, nil)
			if err != nil {
				return nil, func() {}, err
			}
			keys = remote
		}
		j, err := authn.NewJWTAuthenticator(authn.JWTConfig{Issuer: jwtIssuer, Audience: jwtAudience, Keys: keys, RequireTenant: true, RequireActor: true})
		if err != nil {
			keys.Close()
			return nil, func() {}, err
		}
		return j, keys.Close, nil
	case "mtls":
		m, err := authn.NewMTLSAuthenticator(mtlsPrincipals, "")
		if err != nil {
			return nil, func() {}, err
		}
		return m, func() {}, nil
	default:
		return nil, func() {}, fmt.Errorf("unsupported auth mode %q", mode)
	}
}

func requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		traceID := requestTraceID(r)
		w.Header().Set("X-Request-ID", traceID)
		r.Header.Set("X-Request-ID", traceID)
		sw := &responseStatus{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		tenant := strings.TrimSpace(r.Header.Get(authn.TenantHeader))
		if tenant == "" {
			tenant = tenantFromPath(r.URL.Path)
		}
		record := map[string]any{
			"event": "http_request", "trace_id": traceID, "method": r.Method, "path": r.URL.Path,
			"route": r.Pattern, "status": sw.status, "duration_ms": time.Since(start).Milliseconds(),
			"response_bytes": sw.bytes, "tenant": tenant, "remote_ip": clientHost(r.RemoteAddr),
		}
		raw, _ := json.Marshal(record)
		log.Printf("request %s", raw)
	})
}

func requestTraceID(r *http.Request) string {
	candidate := strings.TrimSpace(r.Header.Get("X-Request-ID"))
	if len(candidate) >= 8 && len(candidate) <= 64 {
		valid := true
		for _, ch := range candidate {
			if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '-' || ch == '_' || ch == '.' {
				continue
			}
			valid = false
			break
		}
		if valid {
			return candidate
		}
	}
	var b [16]byte
	if _, err := rand.Read(b[:]); err == nil {
		return hex.EncodeToString(b[:])
	}
	return fmt.Sprintf("%d", time.Now().UnixNano())
}

func tenantFromPath(path string) string {
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(parts) >= 4 && parts[0] == "v1" && parts[1] == "tenants" {
		return parts[2]
	}
	return ""
}

func clientHost(addr string) string {
	if host, _, err := netSplitHostPort(addr); err == nil {
		return host
	}
	return addr
}

// netSplitHostPort is a small indirection so the core serve file does not
// need another import solely for one call site.
func netSplitHostPort(addr string) (string, string, error) {
	if i := strings.LastIndex(addr, ":"); i >= 0 {
		return addr[:i], addr[i+1:], nil
	}
	return addr, "", nil
}

type responseStatus struct {
	http.ResponseWriter
	status int
	bytes  int64
}

func (w *responseStatus) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *responseStatus) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	w.bytes += int64(n)
	return n, err
}

func validateTenantID(id string) error {
	if len(id) < 3 || len(id) > 63 {
		return fmt.Errorf("tenant %q must be 3..63 characters", id)
	}
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			continue
		}
		return fmt.Errorf("tenant %q may contain only lowercase letters, digits, underscore and hyphen", id)
	}
	return nil
}
