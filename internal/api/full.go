package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"eoi/internal/capability"
	"eoi/internal/data"
	"eoi/internal/eep"
	"eoi/internal/enterprise"
	"eoi/internal/experience"
	"eoi/internal/governance"
	"eoi/internal/intelligence"
	"eoi/internal/kernel"
	"eoi/internal/model"
	"eoi/internal/operating"
	"eoi/internal/organization"
	"eoi/internal/pg"
	"eoi/internal/toolgateway"
)

// FullBackend is the optional Full-EOI platform: model releases, operating
// runtime, capability network, data gateway, agent runtime and governance.
// It is separate from ControlBackend so the commercial-only core keeps working
// without the full surface area.
type FullBackend interface {
	ModelReleases(ctx context.Context, tenantID string) ([]pg.ModelRelease, error)
	ModelRelease(ctx context.Context, tenantID, version string) (*pg.ModelRelease, error)
	CreateModelRelease(ctx context.Context, tenantID string, pkg kernel.Package, notes, actor string) (*pg.ModelRelease, error)
	ApproveEOMElement(ctx context.Context, tenantID, version, elementID, actor string) (*kernel.Package, error)
	PublishModelRelease(ctx context.Context, tenantID, version, actor string) (*pg.ModelRelease, error)
	GrayModelRelease(ctx context.Context, tenantID, version string, percent int, actor string) (*pg.ModelRelease, error)
	ActivateModelRelease(ctx context.Context, tenantID, version, actor string) (*pg.ModelRelease, error)
	RollbackModelRelease(ctx context.Context, tenantID, version, actor string) (*pg.ModelRelease, error)
	ModelDiff(ctx context.Context, tenantID, baseVersion, nextVersion string) (*model.Diff, *model.Impact, error)
	PreviewModelMigration(ctx context.Context, tenantID, fromVersion, toVersion string) (*pg.MigrationPreview, error)
	RunModelMigration(ctx context.Context, tenantID, fromVersion, toVersion, mode string, percent int, actor string) (*pg.MigrationRun, error)

	CreateOperatingGoal(ctx context.Context, tenantID string, goal operating.Goal) (*operating.Goal, error)
	ListOperatingGoals(ctx context.Context, tenantID string) ([]operating.Goal, error)
	CreateOperatingPlan(ctx context.Context, tenantID string, goal operating.Goal, specs []operating.TaskSpec) (*operating.Plan, error)
	CreateOperatingPlanFromObjective(ctx context.Context, tenantID string, objective operating.Objective) (*operating.Plan, error)
	SetOperatingActual(ctx context.Context, tenantID, activityID string, actual float64) (*operating.Outcome, error)
	PutOperatingFact(ctx context.Context, tenantID string, fact operating.Fact) (*operating.Fact, error)
	ListOperatingFacts(ctx context.Context, tenantID, metric string) ([]operating.Fact, error)
	PutOperatingMetricBinding(ctx context.Context, tenantID string, b operating.MetricBinding) (*operating.MetricBinding, error)
	ListOperatingMetricBindings(ctx context.Context, tenantID string) ([]operating.MetricBinding, error)
	RecomputeOperatingOutcome(ctx context.Context, tenantID, activityID string) (*operating.Outcome, error)
	ProposeModelChangeFromOutcome(ctx context.Context, tenantID, activityID string) (*operating.ModelChangeProposal, error)
	ListModelChangeProposals(ctx context.Context, tenantID string) ([]operating.ModelChangeProposal, error)
	DecideModelChangeProposal(ctx context.Context, tenantID, proposalID, decision, actor string, details map[string]any) (*operating.ModelChangeProposal, error)
	ApplyModelChangeProposal(ctx context.Context, tenantID, proposalID, actor string, patch map[string]any) (*operating.ModelChangeProposal, error)
	RollbackModelChangeProposal(ctx context.Context, tenantID, proposalID, actor string) (*operating.ModelChangeProposal, error)
	OperatingSnapshot(ctx context.Context, tenantID string) (*pg.OperatingSnapshot, error)
	UpdateOperatingTask(ctx context.Context, tenantID, taskID, status string) (*operating.Task, error)
	DispatchOperatingTask(ctx context.Context, tenantID, taskID, requestID string) (*operating.Task, []string, error)
	DispatchOperatingTaskWithInput(ctx context.Context, tenantID, taskID, requestID string, input map[string]any) (*operating.Task, []string, error)
	StepOperatingObjective(ctx context.Context, tenantID, objectiveID string, conditions operating.ConditionContext) (*pg.OperatingStepResult, error)

	EEPSessions(ctx context.Context, tenantID, entityType, entityID string, limit int) ([]eep.Session, error)
	EEPSession(ctx context.Context, tenantID, sessionID string) (*eep.Session, error)
	TransitionEEPSession(ctx context.Context, tenantID, sessionID, action, actorID, reason string) (*eep.Session, error)
	UnknownResults(ctx context.Context, tenantID string) ([]eep.UnknownResult, error)
	ResolveUnknownResult(ctx context.Context, tenantID, id, resolvedBy, status string) error
	ReportUnknownResult(ctx context.Context, tenantID, sessionID, requestID, payload string) error

	PutCapabilityDefinition(ctx context.Context, tenantID string, d capability.Definition) (*capability.Definition, error)
	ListCapabilityDefinitions(ctx context.Context, tenantID string) ([]capability.Definition, error)
	PutCapabilityProvider(ctx context.Context, tenantID string, p capability.Manifest) (*capability.Manifest, error)
	ListCapabilityProviders(ctx context.Context, tenantID string) ([]capability.Manifest, error)
	CapabilityMap(ctx context.Context, tenantID string) (*capability.Map, error)
	CapabilityPortfolioAssessment(ctx context.Context, tenantID string, demand map[string]int, compositions []capability.Composition) (*pg.CapabilityPortfolioView, error)
	SaveCapabilityPortfolioRecord(ctx context.Context, tenantID string, view pg.CapabilityPortfolioView) (*capability.PortfolioAssessment, error)
	PutAccountabilityAssignment(ctx context.Context, tenantID string, a kernel.AccountabilityAssignment) (*kernel.AccountabilityAssignment, error)
	ListAccountabilityAssignments(ctx context.Context, tenantID, capabilityID string) ([]kernel.AccountabilityAssignment, error)
	SaveCapabilityBindings(ctx context.Context, tenantID string, bindings []capability.Binding) error
	ListCapabilityBindings(ctx context.Context, tenantID string) ([]capability.Binding, error)
	PutCapabilityScore(ctx context.Context, tenantID, capabilityID string, score int, evidence map[string]any) error

	PutDataContract(ctx context.Context, tenantID string, c data.Contract) (*data.Contract, error)
	ListDataContracts(ctx context.Context, tenantID string) ([]data.Contract, error)
	CreateDataConnector(ctx context.Context, tenantID string, c data.Connector, auth string) (*data.Connector, error)
	ListDataConnectors(ctx context.Context, tenantID string) ([]data.Connector, error)
	SyncDataConnector(ctx context.Context, tenantID, connectorID, contractID string) (*data.SyncResult, error)
	ListDataSyncRuns(ctx context.Context, tenantID string, limit int) ([]data.SyncResult, error)
	DataLineage(ctx context.Context, tenantID string) (*data.Lineage, error)
	DataAccess(ctx context.Context, tenantID, actorID string, roles []string, req data.AccessRequest) (*data.AccessDecision, error)
	AppendDataEvent(ctx context.Context, e data.ChangeEvent) (data.ChangeEvent, error)
	ListDataEvents(ctx context.Context, tenantID, contractID string, after int64) ([]data.ChangeEvent, error)
	PutRoleSchema(ctx context.Context, tenantID string, schema experience.RoleSchema) (*experience.RoleSchema, error)
	ListRoleSchemas(ctx context.Context, tenantID string) ([]experience.RoleSchema, error)
	RoleSchema(ctx context.Context, tenantID, entityType, role string) (*experience.RoleSchema, error)
	GenerateExperienceSchema(ctx context.Context, tenantID string, install bool) (*experience.ModelSchema, error)
	ConsolidateGroup(ctx context.Context, tenantID string, group organization.Group, transactions []organization.InternalTransaction) (*organization.ConsolidationReport, error)
	PutSCIMUser(ctx context.Context, tenantID string, u enterprise.SCIMUser) (*enterprise.SCIMUser, error)
	SCIMUser(ctx context.Context, tenantID, userID string) (*enterprise.SCIMUser, error)
	ListSCIMUsers(ctx context.Context, tenantID, filter string) ([]enterprise.SCIMUser, error)
	DeactivateSCIMUser(ctx context.Context, tenantID, userID string) (*enterprise.SCIMUser, error)
	PutSCIMGroup(ctx context.Context, tenantID string, g enterprise.SCIMGroup) (*enterprise.SCIMGroup, error)

	PutAgentProfile(ctx context.Context, tenantID string, p pg.AgentProfile) (*pg.AgentProfile, error)
	ListAgentProfiles(ctx context.Context, tenantID string) ([]pg.AgentProfile, error)
	StartAgentRun(ctx context.Context, tenantID, agentID, goal string) (*pg.AgentRun, error)
	RecordAgentStep(ctx context.Context, tenantID, runID string, step intelligence.ToolCall) (*pg.AgentRun, error)
	FinishAgentRun(ctx context.Context, tenantID, runID, status string) (*pg.AgentRun, error)
	ListAgentRuns(ctx context.Context, tenantID string, limit int) ([]pg.AgentRun, error)
	AuthorizeAgentStep(ctx context.Context, tenantID, runID, tool string, costCents int64) (*pg.AgentRun, *pg.AgentProfile, error)
	GetAgentRun(ctx context.Context, tenantID, runID string) (*pg.AgentRun, error)
	RunAgentLoop(ctx context.Context, tenantID, runID string, planner pg.AgentStepPlanner, tools pg.AgentToolExecutor, maxIterations int) (*pg.AgentRun, error)
	SaveAgentProposal(ctx context.Context, tenantID string, p intelligence.Proposal) (*intelligence.Proposal, error)
	ListAgentProposals(ctx context.Context, tenantID string, limit int) ([]intelligence.Proposal, error)
	ExecuteAgentProposal(ctx context.Context, tenantID, proposalID, grantID string) (*eep.Result, error)

	PutPolicyRule(ctx context.Context, tenantID string, p governance.PolicyRule) (*governance.PolicyRule, error)
	ListPolicyRules(ctx context.Context, tenantID string) ([]governance.PolicyRule, error)
	DecidePolicy(ctx context.Context, tenantID, actorID string, roles []string, permission, resource, risk string, dataClasses []string, environment string) (*governance.Decision, error)
	PolicyDecisions(ctx context.Context, tenantID string, limit int) ([]map[string]any, error)
	PutRisk(ctx context.Context, tenantID, riskID, title, category, level, owner, status, mitigation string) error
	ListRisks(ctx context.Context, tenantID string) ([]map[string]any, error)
	PutTrustScore(ctx context.Context, tenantID, actorID string, score int, evidence map[string]any) error
	TrustScore(ctx context.Context, tenantID, actorID string) (int, error)
	PutApproval(ctx context.Context, tenantID, approvalID, subject, permission, approverID string, approved bool) error
	DecideApproval(ctx context.Context, tenantID, approvalID, approverID string, approved bool) (map[string]any, error)
	ListApprovals(ctx context.Context, tenantID string) ([]map[string]any, error)
	PutDelegation(ctx context.Context, tenantID, delegationID, fromActor, toActor string, permissions []string, expiresAt *time.Time) error
	ListDelegations(ctx context.Context, tenantID string) ([]map[string]any, error)
}

