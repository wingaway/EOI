package api

import (
	"context"
	"crypto/rand"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"eoi/internal/auditarchive"
	"eoi/internal/authn"
	"eoi/internal/billing"
	"eoi/internal/capability"
	"eoi/internal/data"
	"eoi/internal/eep"
	"eoi/internal/governance"
	"eoi/internal/intelligence"
	"eoi/internal/kernel"
	"eoi/internal/model"
	"eoi/internal/observability"
	"eoi/internal/oncall"
	"eoi/internal/operating"
	"eoi/internal/organization"
	"eoi/internal/payment"
	"eoi/internal/pg"
	"eoi/internal/ratelimit"
	"eoi/internal/runtime"
	"eoi/internal/toolgateway"
	"os"
)

const maxBodyBytes = 1 << 20

type Backend interface {
	Get(ctx context.Context, tenantID, typeName, id string) (*runtime.Instance, error)
	Create(ctx context.Context, tenantID, typeName, id string, attrs map[string]any) (*runtime.Instance, error)
	Execute(ctx context.Context, req eep.Request) (*eep.Result, error)
	IssueGrant(ctx context.Context, actor governance.Identity, g eep.Grant) (*eep.Grant, error)
	Audit(ctx context.Context, tenantID string, limit int) ([]governance.AuditEntry, error)
	Allowed(ctx context.Context, tenantID string, roles []string, permission string) (bool, error)
	ActiveModel(tenantID string) (*model.Compiled, bool)
	Ready(ctx context.Context) error
}

type AsyncBackend interface {
	SubmitAsyncExecution(ctx context.Context, req eep.Request) (*pg.AsyncJob, error)
	AsyncJob(ctx context.Context, tenantID, jobID string) (*pg.AsyncJob, error)
	AsyncJobs(ctx context.Context, tenantID string, limit int) ([]pg.AsyncJob, error)
}

// ProviderSLOBackend exposes the same health window used by provider routing.
type ProviderSLOBackend interface {
	ProviderSLO(ctx context.Context, tenantID string) ([]pg.ProviderSLORow, error)
}

// EntityLister is optional so embedded/test backends that only implement the
// single-entity surface keep compiling.
type EntityLister interface {
	ListEntities(ctx context.Context, tenantID, typeName string, limit int) ([]*runtime.Instance, error)
}

// PagedEntityLister is optional. It uses an opaque keyset cursor so a load
// test can walk a large tenant without offset drift.
type PagedEntityLister interface {
	ListEntitiesPage(ctx context.Context, tenantID, typeName string, limit int, cursor string) ([]*runtime.Instance, string, error)
}

// TenantStatusBackend is optional. When configured, every tenant-scoped API
// call fails closed unless the tenant is active. Platform administration
// routes stay reachable so an operator can reactivate a suspended tenant.
type TenantStatusBackend interface {
	TenantStatus(ctx context.Context, tenantID string) (string, error)
}

// ControlBackend is the commercial control plane. It is optional so the core
// API can be embedded without billing or provider features.
type ControlBackend interface {
	Plans(ctx context.Context) ([]billing.Plan, error)
	ProvisionTenant(ctx context.Context, tenantID, name, planCode string) error
	Billing(ctx context.Context, tenantID string) (*billing.Subscription, error)
	SetPlan(ctx context.Context, tenantID, planCode string) (*billing.Subscription, error)
	Usage(ctx context.Context, tenantID string) (*billing.Usage, error)
	Invoices(ctx context.Context, tenantID string, limit int) ([]billing.Invoice, error)
	Invoice(ctx context.Context, tenantID, invoiceID string) (*billing.Invoice, error)
	CreateInvoice(ctx context.Context, tenantID string, periodStart, periodEnd time.Time, amountCents int64, currency, description string) (*billing.Invoice, error)
	GenerateSubscriptionInvoices(ctx context.Context, periodStart time.Time) ([]billing.Invoice, error)
	SetInvoiceSession(ctx context.Context, tenantID, invoiceID, sessionID string) error
	MarkInvoicePaid(ctx context.Context, tenantID, invoiceID, stripeSession string) (*billing.Invoice, error)
	VoidInvoice(ctx context.Context, tenantID, invoiceID string) error
	Tenants(ctx context.Context) ([]billing.TenantSummary, error)
	SetTenantStatus(ctx context.Context, tenantID, status string) error
	PlatformOverview(ctx context.Context) (*billing.Overview, error)
	CreateProvider(ctx context.Context, tenantID, providerID, kind, endpoint string, capabilities []string, auth, hmacSecret string) (*pg.PublicProvider, string, error)
	Providers(ctx context.Context, tenantID string) ([]pg.PublicProvider, error)
	SetProviderEnabled(ctx context.Context, tenantID, providerID string, enabled bool) error
	ProviderJobs(ctx context.Context, tenantID, status string, limit int) ([]pg.ProviderJob, error)
	RetryProviderJob(ctx context.Context, tenantID, jobID string) error
	CreateAPIKey(ctx context.Context, tenantID, actorID, name string, roles, permissions []string, expiresAt *time.Time) (string, *authn.APIKeyRecord, error)
	ListAPIKeys(ctx context.Context, tenantID string) ([]authn.APIKeyRecord, error)
	RevokeAPIKey(ctx context.Context, tenantID, prefix string) error
}

type Config struct {
	Backend       Backend
	Control       ControlBackend
	Full          FullBackend
	Authenticator authn.PrincipalAuthenticator
	TenantStatus  TenantStatusBackend
	Metrics       *observability.Registry
	Payments      payment.Provider
	Archive       *auditarchive.Worker
	RatePerSecond int
	RateBurst     int
	RateLimiter   ratelimit.Decider
	ToolRoot      string
	P5            *P5Runtime
	OnCall        *oncall.Relay
	// RequireDeviceSignature makes offline device execution refuse unsigned
	// actions. Turning it on is a rollout decision; when off, signed actions are
	// still verified whenever a signature is supplied.
	RequireDeviceSignature bool
}

type Server struct {
	backend                Backend
	control                ControlBackend
	full                   FullBackend
	auth                   authn.PrincipalAuthenticator
	status                 TenantStatusBackend
	metrics                *observability.Registry
	payments               payment.Provider
	archive                *auditarchive.Worker
	tools                  *toolgateway.Gateway
	mux                    *http.ServeMux
	limiter                ratelimit.Decider
	rate                   int
	burst                  int
	rateMu                 sync.Mutex
	rateCache              map[string]planRate
	p5                     *P5Runtime
	oncall                 *oncall.Relay
	requireDeviceSignature bool
}