func (s *Server) fullReady(w http.ResponseWriter) bool {
	if s.full == nil {
		writeError(w, http.StatusNotImplemented, "full EOI platform is not configured")
		return false
	}
	return true
}

func (s *Server) fullAuth(w http.ResponseWriter, r *http.Request, tenant string, permissions ...string) (*authnPrincipal, bool) {
	p, ok := s.authn(w, r, tenant, permissions...)
	if !ok {
		return nil, false
	}
	if !s.fullReady(w) {
		return nil, false
	}
	return &authnPrincipal{ID: p.ActorID, Roles: p.Roles}, true
}

// authnPrincipal is the small slice of the authenticated principal needed by
// Full EOI handlers. It avoids leaking authn types into the persistence layer.
type authnPrincipal struct {
	ID    string
	Roles []string
}

func (s *Server) modelReleases(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "model.read"); !ok {
		return
	}
	out, err := s.full.ModelReleases(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "releases": out})
}

func (s *Server) modelRelease(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "model.read"); !ok {
		return
	}
	out, err := s.full.ModelRelease(r.Context(), tenant, r.PathValue("version"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) createModelRelease(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	p, ok := s.fullAuth(w, r, tenant, "model.manage")
	if !ok {
		return
	}
	var body struct {
		Package kernel.Package `json:"package"`
		Notes   string         `json:"notes"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	// Compilation, signing and compatibility are one release decision. The
	// service compiles once with the configured signer; pre-compiling here
	// would create a second, possibly divergent view of the same package.
	if active, ok := s.backend.ActiveModel(tenant); ok && active.Package.Version != body.Package.Version {
		compat := model.CheckCompatibility(active.Package, body.Package)
		if !compat.Compatible {
			writeJSON(w, http.StatusConflict, map[string]any{
				"error": "model is incompatible with the active version", "compatibility": compat,
			})
			return
		}
	}
	out, err := s.full.CreateModelRelease(r.Context(), tenant, body.Package, body.Notes, p.ID)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) approveEOMElement(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	p, ok := s.fullAuth(w, r, tenant, "model.manage")
	if !ok {
		return
	}
	pkg, err := s.full.ApproveEOMElement(r.Context(), tenant, r.PathValue("version"), r.PathValue("element"), p.ID)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"package": pkg})
}

func (s *Server) publishModelRelease(w http.ResponseWriter, r *http.Request) {
	s.modelReleaseAction(w, r, "model.manage", func(tenant, version, actor string) (any, error) {
		return s.full.PublishModelRelease(r.Context(), tenant, version, actor)
	})
}

func (s *Server) activateModelRelease(w http.ResponseWriter, r *http.Request) {
	s.modelReleaseAction(w, r, "model.manage", func(tenant, version, actor string) (any, error) {
		return s.full.ActivateModelRelease(r.Context(), tenant, version, actor)
	})
}

func (s *Server) rollbackModelRelease(w http.ResponseWriter, r *http.Request) {
	s.modelReleaseAction(w, r, "model.manage", func(tenant, version, actor string) (any, error) {
		return s.full.RollbackModelRelease(r.Context(), tenant, version, actor)
	})
}

func (s *Server) modelReleaseAction(w http.ResponseWriter, r *http.Request, permission string, fn func(tenant, version, actor string) (any, error)) {
	tenant := r.PathValue("tenant")
	p, ok := s.fullAuth(w, r, tenant, permission)
	if !ok {
		return
	}
	out, err := fn(tenant, r.PathValue("version"), p.ID)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) grayModelRelease(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	p, ok := s.fullAuth(w, r, tenant, "model.manage")
	if !ok {
		return
	}
	var body struct {
		Percent int `json:"percent"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	out, err := s.full.GrayModelRelease(r.Context(), tenant, r.PathValue("version"), body.Percent, p.ID)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) modelDiff(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "model.read"); !ok {
		return
	}
	base := strings.TrimSpace(r.URL.Query().Get("base"))
	next := strings.TrimSpace(r.URL.Query().Get("next"))
	if base == "" || next == "" {
		writeError(w, http.StatusBadRequest, "base and next query parameters are required")
		return
	}
	diff, impact, err := s.full.ModelDiff(r.Context(), tenant, base, next)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"diff": diff, "impact": impact})
}