type planRate struct {
	rate    int
	burst   int
	expires time.Time
}

type auditArchiveSource struct{ backend Backend }

func (s auditArchiveSource) Audit(ctx context.Context, tenantID string, limit int) ([]auditarchive.Entry, error) {
	return s.backend.Audit(ctx, tenantID, limit)
}

func New(cfg Config) (*Server, error) {
	if cfg.Backend == nil {
		return nil, fmt.Errorf("backend is required")
	}
	if cfg.Authenticator == nil {
		return nil, fmt.Errorf("authenticator is required")
	}
	if cfg.Metrics == nil {
		cfg.Metrics = observability.NewRegistry()
	}
	if cfg.RateLimiter == nil {
		cfg.RateLimiter = ratelimit.New(cfg.RatePerSecond, cfg.RateBurst)
	}
	if cfg.RatePerSecond <= 0 {
		cfg.RatePerSecond = 100
	}
	if cfg.RateBurst <= 0 {
		cfg.RateBurst = cfg.RatePerSecond * 2
	}
	if cfg.ToolRoot == "" {
		cfg.ToolRoot = "."
	}
	if cfg.Archive == nil {
		var store auditarchive.Store = auditarchive.NewMemoryStore()
		if dir := strings.TrimSpace(os.Getenv("EOI_AUDIT_ARCHIVE_DIR")); dir != "" {
			retention := 365 * 24 * time.Hour
			if days, err := strconv.Atoi(os.Getenv("EOI_AUDIT_RETENTION_DAYS")); err == nil && days > 0 {
				retention = time.Duration(days) * 24 * time.Hour
			}
			fileStore, err := auditarchive.NewFileStore(dir, retention)
			if err != nil {
				return nil, err
			}
			store = fileStore
		}
		cfg.Archive = auditarchive.NewWorker(auditArchiveSource{backend: cfg.Backend}, store)
	}
	if cfg.P5 == nil {
		cfg.P5 = NewP5Runtime()
	}
	if cfg.P5.store == nil && cfg.Full != nil {
		if store, ok := cfg.Full.(P5Store); ok {
			cfg.P5.store = store
		}
	}
	s := &Server{backend: cfg.Backend, control: cfg.Control, full: cfg.Full, auth: cfg.Authenticator, status: cfg.TenantStatus, metrics: cfg.Metrics, payments: cfg.Payments, archive: cfg.Archive, tools: toolgateway.NewWithOptions(toolgateway.Options{Root: cfg.ToolRoot, EnableDevTools: os.Getenv("EOI_ENABLE_DEV_TOOLS") == "1"}), p5: cfg.P5, oncall: cfg.OnCall, mux: http.NewServeMux(), limiter: cfg.RateLimiter, rate: cfg.RatePerSecond, burst: cfg.RateBurst, rateCache: map[string]planRate{}, requireDeviceSignature: cfg.RequireDeviceSignature}
	s.routes()
	return s, nil
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	s.mux.HandleFunc("GET /readyz", s.ready)
	s.mux.Handle("GET /metrics", s.metrics.Handler())

	s.mux.HandleFunc("GET /v1/tenants/{tenant}/model", s.model)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/entities/{entity}/{id}", s.getEntity)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/entities", s.listEntities)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/entities", s.createEntity)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/workspaces/{workspace}", s.workspace)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/workspaces/{workspace}/schema", s.workspaceSchema)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/grants", s.issueGrant)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/grants", s.listGrants)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/grants/{grant}/revoke", s.revokeGrant)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/execute", s.execute)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/audit", s.audit)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/audit/export", s.auditExport)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/audit/exports", s.createAuditExportJob)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/audit/exports", s.auditExportJobs)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/audit/exports/{job}", s.auditExportJob)

	s.mux.HandleFunc("GET /v1/tenants/{tenant}/model-releases", s.modelReleases)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/model-releases", s.createModelRelease)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/model-releases/{version}", s.modelRelease)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/model-releases/{version}/publish", s.publishModelRelease)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/model-releases/{version}/eom/elements/{element}/approve", s.approveEOMElement)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/model-releases/{version}/gray", s.grayModelRelease)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/model-releases/{version}/activate", s.activateModelRelease)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/model-releases/{version}/rollback", s.rollbackModelRelease)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/model-diff", s.modelDiff)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/model-compile", s.compileModel)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/model-releases/{version}/migration/preview", s.modelMigrationPreview)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/model-releases/{version}/migration/run", s.modelMigrationRun)

	s.mux.HandleFunc("GET /v1/tenants/{tenant}/operating", s.operatingSnapshot)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/operating/goals", s.operatingGoals)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/operating/goals", s.createOperatingGoal)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/operating/plans", s.createOperatingPlan)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/operating/objectives/plan", s.createOperatingObjectivePlan)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/operating/activities/{activity}/actual", s.setOperatingActual)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/operating/facts", s.operatingFacts)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/operating/facts", s.putOperatingFact)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/operating/metric-bindings", s.operatingMetricBindings)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/operating/metric-bindings", s.putOperatingMetricBinding)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/operating/activities/{activity}/recompute", s.recomputeOperatingOutcome)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/operating/model-change-proposals", s.modelChangeProposals)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/operating/activities/{activity}/model-change-proposal", s.proposeModelChange)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/operating/model-change-proposals/{proposal}/decide", s.decideModelChangeProposal)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/operating/model-change-proposals/{proposal}/apply", s.applyModelChangeProposal)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/operating/model-change-proposals/{proposal}/rollback", s.rollbackModelChangeProposal)
	s.mux.HandleFunc("PATCH /v1/tenants/{tenant}/operating/tasks/{task}", s.updateOperatingTask)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/operating/tasks/{task}/dispatch", s.dispatchOperatingTask)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/operating/objectives/{objective}/step", s.stepOperatingObjective)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/eep/sessions", s.eepSessions)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/eep/sessions/{session}", s.eepSession)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/eep/sessions/{session}/transition", s.transitionEEPSession)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/eep/sessions/{session}/verify", s.verifyEEPSession)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/eep/async", s.asyncJobs)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/eep/async", s.submitAsyncExecution)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/eep/async/{job}", s.asyncJob)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/eep/unknown-results", s.unknownResults)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/eep/unknown-results", s.reportUnknownResult)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/eep/unknown-results/{unknown}/resolve", s.resolveUnknownResult)

	s.mux.HandleFunc("GET /v1/tenants/{tenant}/capabilities/definitions", s.capabilityDefinitions)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/capabilities/definitions", s.putCapabilityDefinition)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/capabilities/providers", s.capabilityProviders)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/capabilities/providers", s.putCapabilityProvider)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/capabilities/map", s.capabilityMap)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/capabilities/portfolio", s.capabilityPortfolio)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/capabilities/portfolio/assess", s.capabilityPortfolioAssess)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/capabilities/accountability", s.accountabilityAssignments)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/capabilities/accountability", s.putAccountabilityAssignment)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/capabilities/bindings", s.capabilityBindings)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/capabilities/scores", s.putCapabilityScore)

	s.mux.HandleFunc("GET /v1/tenants/{tenant}/data/contracts", s.dataContracts)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/data/contracts", s.putDataContract)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/data/connectors", s.dataConnectors)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/data/connectors", s.createDataConnector)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/data/connectors/{connector}/sync", s.syncDataConnector)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/data/sync-runs", s.dataSyncRuns)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/data/lineage", s.dataLineage)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/data/lineage/fields", s.dataFieldLineage)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/data/events", s.appendDataEvent)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/data/events", s.dataEvents)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/data/events/replay", s.dataEventReplay)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/data/access", s.dataAccess)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/experience/role-schemas", s.roleSchemas)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/experience/role-schemas", s.putRoleSchema)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/experience/role-schemas/{entity}/{role}", s.roleSchema)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/experience/model-schema", s.experienceModelSchema)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/organizations/group/consolidate", s.consolidateGroup)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/scim/v2/Users", s.scimUsers)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/scim/v2/Users", s.putSCIMUser)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/scim/v2/Users/{user}", s.scimUser)
	s.mux.HandleFunc("PUT /v1/tenants/{tenant}/scim/v2/Users/{user}", s.putSCIMUser)
	s.mux.HandleFunc("DELETE /v1/tenants/{tenant}/scim/v2/Users/{user}", s.deleteSCIMUser)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/scim/v2/Groups", s.putSCIMGroup)
	s.mux.HandleFunc("PUT /v1/tenants/{tenant}/scim/v2/Groups/{group}", s.putSCIMGroup)

	s.mux.HandleFunc("GET /v1/tenants/{tenant}/agents", s.agentProfiles)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/agents", s.putAgentProfile)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/agents/{agent}/runs", s.startAgentRun)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/agent-runs", s.agentRuns)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/agent-runs/{run}/steps", s.recordAgentStep)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/agent-runs/{run}/tools/{tool}", s.runAgentTool)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/agent-runs/{run}/finish", s.finishAgentRun)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/agent-runs/{run}/auto", s.autoAgentRun)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/agent-proposals", s.agentProposals)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/agent-proposals", s.saveAgentProposal)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/agent-proposals/{proposal}/execute", s.executeAgentProposal)

	s.p5Routes()

	s.mux.HandleFunc("GET /v1/tenants/{tenant}/policies", s.policyRules)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/policies", s.putPolicyRule)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/policies/decide", s.decidePolicy)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/policies/simulate", s.simulatePolicy)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/policy-decisions", s.policyDecisions)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/risks", s.risks)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/risks", s.putRisk)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/trust/{actor}", s.trust)
	s.mux.HandleFunc("PUT /v1/tenants/{tenant}/trust/{actor}", s.putTrust)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/approvals", s.approvals)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/approvals", s.putApproval)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/approvals/{approval}/decide", s.decideApproval)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/delegations", s.delegations)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/delegations", s.putDelegation)

	s.mux.HandleFunc("POST /alerts/relay", s.oncallRelay)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/billing", s.billing)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/usage", s.usage)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/invoices", s.invoices)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/billing/checkout", s.createCheckout)
	s.mux.HandleFunc("POST /billing/stripe/webhook", s.stripeWebhook)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/api-keys", s.apiKeys)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/api-keys", s.createAPIKey)
	s.mux.HandleFunc("DELETE /v1/tenants/{tenant}/api-keys/{prefix}", s.revokeAPIKey)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/providers", s.providers)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/providers/slo", s.providerSLO)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/providers", s.createProvider)
	s.mux.HandleFunc("PATCH /v1/tenants/{tenant}/providers/{provider}", s.patchProvider)
	s.mux.HandleFunc("GET /v1/tenants/{tenant}/provider-jobs", s.providerJobs)
	s.mux.HandleFunc("POST /v1/tenants/{tenant}/provider-jobs/{job}/retry", s.retryProviderJob)

	s.mux.HandleFunc("GET /v1/platform/overview", s.platformOverview)
	s.mux.HandleFunc("GET /v1/platform/plans", s.platformPlans)
	s.mux.HandleFunc("GET /v1/platform/tenants", s.platformTenants)
	s.mux.HandleFunc("POST /v1/platform/tenants", s.createTenant)
	s.mux.HandleFunc("PATCH /v1/platform/tenants/{tenant}/plan", s.platformSetPlan)
	s.mux.HandleFunc("PATCH /v1/platform/tenants/{tenant}/status", s.platformSetStatus)
	s.mux.HandleFunc("GET /v1/platform/invoices", s.platformInvoices)
	s.mux.HandleFunc("POST /v1/platform/invoices", s.createInvoice)
	s.mux.HandleFunc("POST /v1/platform/invoices/generate", s.generateInvoices)
	s.mux.HandleFunc("POST /v1/platform/invoices/{invoice}/pay", s.platformPayInvoice)
	s.mux.HandleFunc("POST /v1/platform/invoices/{invoice}/void", s.platformVoidInvoice)
	s.mux.HandleFunc("GET /v1/platform/provider-jobs", s.platformProviderJobs)
	s.mux.HandleFunc("POST /v1/platform/provider-jobs/{job}/retry", s.platformRetryProviderJob)
}