func (s *Server) compileModel(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "model.read"); !ok {
		return
	}
	var body struct {
		Package     kernel.Package `json:"package"`
		BaseVersion string         `json:"base_version"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	report, err := model.CompileDetailed(body.Package)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "compilation": report})
		return
	}
	resp := map[string]any{"compilation": report}
	baseVersion := strings.TrimSpace(body.BaseVersion)
	if baseVersion == "" {
		if active, ok := s.backend.ActiveModel(tenant); ok {
			baseVersion = active.Package.Version
		}
	}
	if baseVersion != "" {
		rel, err := s.full.ModelRelease(r.Context(), tenant, baseVersion)
		if err != nil {
			writeAppError(w, err)
			return
		}
		if rel.Package != nil {
			compat := model.CheckCompatibility(*rel.Package, body.Package)
			diff := model.DiffPackages(*rel.Package, body.Package)
			impact := model.ImpactOf(*rel.Package, body.Package, diff)
			resp["compatibility"] = compat
			resp["diff"] = diff
			resp["impact"] = impact
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) operatingSnapshot(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "operating.read"); !ok {
		return
	}
	out, err := s.full.OperatingSnapshot(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) operatingGoals(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "operating.read"); !ok {
		return
	}
	out, err := s.full.ListOperatingGoals(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"goals": out})
}

func (s *Server) createOperatingGoal(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "operating.manage"); !ok {
		return
	}
	var goal operating.Goal
	if !decodeJSON(w, r, &goal) {
		return
	}
	goal.TenantID = tenant
	out, err := s.full.CreateOperatingGoal(r.Context(), tenant, goal)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) createOperatingPlan(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "operating.manage"); !ok {
		return
	}
	var body struct {
		Goal  operating.Goal       `json:"goal"`
		Tasks []operating.TaskSpec `json:"tasks"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	body.Goal.TenantID = tenant
	out, err := s.full.CreateOperatingPlan(r.Context(), tenant, body.Goal, body.Tasks)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) createOperatingObjectivePlan(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "operating.manage"); !ok {
		return
	}
	var body operating.Objective
	if !decodeJSON(w, r, &body) {
		return
	}
	body.TenantID = tenant
	out, err := s.full.CreateOperatingPlanFromObjective(r.Context(), tenant, body)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) setOperatingActual(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "operating.manage"); !ok {
		return
	}
	var body struct {
		Actual float64 `json:"actual"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	out, err := s.full.SetOperatingActual(r.Context(), tenant, r.PathValue("activity"), body.Actual)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) operatingFacts(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "operating.read"); !ok {
		return
	}
	out, err := s.full.ListOperatingFacts(r.Context(), tenant, r.URL.Query().Get("metric"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "facts": out})
}

func (s *Server) putOperatingFact(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "operating.manage"); !ok {
		return
	}
	var body operating.Fact
	if !decodeJSON(w, r, &body) {
		return
	}
	out, err := s.full.PutOperatingFact(r.Context(), tenant, body)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) recomputeOperatingOutcome(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "operating.manage"); !ok {
		return
	}
	out, err := s.full.RecomputeOperatingOutcome(r.Context(), tenant, r.PathValue("activity"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) proposeModelChange(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "operating.manage"); !ok {
		return
	}
	out, err := s.full.ProposeModelChangeFromOutcome(r.Context(), tenant, r.PathValue("activity"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) modelChangeProposals(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "operating.read"); !ok {
		return
	}
	out, err := s.full.ListModelChangeProposals(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "proposals": out})
}

func (s *Server) operatingMetricBindings(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "operating.read"); !ok {
		return
	}
	out, err := s.full.ListOperatingMetricBindings(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "bindings": out})
}

func (s *Server) putOperatingMetricBinding(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "operating.manage"); !ok {
		return
	}
	var body operating.MetricBinding
	if !decodeJSON(w, r, &body) {
		return
	}
	out, err := s.full.PutOperatingMetricBinding(r.Context(), tenant, body)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) decideModelChangeProposal(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	p, ok := s.fullAuth(w, r, tenant, "operating.manage")
	if !ok {
		return
	}
	var body struct {
		Decision string         `json:"decision"`
		Details  map[string]any `json:"details"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	out, err := s.full.DecideModelChangeProposal(r.Context(), tenant, r.PathValue("proposal"), body.Decision, p.ID, body.Details)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) applyModelChangeProposal(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	p, ok := s.fullAuth(w, r, tenant, "operating.manage")
	if !ok {
		return
	}
	var body struct {
		Patch map[string]any `json:"patch"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	out, err := s.full.ApplyModelChangeProposal(r.Context(), tenant, r.PathValue("proposal"), p.ID, body.Patch)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) rollbackModelChangeProposal(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	p, ok := s.fullAuth(w, r, tenant, "operating.manage")
	if !ok {
		return
	}
	out, err := s.full.RollbackModelChangeProposal(r.Context(), tenant, r.PathValue("proposal"), p.ID)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) updateOperatingTask(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "operating.manage"); !ok {
		return
	}
	var body struct {
		Status string `json:"status"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	out, err := s.full.UpdateOperatingTask(r.Context(), tenant, r.PathValue("task"), body.Status)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) dispatchOperatingTask(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "operating.manage"); !ok {
		return
	}
	var body struct {
		RequestID string         `json:"request_id"`
		Input     map[string]any `json:"input"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	task, providers, err := s.full.DispatchOperatingTaskWithInput(r.Context(), tenant, r.PathValue("task"), body.RequestID, body.Input)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"task": task, "providers": providers})
}

func (s *Server) capabilityDefinitions(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "capability.read"); !ok {
		return
	}
	out, err := s.full.ListCapabilityDefinitions(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"definitions": out})
}

func (s *Server) putCapabilityDefinition(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "capability.manage"); !ok {
		return
	}
	var in capability.Definition
	if !decodeJSON(w, r, &in) {
		return
	}
	out, err := s.full.PutCapabilityDefinition(r.Context(), tenant, in)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) capabilityProviders(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "capability.read"); !ok {
		return
	}
	out, err := s.full.ListCapabilityProviders(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"providers": out})
}

func (s *Server) putCapabilityProvider(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "capability.manage"); !ok {
		return
	}
	var body struct {
		ID           string   `json:"id"`
		Kind         string   `json:"kind"`
		Capabilities []string `json:"capabilities"`
		Environments []string `json:"environments"`
		Permissions  []string `json:"permissions"`
		Risk         string   `json:"risk"`
		Quality      int      `json:"quality"`
		CostPerCall  int64    `json:"cost_per_call"`
		Utilization  int      `json:"utilization"`
		Enabled      *bool    `json:"enabled"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	enabled := true
	if body.Enabled != nil {
		enabled = *body.Enabled
	}
	in := capability.Manifest{
		ID: body.ID, TenantID: tenant, Kind: body.Kind, Capabilities: body.Capabilities,
		Environments: body.Environments, Risk: body.Risk, Quality: body.Quality,
		CostPerCall: body.CostPerCall, Utilization: body.Utilization, Enabled: enabled,
	}
	out, err := s.full.PutCapabilityProvider(r.Context(), tenant, in)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) capabilityMap(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "capability.read"); !ok {
		return
	}
	out, err := s.full.CapabilityMap(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) capabilityPortfolio(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "capability.read"); !ok {
		return
	}
	portfolio, err := s.full.CapabilityPortfolioAssessment(r.Context(), tenant, nil, nil)
	if err != nil {
		writeAppError(w, err)
		return
	}
	if err := s.full.SaveCapabilityBindings(r.Context(), tenant, portfolio.Bindings); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, portfolio)
}