func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		requestID := requestIDFrom(r)
		w.Header().Set("X-Request-ID", requestID)
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		sw.Header().Set("X-Content-Type-Options", "nosniff")
		sw.Header().Set("X-Frame-Options", "DENY")
		sw.Header().Set("Referrer-Policy", "no-referrer")
		if tenant := tenantFromAPIPath(r.URL.Path); tenant != "" && !s.allow(r.Context(), tenant, clientIP(r)+"|"+tenant) {
			sw.Header().Set("Retry-After", "1")
			writeError(sw, http.StatusTooManyRequests, "rate limit exceeded")
			s.metrics.Observe(r.Method, routeLabelForRequest(r), sw.status, time.Since(start))
			return
		}
		s.mux.ServeHTTP(sw, r)
		s.metrics.Observe(r.Method, routeLabelForRequest(r), sw.status, time.Since(start))
	})
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}

// allow applies the tenant plan's rate limits through a process-local or
// shared decider. Plan lookup is cached for a short period so each request does
// not hit PostgreSQL.
func (s *Server) allow(ctx context.Context, tenant, key string) bool {
	rate, burst := s.planRates(ctx, tenant)
	if plan, ok := s.limiter.(ratelimit.PlanDecider); ok {
		return plan.AllowWith(key, rate, burst)
	}
	return s.limiter.Allow(key)
}

func (s *Server) planRates(ctx context.Context, tenant string) (int, int) {
	if s.control == nil {
		return s.rate, s.burst
	}
	now := time.Now()
	s.rateMu.Lock()
	if cached, ok := s.rateCache[tenant]; ok && now.Before(cached.expires) {
		s.rateMu.Unlock()
		return cached.rate, cached.burst
	}
	s.rateMu.Unlock()
	rate, burst := s.rate, s.burst
	if sub, err := s.control.Billing(ctx, tenant); err == nil && sub != nil {
		if sub.RateLimit > 0 {
			rate = sub.RateLimit
		}
		if sub.RateBurst > 0 {
			burst = sub.RateBurst
		}
	}
	s.rateMu.Lock()
	if len(s.rateCache) > 10000 {
		for k, v := range s.rateCache {
			if now.After(v.expires) {
				delete(s.rateCache, k)
			}
		}
	}
	s.rateCache[tenant] = planRate{rate: rate, burst: burst, expires: now.Add(30 * time.Second)}
	s.rateMu.Unlock()
	return rate, burst
}

func requestIDFrom(r *http.Request) string {
	if candidate := strings.TrimSpace(r.Header.Get("X-Request-ID")); len(candidate) >= 8 && len(candidate) <= 64 {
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

func tenantFromAPIPath(path string) string {
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(parts) >= 4 && parts[0] == "v1" && parts[1] == "tenants" {
		return parts[2]
	}
	return ""
}

func routeLabelForRequest(r *http.Request) string {
	if pattern := strings.TrimSpace(r.Pattern); pattern != "" {
		if space := strings.IndexByte(pattern, ' '); space >= 0 {
			return strings.TrimSpace(pattern[space+1:])
		}
		return pattern
	}
	return routeLabel(r.URL.Path)
}

func routeLabel(path string) string {
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(parts) >= 2 && parts[0] == "v1" && parts[1] == "platform" {
		if len(parts) == 3 {
			return "/v1/platform/" + parts[2]
		}
		return "/v1/platform/{resource}"
	}
	if len(parts) < 4 || parts[0] != "v1" || parts[1] != "tenants" {
		return path
	}
	parts[2] = "{tenant}"
	switch {
	case len(parts) == 4:
		return "/" + strings.Join(parts, "/")
	case len(parts) == 5 && parts[3] == "entities":
		return "/v1/tenants/{tenant}/entities"
	case len(parts) == 6 && parts[3] == "entities":
		parts[4] = "{entity}"
		parts[5] = "{id}"
	case len(parts) == 5 && parts[3] == "workspaces":
		parts[4] = "{workspace}"
	case len(parts) == 5 && parts[3] == "grants":
		return "/v1/tenants/{tenant}/grants"
	case len(parts) == 6 && parts[3] == "grants" && parts[5] == "revoke":
		parts[4] = "{grant}"
		return "/" + strings.Join(parts, "/")
	case len(parts) == 7 && parts[3] == "eep" && parts[4] == "sessions" && parts[6] == "verify":
		parts[5] = "{session}"
		return "/" + strings.Join(parts, "/")
	case len(parts) == 5 && parts[3] == "execute":
		return "/v1/tenants/{tenant}/execute"
	case len(parts) == 5 && parts[3] == "audit":
		return "/v1/tenants/{tenant}/audit"
	case len(parts) == 5 && (parts[3] == "billing" || parts[3] == "usage" || parts[3] == "invoices" || parts[3] == "providers" || parts[3] == "api-keys" || parts[3] == "provider-jobs"):
		return "/v1/tenants/{tenant}/" + parts[3]
	}
	return "/" + strings.Join(parts, "/")
}

func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := s.backend.Ready(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable", "error": "dependency check failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (s *Server) providerSLO(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.authn(w, r, tenant, "capability.network.read"); !ok {
		return
	}
	backend, ok := s.backend.(ProviderSLOBackend)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "provider SLO is not configured"})
		return
	}
	rows, err := backend.ProviderSLO(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "slo": rows})
}

func (s *Server) model(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	p, ok := s.authn(w, r, tenant, "model.read")
	if !ok {
		return
	}
	c, ok2 := s.backend.ActiveModel(tenant)
	if !ok2 {
		writeError(w, http.StatusNotFound, "no active model")
		return
	}
	writeJSON(w, http.StatusOK, modelView(c, p))
}