func (s *Server) capabilityBindings(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "capability.read"); !ok {
		return
	}
	out, err := s.full.ListCapabilityBindings(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"bindings": out})
}

func (s *Server) putCapabilityScore(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "capability.manage"); !ok {
		return
	}
	var body struct {
		Capability string         `json:"capability"`
		Score      int            `json:"score"`
		Evidence   map[string]any `json:"evidence"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if err := s.full.PutCapabilityScore(r.Context(), tenant, body.Capability, body.Score, body.Evidence); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"capability": body.Capability, "score": body.Score})
}

func (s *Server) dataContracts(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "data.read"); !ok {
		return
	}
	out, err := s.full.ListDataContracts(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"contracts": out})
}

func (s *Server) putDataContract(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "data.manage"); !ok {
		return
	}
	var in data.Contract
	if !decodeJSON(w, r, &in) {
		return
	}
	out, err := s.full.PutDataContract(r.Context(), tenant, in)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) dataConnectors(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "data.read"); !ok {
		return
	}
	out, err := s.full.ListDataConnectors(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"connectors": out})
}

func (s *Server) createDataConnector(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "data.manage"); !ok {
		return
	}
	var body struct {
		data.Connector
		Auth string `json:"auth"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	body.Connector.TenantID = tenant
	out, err := s.full.CreateDataConnector(r.Context(), tenant, body.Connector, body.Auth)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) syncDataConnector(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "data.manage"); !ok {
		return
	}
	var body struct {
		ContractID string `json:"contract_id"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	out, err := s.full.SyncDataConnector(r.Context(), tenant, r.PathValue("connector"), body.ContractID)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) dataSyncRuns(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "data.read"); !ok {
		return
	}
	out, err := s.full.ListDataSyncRuns(r.Context(), tenant, queryLimit(r, 100, 500))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": out})
}

func (s *Server) dataLineage(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "data.read"); !ok {
		return
	}
	out, err := s.full.DataLineage(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) dataAccess(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	p, ok := s.fullAuth(w, r, tenant, "data.read")
	if !ok {
		return
	}
	var req data.AccessRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.ID == "" {
		req.ID = "access-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	out, err := s.full.DataAccess(r.Context(), tenant, p.ID, p.Roles, req)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) agentProfiles(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "agent.read"); !ok {
		return
	}
	out, err := s.full.ListAgentProfiles(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"agents": out})
}

func (s *Server) putAgentProfile(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "agent.manage"); !ok {
		return
	}
	var in pg.AgentProfile
	if !decodeJSON(w, r, &in) {
		return
	}
	in.TenantID = tenant
	out, err := s.full.PutAgentProfile(r.Context(), tenant, in)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) startAgentRun(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "agent.manage"); !ok {
		return
	}
	var body struct {
		Goal string `json:"goal"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	out, err := s.full.StartAgentRun(r.Context(), tenant, r.PathValue("agent"), body.Goal)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) agentRuns(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "agent.read"); !ok {
		return
	}
	out, err := s.full.ListAgentRuns(r.Context(), tenant, queryLimit(r, 100, 500))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": out})
}