func (s *Server) getEntity(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	p, ok := s.authn(w, r, tenant, "entity.read")
	if !ok {
		return
	}
	inst, err := s.backend.Get(r.Context(), tenant, r.PathValue("entity"), r.PathValue("id"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.projectEntity(r.Context(), tenant, r.PathValue("entity"), inst, p.Roles))
}

func (s *Server) allowedFields(ctx context.Context, tenant, entityType string, roles []string) (map[string]bool, error) {
	if s.full == nil || len(roles) == 0 {
		return nil, nil
	}
	allowed := map[string]bool{}
	found := false
	var firstErr error
	for _, role := range roles {
		roleSchema, err := s.full.RoleSchema(ctx, tenant, entityType, role)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		found = true
		for _, field := range roleSchema.Fields {
			allowed[field] = true
		}
		for _, hidden := range roleSchema.HiddenFields {
			delete(allowed, hidden)
		}
	}
	if !found {
		if firstErr == nil {
			firstErr = errors.New("no experience projection for " + entityType)
		}
		return map[string]bool{}, firstErr
	}
	return allowed, nil
}

// projectEntity enforces the role schema on every entity read path, not only on
// workspace views. A missing schema fails closed to no attributes.
func (s *Server) projectEntity(ctx context.Context, tenant, entityType string, inst *runtime.Instance, roles []string) *runtime.Instance {
	if inst == nil || s.full == nil {
		return inst
	}
	if len(roles) == 0 {
		copy := *inst
		copy.Attributes = map[string]any{}
		return &copy
	}
	allowed, err := s.allowedFields(ctx, tenant, entityType, roles)
	if err != nil {
		copy := *inst
		copy.Attributes = map[string]any{}
		return &copy
	}
	copy := *inst
	copy.Attributes = map[string]any{}
	for key, value := range inst.Attributes {
		if allowed[key] {
			copy.Attributes[key] = value
		}
	}
	return &copy
}

func (s *Server) listEntities(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	p, ok := s.authn(w, r, tenant, "entity.read")
	if !ok {
		return
	}
	lister, ok := s.backend.(EntityLister)
	if !ok {
		writeError(w, http.StatusNotImplemented, "entity listing is not configured")
		return
	}
	typeName := strings.TrimSpace(r.URL.Query().Get("entity_type"))
	if typeName == "" {
		typeName = strings.TrimSpace(r.URL.Query().Get("type"))
	}
	if typeName == "" {
		writeError(w, http.StatusBadRequest, "entity_type is required")
		return
	}
	limit := queryLimit(r, 100, 500)
	cursor := strings.TrimSpace(r.URL.Query().Get("page_token"))
	paged := r.URL.Query().Get("paged") == "1" || r.URL.Query().Get("paged") == "true"
	if paged {
		if pager, ok := s.backend.(PagedEntityLister); ok {
			page, next, err := pager.ListEntitiesPage(r.Context(), tenant, typeName, limit, cursor)
			if err != nil {
				writeAppError(w, err)
				return
			}
			for i := range page {
				page[i] = s.projectEntity(r.Context(), tenant, typeName, page[i], p.Roles)
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"tenant_id": tenant, "entity_type": typeName, "entities": page, "next_page_token": next,
			})
			return
		}
	}
	out, err := lister.ListEntities(r.Context(), tenant, typeName, limit)
	if err != nil {
		writeAppError(w, err)
		return
	}
	for i := range out {
		out[i] = s.projectEntity(r.Context(), tenant, typeName, out[i], p.Roles)
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "entity_type": typeName, "entities": out})
}

func (s *Server) createEntity(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	p, ok := s.authn(w, r, tenant, "entity.write")
	if !ok {
		return
	}
	var body struct {
		EntityType string         `json:"entity_type"`
		ID         string         `json:"id"`
		Attributes map[string]any `json:"attributes"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if allowed, err := s.allowedFields(r.Context(), tenant, body.EntityType, p.Roles); err != nil {
		writeError(w, http.StatusForbidden, "no experience projection for "+body.EntityType)
		return
	} else if allowed != nil {
		for field := range body.Attributes {
			if !allowed[field] {
				writeError(w, http.StatusForbidden, "field "+field+" is not writable by this role")
				return
			}
		}
	}
	inst, err := s.backend.Create(r.Context(), tenant, body.EntityType, body.ID, body.Attributes)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, s.projectEntity(r.Context(), tenant, body.EntityType, inst, p.Roles))
}

func (s *Server) workspace(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	p, ok := s.authn(w, r, tenant, "entity.read")
	if !ok {
		return
	}
	c, ok2 := s.backend.ActiveModel(tenant)
	if !ok2 {
		writeError(w, http.StatusNotFound, "no active model")
		return
	}
	wsID := r.PathValue("workspace")
	var workspace *kernel.Workspace
	for i := range c.Package.Workspaces {
		if c.Package.Workspaces[i].ID == wsID {
			w := c.Package.Workspaces[i]
			workspace = &w
			break
		}
	}
	if workspace == nil {
		writeError(w, http.StatusNotFound, "workspace not found")
		return
	}
	if !roleAllowed(p.Roles, workspace.Roles) {
		writeError(w, http.StatusForbidden, "role is not allowed for this workspace")
		return
	}
	selectedRole := p.Roles[0]
	for _, r := range p.Roles {
		for _, allowed := range workspace.Roles {
			if r == allowed {
				selectedRole = r
				break
			}
		}
	}
	entityID := r.URL.Query().Get("entity_id")
	if entityID == "" {
		writeError(w, http.StatusBadRequest, "entity_id is required")
		return
	}
	inst, err := s.backend.Get(r.Context(), tenant, workspace.Entity, entityID)
	if err != nil {
		writeAppError(w, err)
		return
	}
	view := map[string]any{"workspace_id": workspace.ID, "name": workspace.Name, "entity_type": workspace.Entity, "entity_id": entityID, "role": selectedRole, "fields": []string{}, "values": map[string]any{}, "actions": []map[string]any{}}
	allowedFields := map[string]bool{}
	for _, field := range workspace.Fields {
		allowedFields[field] = true
	}
	if s.full != nil {
		roleSchema, err := s.full.RoleSchema(r.Context(), tenant, workspace.Entity, selectedRole)
		if err != nil {
			writeError(w, http.StatusForbidden, "no experience projection for "+workspace.Entity+"/"+selectedRole)
			return
		}
		allowedFields = map[string]bool{}
		for _, field := range roleSchema.Fields {
			allowedFields[field] = true
		}
		for _, hidden := range roleSchema.HiddenFields {
			delete(allowedFields, hidden)
		}
	}
	fields := []string{}
	values := map[string]any{}
	for _, f := range workspace.Fields {
		if !allowedFields[f] {
			continue
		}
		if f == "state" {
			fields = append(fields, f)
			values[f] = inst.State
			continue
		}
		if v, ok := inst.Attributes[f]; ok {
			fields = append(fields, f)
			values[f] = v
		}
	}
	actions := []map[string]any{}
	for _, a := range workspace.Actions {
		allowed, err := s.backend.Allowed(r.Context(), tenant, p.Roles, a.Permission)
		if err != nil {
			writeAppError(w, err)
			return
		}
		cmd, hasCommand := c.Package.Command(workspace.Entity, a.Name)
		if !hasCommand || !containsState(cmd.From, inst.State) {
			continue
		}
		if allowed {
			action := map[string]any{"name": a.Name, "permission": a.Permission, "capability": cmd.Capability, "risk": cmd.Risk, "from": cmd.From, "to": cmd.To}
			actions = append(actions, action)
		}
	}
	view["fields"] = fields
	view["values"] = values
	view["actions"] = actions
	view["kind"] = workspace.Kind
	view["sections"] = workspace.Sections
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) workspaceSchema(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.authn(w, r, tenant, "entity.read"); !ok {
		return
	}
	c, ok := s.backend.ActiveModel(tenant)
	if !ok {
		writeError(w, http.StatusNotFound, "no active model")
		return
	}
	wsID := r.PathValue("workspace")
	var workspace *kernel.Workspace
	for i := range c.Package.Workspaces {
		if c.Package.Workspaces[i].ID == wsID {
			w := c.Package.Workspaces[i]
			workspace = &w
			break
		}
	}
	if workspace == nil {
		writeError(w, http.StatusNotFound, "workspace not found")
		return
	}
	p, ok := s.authn(w, r, tenant, "entity.read")
	if !ok {
		return
	}
	if !roleAllowed(p.Roles, workspace.Roles) {
		writeError(w, http.StatusForbidden, "role is not allowed for this workspace")
		return
	}
	sections := workspace.Sections
	if len(sections) == 0 {
		sections = []kernel.WorkspaceSection{{
			ID: "detail", Title: "Details", Type: "detail", Fields: workspace.Fields,
			Actions: actionNames(workspace.Actions),
		}}
	}
	fieldDefs := []map[string]any{}
	for _, entity := range c.Package.Entities {
		if entity.Name != workspace.Entity {
			continue
		}
		for _, attr := range entity.Attributes {
			fieldDefs = append(fieldDefs, map[string]any{"name": attr.Name, "type": attr.Type, "required": attr.Required})
		}
		break
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"workspace_id": workspace.ID, "name": workspace.Name, "kind": workspace.Kind,
		"entity_type": workspace.Entity, "roles": workspace.Roles,
		"fields": workspace.Fields, "field_defs": fieldDefs, "actions": workspace.Actions, "sections": sections,
	})
}

type grantManager interface {
	ListGrants(ctx context.Context, tenantID, entityType, entityID string, limit int) ([]eep.Grant, error)
	RevokeGrant(ctx context.Context, tenantID, grantID, actorID, reason string) error
}

func (s *Server) listGrants(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	p, ok := s.authn(w, r, tenant, "grant.issue", "execution.request")
	if !ok {
		return
	}
	manager, ok := s.backend.(grantManager)
	if !ok {
		writeError(w, http.StatusNotImplemented, "grant listing is not configured")
		return
	}
	out, err := manager.ListGrants(r.Context(), tenant, strings.TrimSpace(r.URL.Query().Get("entity_type")),
		strings.TrimSpace(r.URL.Query().Get("entity_id")), queryLimit(r, 100, 500))
	if err != nil {
		writeAppError(w, err)
		return
	}
	if !p.Allows("grant.issue") {
		visible := make([]eep.Grant, 0, len(out))
		for _, grant := range out {
			if grant.ActorID == p.ActorID || grant.OwnerID == p.ActorID {
				visible = append(visible, grant)
			}
		}
		out = visible
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "grants": out})
}

func (s *Server) revokeGrant(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	p, ok := s.authn(w, r, tenant, "grant.issue")
	if !ok {
		return
	}
	manager, ok := s.backend.(grantManager)
	if !ok {
		writeError(w, http.StatusNotImplemented, "grant revocation is not configured")
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if r.ContentLength > 0 && !decodeJSON(w, r, &body) {
		return
	}
	if err := manager.RevokeGrant(r.Context(), tenant, r.PathValue("grant"), p.ActorID, body.Reason); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "grant_id": r.PathValue("grant"), "status": "revoked"})
}

func (s *Server) issueGrant(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	p, ok := s.authn(w, r, tenant, "grant.issue")
	if !ok {
		return
	}
	var body struct {
		GrantID           string           `json:"grant_id"`
		OwnerID           string           `json:"owner_id"`
		OwnerKind         string           `json:"owner_kind"`
		ActorID           string           `json:"actor_id"`
		ActorKind         string           `json:"actor_kind"`
		IssuerID          string           `json:"issuer_id"`
		AuthorizerID      string           `json:"authorizer_id"`
		Capability        string           `json:"capability"`
		Command           string           `json:"command"`
		ModelVersion      string           `json:"model_version"`
		EntityType        string           `json:"entity_type"`
		EntityID          string           `json:"entity_id"`
		Permission        string           `json:"permission"`
		Risk              string           `json:"risk"`
		RiskClass         string           `json:"risk_class"`
		MaxCalls          int              `json:"max_calls"`
		ExpiresAt         string           `json:"expires_at"`
		NotBefore         string           `json:"not_before"`
		ApprovalID        string           `json:"approval_id"`
		ApprovalIDs       []string         `json:"approval_ids"`
		RequiredApprovals int              `json:"required_approvals"`
		DelegatedFrom     string           `json:"delegated_from"`
		Scope             *eep.GrantScope  `json:"scope"`
		Limits            *eep.GrantLimits `json:"limits"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.OwnerKind == "" {
		body.OwnerKind = "human"
	}
	if body.MaxCalls <= 0 {
		body.MaxCalls = 1
	}
	if body.ActorID == "" {
		body.ActorID = p.ActorID
	}
	if body.IssuerID == "" {
		body.IssuerID = p.ActorID
	}
	expires := time.Now().UTC().Add(time.Hour)
	if body.ExpiresAt != "" {
		parsed, err := time.Parse(time.RFC3339, body.ExpiresAt)
		if err != nil {
			writeError(w, http.StatusBadRequest, "expires_at must be RFC3339")
			return
		}
		expires = parsed
	}
	var notBefore time.Time
	if body.NotBefore != "" {
		parsed, err := time.Parse(time.RFC3339, body.NotBefore)
		if err != nil {
			writeError(w, http.StatusBadRequest, "not_before must be RFC3339")
			return
		}
		notBefore = parsed
	}
	g := eep.Grant{
		ID: body.GrantID, TenantID: tenant, OwnerID: body.OwnerID, OwnerKind: body.OwnerKind,
		ActorID: body.ActorID, ActorKind: body.ActorKind, IssuerID: body.IssuerID, AuthorizerID: body.AuthorizerID,
		Capability: body.Capability, Command: body.Command, ModelVersion: body.ModelVersion,
		EntityType: body.EntityType, EntityID: body.EntityID,
		Permission: body.Permission, Risk: body.Risk, RiskClass: body.RiskClass, MaxCalls: body.MaxCalls,
		ExpiresAt: expires, NotBefore: notBefore, ApprovalID: body.ApprovalID, ApprovalIDs: body.ApprovalIDs,
		RequiredApprovals: body.RequiredApprovals, DelegatedFrom: body.DelegatedFrom,
		Scope: body.Scope, Limits: body.Limits,
	}
	if g.Scope == nil {
		g.Scope = &eep.GrantScope{}
	}
	if g.Limits == nil {
		g.Limits = &eep.GrantLimits{MaxCalls: body.MaxCalls}
	}
	stored, err := s.backend.IssueGrant(r.Context(), identityOf(p), g)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, stored)
}