func (s *Server) recordAgentStep(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "agent.manage"); !ok {
		return
	}
	var step intelligence.ToolCall
	if !decodeJSON(w, r, &step) {
		return
	}
	if step.At.IsZero() {
		step.At = time.Now().UTC()
	}
	out, err := s.full.RecordAgentStep(r.Context(), tenant, r.PathValue("run"), step)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) runAgentTool(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "agent.manage"); !ok {
		return
	}
	var body struct {
		Arguments map[string]any `json:"arguments"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.Arguments == nil {
		body.Arguments = map[string]any{}
	}
	runID := r.PathValue("run")
	runs, err := s.full.ListAgentRuns(r.Context(), tenant, 500)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var run *pg.AgentRun
	for i := range runs {
		if runs[i].RunID == runID {
			run = &runs[i]
			break
		}
	}
	if run == nil {
		writeError(w, http.StatusNotFound, "agent run not found")
		return
	}
	if run.Status != "running" {
		writeError(w, http.StatusConflict, "agent run is "+run.Status)
		return
	}
	profiles, err := s.full.ListAgentProfiles(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	var profile *pg.AgentProfile
	for i := range profiles {
		if profiles[i].AgentID == run.AgentID {
			profile = &profiles[i]
			break
		}
	}
	tool := r.PathValue("tool")
	if profile == nil || !profile.Enabled {
		writeError(w, http.StatusForbidden, "agent profile is unavailable")
		return
	}
	allowed := false
	for _, name := range profile.Tools {
		if name == tool {
			allowed = true
			break
		}
	}
	if !allowed {
		writeError(w, http.StatusForbidden, "tool "+tool+" is not allowed for this agent")
		return
	}
	// Pre-flight: a step or budget violation must stop the call before the tool
	// has any side effect. RecordAgentStep still re-checks inside the tx.
	if _, _, err := s.full.AuthorizeAgentStep(r.Context(), tenant, runID, tool, 0); err != nil {
		writeAppError(w, err)
		return
	}
	output, cost, toolErr := s.tools.Execute(r.Context(), toolgateway.Request{
		TenantID: tenant, AgentID: run.AgentID, Tool: tool, Args: body.Arguments,
	})
	step := intelligence.ToolCall{Tool: tool, Arguments: body.Arguments, CostCents: cost, At: time.Now().UTC()}
	if toolErr != nil {
		step.Status = "failed"
		step.Error = toolErr.Error()
	} else {
		step.Status = "completed"
		step.Output = output
	}
	updated, err := s.full.RecordAgentStep(r.Context(), tenant, runID, step)
	if err != nil {
		writeAppError(w, err)
		return
	}
	if toolErr != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": toolErr.Error(), "run": updated})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"run": updated, "output": output, "cost_cents": cost})
}

func (s *Server) finishAgentRun(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "agent.manage"); !ok {
		return
	}
	var body struct {
		Status string `json:"status"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	out, err := s.full.FinishAgentRun(r.Context(), tenant, r.PathValue("run"), body.Status)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) agentProposals(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "agent.read"); !ok {
		return
	}
	out, err := s.full.ListAgentProposals(r.Context(), tenant, queryLimit(r, 100, 500))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"proposals": out})
}

func (s *Server) saveAgentProposal(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	p, ok := s.fullAuth(w, r, tenant, "agent.manage")
	if !ok {
		return
	}
	var in intelligence.Proposal
	if !decodeJSON(w, r, &in) {
		return
	}
	in.TenantID = tenant
	in.Actor = governance.Identity{TenantID: tenant, ID: p.ID, Kind: "agent", Roles: p.Roles}
	out, err := s.full.SaveAgentProposal(r.Context(), tenant, in)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) executeAgentProposal(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "agent.manage"); !ok {
		return
	}
	var body struct {
		GrantID string `json:"grant_id"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	out, err := s.full.ExecuteAgentProposal(r.Context(), tenant, r.PathValue("proposal"), body.GrantID)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) policyRules(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "governance.read"); !ok {
		return
	}
	out, err := s.full.ListPolicyRules(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"policies": out})
}

func (s *Server) putPolicyRule(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "governance.manage"); !ok {
		return
	}
	var in governance.PolicyRule
	if !decodeJSON(w, r, &in) {
		return
	}
	out, err := s.full.PutPolicyRule(r.Context(), tenant, in)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) decidePolicy(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	p, ok := s.fullAuth(w, r, tenant, "governance.decide")
	if !ok {
		return
	}
	var body struct {
		Permission  string   `json:"permission"`
		Resource    string   `json:"resource"`
		Risk        string   `json:"risk"`
		DataClasses []string `json:"data_classes"`
		Environment string   `json:"environment"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	out, err := s.full.DecidePolicy(r.Context(), tenant, p.ID, p.Roles, body.Permission, body.Resource, body.Risk, body.DataClasses, body.Environment)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) simulatePolicy(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	p, ok := s.fullAuth(w, r, tenant, "governance.read")
	if !ok {
		return
	}
	var body struct {
		Permission  string   `json:"permission"`
		Resource    string   `json:"resource"`
		Risk        string   `json:"risk"`
		DataClasses []string `json:"data_classes"`
		Environment string   `json:"environment"`
		Trust       int      `json:"trust"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	rules, err := s.full.ListPolicyRules(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	if body.Trust == 0 {
		if score, err := s.full.TrustScore(r.Context(), tenant, p.ID); err == nil {
			body.Trust = score
		}
	}
	decision := governance.NewPolicyEngine(rules...).Decide(
		governance.Identity{TenantID: tenant, ID: p.ID, Roles: p.Roles},
		governance.PolicyInput{Permission: body.Permission, Resource: body.Resource, Risk: body.Risk,
			DataClasses: body.DataClasses, Environment: body.Environment, Trust: body.Trust},
	)
	writeJSON(w, http.StatusOK, map[string]any{"decision": decision, "persisted": false})
}

func (s *Server) policyDecisions(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "governance.read"); !ok {
		return
	}
	out, err := s.full.PolicyDecisions(r.Context(), tenant, queryLimit(r, 100, 500))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"decisions": out})
}

func (s *Server) risks(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "governance.read"); !ok {
		return
	}
	out, err := s.full.ListRisks(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"risks": out})
}

func (s *Server) putRisk(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "governance.manage"); !ok {
		return
	}
	var body struct {
		ID         string `json:"id"`
		Title      string `json:"title"`
		Category   string `json:"category"`
		Level      string `json:"level"`
		Owner      string `json:"owner"`
		Status     string `json:"status"`
		Mitigation string `json:"mitigation"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if err := s.full.PutRisk(r.Context(), tenant, body.ID, body.Title, body.Category, body.Level, body.Owner, body.Status, body.Mitigation); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": body.ID})
}

func (s *Server) trust(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "governance.read"); !ok {
		return
	}
	score, err := s.full.TrustScore(r.Context(), tenant, r.PathValue("actor"))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"actor_id": r.PathValue("actor"), "score": score})
}