func (s *Server) execute(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	p, ok := s.authn(w, r, tenant, "execution.request")
	if !ok {
		return
	}
	var body struct {
		RequestID   string         `json:"request_id"`
		RequesterID string         `json:"requester_id"`
		GrantID     string         `json:"grant_id"`
		Capability  string         `json:"capability"`
		EntityType  string         `json:"entity_type"`
		EntityID    string         `json:"entity_id"`
		Command     string         `json:"command"`
		OrgNodeID   string         `json:"org_node_id"`
		Environment string         `json:"environment"`
		DataClasses []string       `json:"data_classes"`
		AmountCents int64          `json:"amount_cents"`
		Attributes  map[string]any `json:"attributes,omitempty"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.RequesterID == "" {
		body.RequesterID = p.ActorID
	}
	if strings.EqualFold(body.Command, "UpdateAttributes") {
		allowed, err := s.allowedFields(r.Context(), tenant, body.EntityType, p.Roles)
		if err != nil {
			writeError(w, http.StatusForbidden, "no experience projection for "+body.EntityType)
			return
		}
		if allowed != nil {
			for field := range body.Attributes {
				if !allowed[field] {
					writeError(w, http.StatusForbidden, "field "+field+" is not writable by this role")
					return
				}
			}
		}
	}
	res, err := s.backend.Execute(r.Context(), eep.Request{
		ID: body.RequestID, TenantID: tenant, Actor: identityOf(p), RequesterID: body.RequesterID,
		GrantID: body.GrantID, Capability: body.Capability, EntityType: body.EntityType, EntityID: body.EntityID,
		Command: body.Command, OrgNodeID: body.OrgNodeID, Environment: body.Environment,
		DataClasses: body.DataClasses, AmountCents: body.AmountCents,
		Attributes: body.Attributes,
	})
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) submitAsyncExecution(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	p, ok := s.authn(w, r, tenant, "execution.request")
	if !ok {
		return
	}
	async, ok := s.backend.(AsyncBackend)
	if !ok {
		writeError(w, http.StatusNotImplemented, "async execution is not configured")
		return
	}
	var body struct {
		RequestID   string         `json:"request_id"`
		RequesterID string         `json:"requester_id"`
		GrantID     string         `json:"grant_id"`
		Capability  string         `json:"capability"`
		EntityType  string         `json:"entity_type"`
		EntityID    string         `json:"entity_id"`
		Command     string         `json:"command"`
		OrgNodeID   string         `json:"org_node_id"`
		Environment string         `json:"environment"`
		DataClasses []string       `json:"data_classes"`
		AmountCents int64          `json:"amount_cents"`
		Attributes  map[string]any `json:"attributes,omitempty"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.RequesterID == "" {
		body.RequesterID = p.ActorID
	}
	if strings.EqualFold(body.Command, "UpdateAttributes") {
		allowed, err := s.allowedFields(r.Context(), tenant, body.EntityType, p.Roles)
		if err != nil {
			writeError(w, http.StatusForbidden, "no experience projection for "+body.EntityType)
			return
		}
		if allowed != nil {
			for field := range body.Attributes {
				if !allowed[field] {
					writeError(w, http.StatusForbidden, "field "+field+" is not writable by this role")
					return
				}
			}
		}
	}
	job, err := async.SubmitAsyncExecution(r.Context(), eep.Request{
		ID: body.RequestID, TenantID: tenant, Actor: identityOf(p), RequesterID: body.RequesterID,
		GrantID: body.GrantID, Capability: body.Capability, EntityType: body.EntityType, EntityID: body.EntityID,
		Command: body.Command, OrgNodeID: body.OrgNodeID, Environment: body.Environment,
		DataClasses: body.DataClasses, AmountCents: body.AmountCents,
		Attributes: body.Attributes,
	})
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

func (s *Server) asyncJob(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.authn(w, r, tenant, "governance.read"); !ok {
		return
	}
	async, ok := s.backend.(AsyncBackend)
	if !ok {
		writeError(w, http.StatusNotImplemented, "async execution is not configured")
		return
	}
	job, err := async.AsyncJob(r.Context(), tenant, r.PathValue("job"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (s *Server) asyncJobs(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.authn(w, r, tenant, "governance.read"); !ok {
		return
	}
	async, ok := s.backend.(AsyncBackend)
	if !ok {
		writeError(w, http.StatusNotImplemented, "async execution is not configured")
		return
	}
	limit := 50
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 || n > 200 {
			writeError(w, http.StatusBadRequest, "limit must be 1..200")
			return
		}
		limit = n
	}
	jobs, err := async.AsyncJobs(r.Context(), tenant, limit)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "jobs": jobs})
}

func (s *Server) audit(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.authn(w, r, tenant, "audit.read"); !ok {
		return
	}
	limit := 100
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 || n > 1000 {
			writeError(w, http.StatusBadRequest, "limit must be 1..1000")
			return
		}
		limit = n
	}
	entries, err := s.backend.Audit(r.Context(), tenant, limit)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "entries": entries})
}