func (s *Server) putTrust(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "governance.manage"); !ok {
		return
	}
	var body struct {
		Score    int            `json:"score"`
		Evidence map[string]any `json:"evidence"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.Score < 0 || body.Score > 100 {
		writeError(w, http.StatusBadRequest, "score must be 0..100")
		return
	}
	if err := s.full.PutTrustScore(r.Context(), tenant, r.PathValue("actor"), body.Score, body.Evidence); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"actor_id": r.PathValue("actor"), "score": body.Score})
}

func (s *Server) approvals(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "governance.read"); !ok {
		return
	}
	out, err := s.full.ListApprovals(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"approvals": out})
}

func (s *Server) putApproval(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	p, ok := s.fullAuth(w, r, tenant, "governance.manage")
	if !ok {
		return
	}
	var body struct {
		ID         string `json:"id"`
		Subject    string `json:"subject"`
		Permission string `json:"permission"`
		ApproverID string `json:"approver_id"`
		Approved   bool   `json:"approved"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if err := governance.CheckSeparation(p.ID, body.ApproverID); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.full.PutApproval(r.Context(), tenant, body.ID, body.Subject, body.Permission, body.ApproverID, body.Approved); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": body.ID, "approved": body.Approved})
}

func (s *Server) decideApproval(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	p, ok := s.fullAuth(w, r, tenant, "governance.manage")
	if !ok {
		return
	}
	var body struct {
		Approved   *bool  `json:"approved"`
		ApproverID string `json:"approver_id"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.Approved == nil {
		writeError(w, http.StatusBadRequest, "approved is required")
		return
	}
	approver := strings.TrimSpace(body.ApproverID)
	if approver == "" {
		approver = p.ID
	}
	out, err := s.full.DecideApproval(r.Context(), tenant, r.PathValue("approval"), approver, *body.Approved)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) delegations(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "governance.read"); !ok {
		return
	}
	out, err := s.full.ListDelegations(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"delegations": out})
}

func (s *Server) putDelegation(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.fullAuth(w, r, tenant, "governance.manage"); !ok {
		return
	}
	var body struct {
		ID          string   `json:"id"`
		FromActor   string   `json:"from_actor"`
		ToActor     string   `json:"to_actor"`
		Permissions []string `json:"permissions"`
		ExpiresAt   string   `json:"expires_at"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	var expires *time.Time
	if strings.TrimSpace(body.ExpiresAt) != "" {
		t, err := time.Parse(time.RFC3339, body.ExpiresAt)
		if err != nil {
			writeError(w, http.StatusBadRequest, "expires_at must be RFC3339")
			return
		}
		expires = &t
	}
	if err := s.full.PutDelegation(r.Context(), tenant, body.ID, body.FromActor, body.ToActor, body.Permissions, expires); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": body.ID})
}