func (s *Server) auditExport(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.authn(w, r, tenant, "audit.read"); !ok {
		return
	}
	limit := 100
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 || n > 1000 {
			writeError(w, http.StatusBadRequest, "limit must be 1..1000")
			return
		}
		limit = n
	}
	entries, err := s.backend.Audit(r.Context(), tenant, limit)
	if err != nil {
		writeAppError(w, err)
		return
	}
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	if format == "" {
		format = "json"
	}
	w.Header().Set("X-EOI-Audit-Count", strconv.Itoa(len(entries)))
	switch format {
	case "json":
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		writeJSON(w, http.StatusOK, map[string]any{
			"tenant_id": tenant, "exported_at": time.Now().UTC(), "count": len(entries), "entries": entries,
		})
	case "csv":
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="eoi-audit.csv"`)
		w.WriteHeader(http.StatusOK)
		cw := csv.NewWriter(w)
		_ = cw.Write([]string{"seq", "tenant_id", "actor_id", "action", "subject", "result", "prev_hash", "hash", "at"})
		for _, e := range entries {
			_ = cw.Write([]string{
				strconv.Itoa(e.Seq), e.TenantID, e.ActorID, e.Action, e.Subject, e.Result, e.PrevHash, e.Hash, e.At.UTC().Format(time.RFC3339Nano),
			})
		}
		cw.Flush()
	default:
		writeError(w, http.StatusBadRequest, "format must be json or csv")
	}
}

func (s *Server) authn(w http.ResponseWriter, r *http.Request, tenant string, permissions ...string) (*authn.Principal, bool) {
	p, ok := s.principal(w, r)
	if !ok {
		return nil, false
	}
	if p.TenantID != tenant {
		writeError(w, http.StatusForbidden, "authenticated tenant does not match request tenant")
		return nil, false
	}
	if s.status != nil {
		status, err := s.status.TenantStatus(r.Context(), tenant)
		if err != nil || status != "active" {
			writeError(w, http.StatusForbidden, "tenant is suspended or unavailable")
			return nil, false
		}
	}
	allowed := false
	for _, permission := range permissions {
		if p.Allows(permission) {
			allowed = true
			break
		}
	}
	if !allowed {
		writeError(w, http.StatusForbidden, "permission denied")
		return nil, false
	}
	return p, true
}

func (s *Server) principal(w http.ResponseWriter, r *http.Request) (*authn.Principal, bool) {
	p, err := s.auth.AuthenticatePrincipal(r)
	if err != nil {
		writeAuthError(w, err)
		return nil, false
	}
	if p.Method == authn.SessionMethod && r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
		if p.CSRF == "" || r.Header.Get("X-CSRF-Token") != p.CSRF {
			writeError(w, http.StatusForbidden, "csrf token is missing or invalid")
			return nil, false
		}
	}
	return p, true
}

func (s *Server) platformAuth(w http.ResponseWriter, r *http.Request) (*authn.Principal, bool) {
	p, ok := s.principal(w, r)
	if !ok {
		return nil, false
	}
	if !p.Allows("platform.admin") {
		writeError(w, http.StatusForbidden, "platform administrator permission required")
		return nil, false
	}
	return p, true
}

func (s *Server) controlReady(w http.ResponseWriter) bool {
	if s.control == nil {
		writeError(w, http.StatusNotImplemented, "commercial control plane is not configured")
		return false
	}
	return true
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if r.Body == nil {
		writeError(w, http.StatusBadRequest, "request body is required")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return false
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "single JSON object required")
		return false
	}
	return true
}

func writeAuthError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, authn.ErrTenantForbidden), errors.Is(err, authn.ErrForbidden):
		writeError(w, http.StatusForbidden, err.Error())
	default:
		writeError(w, http.StatusUnauthorized, "authentication required")
	}
}

func writeAppError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, billing.ErrQuotaExceeded):
		writeError(w, http.StatusPaymentRequired, err.Error())
	case errors.Is(err, billing.ErrSeatQuotaExceeded):
		writeError(w, http.StatusPaymentRequired, err.Error())
	case errors.Is(err, billing.ErrFeatureNotAllowed):
		writeError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, billing.ErrPlanNotFound), errors.Is(err, billing.ErrInvoiceNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, billing.ErrInvoiceNotOpen):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, runtime.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, runtime.ErrTransition), errors.Is(err, runtime.ErrValidation):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, operating.ErrInvalid), errors.Is(err, operating.ErrObjectiveInvalid), errors.Is(err, data.ErrInvalid),
		errors.Is(err, capability.ErrInvalid), errors.Is(err, capability.ErrContractInvalid),
		errors.Is(err, governance.ErrSeparationOfDuties),
		errors.Is(err, intelligence.ErrProposal), errors.Is(err, intelligence.ErrAgent),
		errors.Is(err, organization.ErrNode), errors.Is(err, organization.ErrTree):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, pg.ErrNoProvider):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, eep.ErrPolicy), errors.Is(err, eep.ErrNoGrant), errors.Is(err, eep.ErrGrantScope), errors.Is(err, eep.ErrGrantExpired), errors.Is(err, eep.ErrGrantExhausted),
		errors.Is(err, eep.ErrApproval), errors.Is(err, eep.ErrRisk), errors.Is(err, eep.ErrSignature), errors.Is(err, model.ErrSignature):
		writeError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, eep.ErrSemantic), errors.Is(err, eep.ErrEventContract):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, eep.ErrSessionState):
		writeError(w, http.StatusConflict, err.Error())
	default:
		log.Printf("api internal error: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func identityOf(p *authn.Principal) governance.Identity {
	kind := "human"
	switch p.ActorType {
	case "ai_agent", "agent":
		kind = "agent"
	case "business_software", "software":
		kind = "software"
	case "physical_device", "device":
		kind = "device"
	}
	return governance.Identity{TenantID: p.TenantID, ID: p.ActorID, Kind: kind, Roles: append([]string(nil), p.Roles...)}
}

func roleAllowed(roles, allowed []string) bool {
	for _, r := range roles {
		for _, a := range allowed {
			if r == a {
				return true
			}
		}
	}
	return false
}

func containsState(from []string, current string) bool {
	for _, state := range from {
		if state == current {
			return true
		}
	}
	return false
}

func actionNames(actions []kernel.WorkspaceAction) []string {
	out := make([]string, 0, len(actions))
	for _, a := range actions {
		out = append(out, a.Name)
	}
	return out
}

func modelView(c *model.Compiled, p *authn.Principal) map[string]any {
	entities := make([]map[string]string, 0, len(c.Package.Entities))
	for _, e := range c.Package.Entities {
		entities = append(entities, map[string]string{"name": e.Name, "initial": e.Initial})
	}
	workspaces := make([]map[string]any, 0, len(c.Package.Workspaces))
	for _, w := range c.Package.Workspaces {
		workspaces = append(workspaces, map[string]any{"id": w.ID, "name": w.Name, "kind": w.Kind, "entity": w.Entity, "roles": w.Roles, "fields": w.Fields})
	}
	commands := make([]map[string]any, 0, len(c.Package.Commands))
	for _, cmd := range c.Package.Commands {
		commands = append(commands, map[string]any{"name": cmd.Name, "entity": cmd.Entity, "capability": cmd.Capability, "permission": cmd.Permission, "risk": cmd.Risk, "from": cmd.From, "to": cmd.To})
	}
	return map[string]any{"id": c.Package.ID, "version": c.Package.Version, "digest": c.Digest, "entities": entities, "workspaces": workspaces, "commands": commands, "tenant_id": p.TenantID}
}
