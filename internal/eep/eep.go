package eep

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"eoi/internal/governance"
	"eoi/internal/kernel"
	"eoi/internal/model"
	"eoi/internal/risk"
	"eoi/internal/runtime"
)

var (
	ErrNoGrant        = errors.New("no valid grant")
	ErrGrantScope     = errors.New("grant scope mismatch")
	ErrGrantExpired   = errors.New("grant expired")
	ErrGrantExhausted = errors.New("grant exhausted")
	ErrPolicy         = errors.New("policy denied")
	ErrApproval       = errors.New("approval required")
	ErrRisk           = errors.New("risk exceeds grant limit")
	ErrSignature      = errors.New("grant signature invalid")
	ErrSessionState   = errors.New("invalid session state transition")
	ErrSemantic       = errors.New("model semantic violation")
	ErrEventContract  = errors.New("event contract violation")
)

type GrantScope struct {
	LegalEntity string   `json:"legal_entity,omitempty"`
	OrgNodeID   string   `json:"org_node_id,omitempty"`
	Location    string   `json:"location,omitempty"`
	Resource    string   `json:"resource,omitempty"`
	Purpose     string   `json:"purpose,omitempty"`
	DataClasses []string `json:"data_classes,omitempty"`
	AmountCents int64    `json:"amount_cents,omitempty"`
	Currency    string   `json:"currency,omitempty"`
	Environment string   `json:"environment,omitempty"`
}

type GrantLimits struct {
	MaxCalls            int    `json:"max_calls"`
	MaxAmountCents      int64  `json:"max_amount_cents,omitempty"`
	MaxPerCallCents     int64  `json:"max_per_call_cents,omitempty"`
	MaxTotalAmountCents int64  `json:"max_total_amount_cents,omitempty"`
	MaxDurationSec      int    `json:"max_duration_sec,omitempty"`
	MaxRisk             string `json:"max_risk,omitempty"`
}

type Grant struct {
	ID                string       `json:"id"`
	TenantID          string       `json:"tenant_id"`
	OwnerID           string       `json:"owner_id"`
	OwnerKind         string       `json:"owner_kind"`
	ActorID           string       `json:"actor_id"`
	ActorKind         string       `json:"actor_kind,omitempty"`
	IssuerID          string       `json:"issuer_id"`
	AuthorizerID      string       `json:"authorizer_id,omitempty"`
	Capability        string       `json:"capability"`
	Command           string       `json:"command"`
	EntityType        string       `json:"entity_type"`
	EntityID          string       `json:"entity_id"`
	Permission        string       `json:"permission"`
	ModelVersion      string       `json:"model_version,omitempty"`
	Risk              string       `json:"risk"`
	RiskClass         string       `json:"risk_class,omitempty"`
	RiskReasons       []string     `json:"risk_reasons,omitempty"`
	Scope             *GrantScope  `json:"scope,omitempty"`
	Limits            *GrantLimits `json:"limits,omitempty"`
	MaxCalls          int          `json:"max_calls"`
	Used              int          `json:"used"`
	UsedAmountCents   int64        `json:"used_amount_cents,omitempty"`
	NotBefore         time.Time    `json:"not_before,omitempty"`
	ExpiresAt         time.Time    `json:"expires_at"`
	ApprovalID        string       `json:"approval_id,omitempty"`
	ApprovalIDs       []string     `json:"approval_ids,omitempty"`
	RequiredApprovals int          `json:"required_approvals,omitempty"`
	DecisionID        string       `json:"decision_id,omitempty"`
	PolicyVersion     string       `json:"policy_version,omitempty"`
	DelegatedFrom     string       `json:"delegated_from,omitempty"`
	DelegationDepth   int          `json:"delegation_depth,omitempty"`
	Signature         string       `json:"signature,omitempty"`
	SignatureKeyID    string       `json:"signature_key_id,omitempty"`
	RevokedAt         *time.Time   `json:"revoked_at,omitempty"`
}

type Request struct {
	ID           string
	TenantID     string
	Actor        governance.Identity
	RequesterID  string
	GrantID      string
	Capability   string
	EntityType   string
	EntityID     string
	Command      string
	ModelVersion string
	OrgNodeID    string
	Environment  string
	DataClasses  []string
	AmountCents  int64
	Attributes   map[string]any
}

type Accountability struct {
	RequesterID  string
	ActorID      string
	AuthorizerID string
	OwnerID      string
	GrantID      string
	Capability   string
	Command      string
	Permission   string
	ModelVersion string
}

type Result struct {
	SessionID      string
	RequestID      string
	TenantID       string
	EntityType     string
	EntityID       string
	State          string
	Event          runtime.Event
	Accountability Accountability
	ProviderJobs   []string
	At             time.Time
}

type Service struct {
	mu          sync.Mutex
	rt          *runtime.Engine
	policy      *governance.Engine
	audit       *governance.AuditLog
	grants      map[string]*Grant
	results     map[string]Result
	sessions    map[string]*Session
	adapters    *AdapterRegistry
	unknown     *UnknownQueue
	grantSecret []byte
	grantKeyID  string
}

func New(rt *runtime.Engine, policy *governance.Engine, audit *governance.AuditLog) *Service {
	return &Service{
		rt: rt, policy: policy, audit: audit,
		grants:   map[string]*Grant{},
		results:  map[string]Result{},
		sessions: map[string]*Session{},
		adapters: NewAdapterRegistry(),
		unknown:  NewUnknownQueue(),
	}
}

// SetGrantSigningKey enables HMAC signing of grants. Without a key the
// in-memory development runtime keeps legacy unsigned behavior; the PG runtime
// always sets a key.
func (s *Service) SetGrantSigningKey(keyID string, secret []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.grantKeyID = keyID
	s.grantSecret = append([]byte(nil), secret...)
}

func bindGrantCommand(c *model.Compiled, g *Grant) (kernel.Command, error) {
	if c == nil {
		return kernel.Command{}, fmt.Errorf("%w: active model is required", ErrPolicy)
	}
	matches := []kernel.Command{}
	for _, cmd := range c.Package.Commands {
		if cmd.Entity != g.EntityType || cmd.Capability != g.Capability || cmd.Permission != g.Permission {
			continue
		}
		if g.Command != "" && cmd.Name != g.Command {
			continue
		}
		matches = append(matches, cmd)
	}
	if g.Permission == "entity.write" && (g.Command == "UpdateAttributes" || (g.Command == "" && len(matches) == 0)) && (g.Capability == "" || g.Capability == "entity.update") {
		matches = append(matches, kernel.Command{Name: "UpdateAttributes", Entity: g.EntityType, Capability: "entity.update",
			Permission: "entity.write", Risk: "R2", From: []string{"*"}, To: "*"})
	}
	if len(matches) != 1 {
		return kernel.Command{}, fmt.Errorf("%w: grant must name exactly one command on %s", ErrPolicy, g.EntityType)
	}
	g.Command = matches[0].Name
	g.Capability = matches[0].Capability
	g.Permission = matches[0].Permission
	g.Risk = matches[0].Risk
	if g.ModelVersion == "" {
		g.ModelVersion = c.Package.Version
	}
	if g.ModelVersion != c.Package.Version {
		return kernel.Command{}, fmt.Errorf("%w: grant model version %s is not active %s", ErrGrantScope, g.ModelVersion, c.Package.Version)
	}
	return matches[0], nil
}

func (s *Service) IssueGrant(actor governance.Identity, g Grant) (*Grant, error) {
	if actor.ID == "" || actor.TenantID == "" || actor.Kind == "" {
		return nil, fmt.Errorf("%w: actor identity is required", ErrPolicy)
	}
	if g.ID == "" || g.TenantID == "" || g.OwnerID == "" || g.Capability == "" ||
		g.EntityType == "" || g.EntityID == "" || g.Permission == "" ||
		g.ExpiresAt.IsZero() {
		return nil, fmt.Errorf("%w: incomplete grant", ErrPolicy)
	}
	if g.TenantID != actor.TenantID {
		return nil, fmt.Errorf("%w: grant tenant differs from actor tenant", ErrGrantScope)
	}
	if g.IssuerID == "" {
		g.IssuerID = actor.ID
	}
	if g.IssuerID != actor.ID {
		return nil, fmt.Errorf("%w: only the issuer may sign a grant", ErrGrantScope)
	}
	if g.ActorID == "" {
		g.ActorID = actor.ID
	}
	if g.AuthorizerID == "" {
		g.AuthorizerID = actor.ID
	}
	if g.OwnerKind == "" {
		g.OwnerKind = "human"
	}
	if g.OwnerKind != "human" {
		return nil, fmt.Errorf("%w: accountability owner must be human", ErrPolicy)
	}
	if g.MaxCalls <= 0 {
		g.MaxCalls = 1
	}
	if g.Scope == nil {
		g.Scope = &GrantScope{}
	}
	if g.Limits == nil {
		g.Limits = &GrantLimits{MaxCalls: g.MaxCalls}
	}
	if g.Limits.MaxCalls <= 0 {
		g.Limits.MaxCalls = g.MaxCalls
	}
	compiled, err := s.rt.Compiled(g.TenantID)
	if err != nil {
		return nil, err
	}
	cmd, err := bindGrantCommand(compiled, &g)
	if err != nil {
		return nil, err
	}
	if g.Risk == "" {
		g.Risk = cmd.Risk
	}
	assessment := risk.Classify(cmd.Risk, g.Scope.AmountCents, g.ActorKind, g.Scope.DataClasses, cmd.RequiresApproval)
	if g.RiskClass == "" {
		g.RiskClass = assessment.Class
	}
	if risk.AtLeast(g.RiskClass, risk.R3) && g.ApprovalID == "" && len(g.ApprovalIDs) == 0 {
		return nil, fmt.Errorf("%w: %s grant requires an approved approval_id", ErrApproval, g.RiskClass)
	}
	if g.RequiredApprovals > 0 && g.RequiredApprovals > len(g.ApprovalIDs) && g.ApprovalID == "" {
		return nil, fmt.Errorf("%w: %d approvals required but only %d supplied", ErrApproval, g.RequiredApprovals, len(g.ApprovalIDs))
	}
	if g.Limits != nil && g.Limits.MaxTotalAmountCents > 0 && g.Scope.AmountCents > g.Limits.MaxTotalAmountCents {
		return nil, fmt.Errorf("%w: scope amount exceeds max_total_amount_cents", ErrRisk)
	}
	if g.PolicyVersion == "" {
		g.PolicyVersion = "local"
	}
	if d := s.policy.Decide(actor, g.Permission); !d.Allowed {
		s.audit.Append(governance.AuditEntry{TenantID: actor.TenantID, ActorID: actor.ID, Action: "grant", Subject: g.ID, Result: "denied:" + d.Reason})
		return nil, fmt.Errorf("%w: %s", ErrPolicy, d.Reason)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := grantKey(g.TenantID, g.ID)
	if _, exists := s.grants[key]; exists {
		return nil, fmt.Errorf("%w: duplicate grant %s", ErrPolicy, g.ID)
	}
	if err := s.signGrantLocked(&g); err != nil {
		return nil, err
	}
	stored := g
	s.grants[key] = &stored
	s.audit.Append(governance.AuditEntry{TenantID: g.TenantID, ActorID: actor.ID, Action: "grant", Subject: g.ID, Result: "issued"})
	return &stored, nil
}

func (s *Service) Execute(req Request) (res *Result, err error) {
	if req.TenantID == "" {
		req.TenantID = req.Actor.TenantID
	}
	if req.RequesterID == "" {
		req.RequesterID = req.Actor.ID
	}
	if req.ID == "" || req.TenantID == "" || req.Actor.TenantID != req.TenantID ||
		req.Capability == "" || req.EntityType == "" || req.EntityID == "" || req.Command == "" {
		return nil, fmt.Errorf("%w: incomplete request", ErrPolicy)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	knownGrantID, knownOwnerID, knownAuthorizerID := req.GrantID, "", ""
	defer func() {
		if err != nil {
			s.recordFailureSession(req, knownGrantID, knownOwnerID, knownAuthorizerID, err)
		}
	}()
	resultKey := resultKey(req.TenantID, req.ID)
	if result, ok := s.results[resultKey]; ok {
		copy := result
		return &copy, nil
	}
	g, ok := s.grants[grantKey(req.TenantID, req.GrantID)]
	if !ok {
		s.audit.Append(governance.AuditEntry{TenantID: req.TenantID, ActorID: req.Actor.ID, Action: "execute", Subject: req.ID, Result: "denied:no-grant"})
		return nil, fmt.Errorf("%w: %s", ErrNoGrant, req.GrantID)
	}
	knownOwnerID, knownAuthorizerID = g.OwnerID, g.AuthorizerID
	if err := s.verifyGrantLocked(*g); err != nil {
		s.audit.Append(governance.AuditEntry{TenantID: req.TenantID, ActorID: req.Actor.ID, Action: "execute", Subject: req.ID, Result: "denied:signature"})
		return nil, err
	}
	if g.TenantID != req.TenantID || g.ActorID != req.Actor.ID ||
		g.Capability != req.Capability || g.EntityType != req.EntityType || g.EntityID != req.EntityID {
		s.audit.Append(governance.AuditEntry{TenantID: req.TenantID, ActorID: req.Actor.ID, Action: "execute", Subject: req.ID, Result: "denied:scope"})
		return nil, fmt.Errorf("%w: grant %s", ErrGrantScope, g.ID)
	}
	compiled, err := s.rt.Compiled(req.TenantID)
	if err != nil {
		return nil, err
	}
	cmd, ok := compiled.Package.Command(req.EntityType, req.Command)
	if !ok {
		return nil, fmt.Errorf("%w: command %s on %s", runtime.ErrTransition, req.Command, req.EntityType)
	}
	if g.Command != req.Command || g.Capability != cmd.Capability || g.Permission != cmd.Permission {
		s.audit.Append(governance.AuditEntry{TenantID: req.TenantID, ActorID: req.Actor.ID, Action: "execute", Subject: req.ID, Result: "denied:command-binding"})
		return nil, fmt.Errorf("%w: grant %s is bound to %s", ErrGrantScope, g.ID, g.Command)
	}
	if g.ModelVersion != "" && g.ModelVersion != compiled.Package.Version {
		return nil, fmt.Errorf("%w: grant model %s is not active %s", ErrGrantScope, g.ModelVersion, compiled.Package.Version)
	}
	if g.Risk != "" && !risk.AtLeast(effectiveGrantRisk(*g), cmd.Risk) {
		return nil, fmt.Errorf("%w: execution command %s is %s but grant is %s", ErrRisk, cmd.Name, cmd.Risk, effectiveGrantRisk(*g))
	}
	now := time.Now().UTC()
	if g.RevokedAt != nil {
		return nil, fmt.Errorf("%w: grant %s was revoked at %s", ErrGrantExpired, g.ID, g.RevokedAt.Format(time.RFC3339))
	}
	if !g.NotBefore.IsZero() && now.Before(g.NotBefore) {
		return nil, fmt.Errorf("%w: grant %s is not valid yet", ErrGrantExpired, g.ID)
	}
	if now.After(g.ExpiresAt) {
		return nil, fmt.Errorf("%w: %s", ErrGrantExpired, g.ID)
	}
	if g.Used >= g.MaxCalls {
		return nil, fmt.Errorf("%w: %s", ErrGrantExhausted, g.ID)
	}
	if g.Scope != nil {
		if g.Scope.OrgNodeID != "" && g.Scope.OrgNodeID != req.OrgNodeID {
			return nil, fmt.Errorf("%w: org node %s not in grant scope", ErrGrantScope, req.OrgNodeID)
		}
		if g.Scope.Resource != "" && g.Scope.Resource != req.EntityType+"/"+req.EntityID {
			return nil, fmt.Errorf("%w: resource %s not in grant scope", ErrGrantScope, req.EntityType+"/"+req.EntityID)
		}
		for _, want := range req.DataClasses {
			if !scopeHasDataClass(g.Scope.DataClasses, want) {
				return nil, fmt.Errorf("%w: data class %s not in grant scope", ErrGrantScope, want)
			}
		}
	}
	if g.Limits != nil {
		if g.Limits.MaxAmountCents > 0 && req.AmountCents > g.Limits.MaxAmountCents {
			return nil, fmt.Errorf("%w: amount exceeds max_amount_cents", ErrRisk)
		}
		if g.Limits.MaxPerCallCents > 0 && req.AmountCents > g.Limits.MaxPerCallCents {
			return nil, fmt.Errorf("%w: amount exceeds max_per_call_cents", ErrRisk)
		}
		if g.Limits.MaxTotalAmountCents > 0 && g.UsedAmountCents+req.AmountCents > g.Limits.MaxTotalAmountCents {
			return nil, fmt.Errorf("%w: cumulative amount exceeds max_total_amount_cents", ErrRisk)
		}
		if g.Limits.MaxRisk != "" && !risk.AtLeast(g.Limits.MaxRisk, effectiveGrantRisk(*g)) {
			return nil, fmt.Errorf("%w: grant risk %s exceeds limit %s", ErrRisk, effectiveGrantRisk(*g), g.Limits.MaxRisk)
		}
	}
	if risk.AtLeast(effectiveGrantRisk(*g), risk.R3) && g.ApprovalID == "" {
		return nil, fmt.Errorf("%w: high-risk grant has no approval", ErrApproval)
	}
	if d := s.policy.Decide(req.Actor, g.Permission); !d.Allowed {
		s.audit.Append(governance.AuditEntry{TenantID: req.TenantID, ActorID: req.Actor.ID, Action: "execute", Subject: req.ID, Result: "denied:policy"})
		return nil, fmt.Errorf("%w: %s", ErrPolicy, d.Reason)
	}
	inst, ev, err := s.rt.Execute(req.TenantID, req.EntityType, req.EntityID, req.Command, runtime.Actor{ID: req.Actor.ID, Kind: req.Actor.Kind})
	if err != nil {
		s.audit.Append(governance.AuditEntry{TenantID: req.TenantID, ActorID: req.Actor.ID, Action: "execute", Subject: req.ID, Result: "failed"})
		return nil, err
	}
	g.Used++
	g.UsedAmountCents += req.AmountCents
	out := Result{
		RequestID: req.ID, TenantID: req.TenantID, EntityType: req.EntityType, EntityID: req.EntityID,
		State: inst.State, Event: ev,
		Accountability: Accountability{
			RequesterID: req.RequesterID, ActorID: req.Actor.ID, AuthorizerID: g.AuthorizerID, OwnerID: g.OwnerID,
			GrantID: g.ID, Capability: g.Capability, Command: cmd.Name, Permission: g.Permission, ModelVersion: g.ModelVersion,
		},
		At: time.Now().UTC(),
	}
	out.SessionID = s.recordSuccessSession(req, g, &out)
	s.results[resultKey] = out
	s.audit.Append(governance.AuditEntry{TenantID: req.TenantID, ActorID: req.Actor.ID, Action: "execute", Subject: req.ID, Result: "success"})
	return &out, nil
}

// recordSuccessSession materializes the execution envelope after a successful
// deterministic execution. The caller already holds s.mu.
func (s *Service) recordSuccessSession(req Request, g *Grant, res *Result) string {
	sessionID := "session:" + req.TenantID + ":" + req.ID
	now := time.Now().UTC()
	kind := req.Actor.Kind
	if kind == "" {
		kind = "software"
	}
	sess := &Session{
		ID: sessionID, TenantID: req.TenantID, RequestID: req.ID, GrantID: g.ID,
		RequesterID: req.RequesterID, ActorID: req.Actor.ID, AuthorizerID: g.AuthorizerID,
		OwnerID: g.OwnerID, AdapterKind: kind,
		Capability: req.Capability, EntityType: req.EntityType, EntityID: req.EntityID,
		Command: req.Command, ModelVersion: g.ModelVersion, Status: SessionRequested, State: res.State,
		CreatedAt: now, UpdatedAt: now,
	}
	sess.Events = []Event{{Seq: 1, Type: SessionRequested, Detail: req.ID, At: now}}
	_ = sess.Transition(SessionAuthorized, g.AuthorizerID, g.ID, now.Add(time.Millisecond))
	_ = sess.Transition(SessionRunning, req.Actor.ID, kind, now.Add(2*time.Millisecond))
	_ = sess.Transition(SessionSucceeded, req.Actor.ID, res.State, now)
	sess.BusinessResult = "unverified"
	sess.Confidence = 0
	sess.VerificationStatus = "unverified"
	eventJSON, _ := json.Marshal(res.Event)
	sum := sha256.Sum256(eventJSON)
	sess.Evidence = []Evidence{{
		ID: "evidence:" + sessionID + ":event", Kind: "runtime_event",
		SHA256: hex.EncodeToString(sum[:]), Detail: string(eventJSON), At: now,
	}}
	sess.Result = res
	res.SessionID = sessionID
	s.sessions[tenantKey(req.TenantID, sessionID)] = sess
	return sessionID
}

func (s *Service) recordFailureSession(req Request, grantID, ownerID, authorizerID string, cause error) {
	sessionID := "session:" + req.TenantID + ":" + req.ID
	if _, exists := s.sessions[tenantKey(req.TenantID, sessionID)]; exists {
		return
	}
	now := time.Now().UTC()
	kind := req.Actor.Kind
	if kind == "" {
		kind = "software"
	}
	status := SessionFailed
	code := "execution_failed"
	switch {
	case errors.Is(cause, ErrNoGrant), errors.Is(cause, ErrGrantScope), errors.Is(cause, ErrGrantExpired),
		errors.Is(cause, ErrGrantExhausted), errors.Is(cause, ErrPolicy), errors.Is(cause, ErrApproval),
		errors.Is(cause, ErrRisk), errors.Is(cause, ErrSignature):
		status = SessionRejected
		code = "authorization_denied"
	}
	sess := &Session{
		ID: sessionID, TenantID: req.TenantID, RequestID: req.ID, GrantID: grantID,
		RequesterID: req.RequesterID, ActorID: req.Actor.ID, AuthorizerID: authorizerID,
		OwnerID: ownerID, AdapterKind: kind,
		Capability: req.Capability, EntityType: req.EntityType, EntityID: req.EntityID,
		Command: req.Command, Status: SessionRequested,
		CreatedAt: now, UpdatedAt: now, ErrorCode: code,
	}
	sess.Events = []Event{{Seq: 1, Type: SessionRequested, Detail: req.ID, At: now}}
	sess.BusinessResult = "not_applicable"
	sess.VerificationStatus = "unverified"
	if err := sess.Transition(status, req.Actor.ID, cause.Error(), now); err != nil {
		sess.Status = status
	}
	s.sessions[tenantKey(req.TenantID, sessionID)] = sess
}

// TransitionSession applies a governance action to an existing session.
// Actions are intentionally verbs, not arbitrary target statuses, so callers
// cannot skip the state machine.
func (s *Service) TransitionSession(tenantID, id, action, actorID, reason string) (*Session, error) {
	target := map[string]string{
		"wait":     SessionWaiting,
		"suspend":  SessionSuspended,
		"resume":   SessionRunning,
		"cancel":   SessionCancelled,
		"fail":     SessionFailed,
		"complete": SessionSucceeded,
	}[action]
	if target == "" {
		return nil, fmt.Errorf("%w: unknown action %q", ErrSessionState, action)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[tenantKey(tenantID, id)]
	if !ok {
		return nil, fmt.Errorf("session %s not found", id)
	}
	if actorID != "" && actorID != sess.ActorID && actorID != sess.RequesterID && actorID != sess.OwnerID {
		return nil, fmt.Errorf("%w: actor is not accountable for session %s", ErrGrantScope, id)
	}
	if err := sess.Transition(target, actorID, reason, time.Now().UTC()); err != nil {
		return nil, err
	}
	copy := *sess
	copy.Events = append([]Event(nil), sess.Events...)
	return &copy, nil
}

func (s *Service) Session(tenantID, id string) (*Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[tenantKey(tenantID, id)]
	if !ok {
		return nil, fmt.Errorf("session %s not found", id)
	}
	copy := *sess
	copy.Events = append([]Event(nil), sess.Events...)
	copy.Evidence = append([]Evidence(nil), sess.Evidence...)
	return &copy, nil
}

func (s *Service) Sessions(tenantID string) []Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Session{}
	for _, sess := range s.sessions {
		if sess.TenantID == tenantID {
			out = append(out, *sess)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func (s *Service) Adapters() *AdapterRegistry    { return s.adapters }
func (s *Service) UnknownResults() *UnknownQueue { return s.unknown }

func tenantKey(tenantID, id string) string { return tenantID + "\x00" + id }

func (s *Service) Grant(tenantID, id string) (*Grant, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.grants[grantKey(tenantID, id)]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrNoGrant, id)
	}
	return g, nil
}

func (s *Service) ListGrants(ctx context.Context, tenantID, entityType, entityID string, limit int) ([]Grant, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Grant{}
	for _, g := range s.grants {
		if g.TenantID != tenantID {
			continue
		}
		if entityType != "" && g.EntityType != entityType {
			continue
		}
		if entityID != "" && g.EntityID != entityID {
			continue
		}
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ExpiresAt.After(out[j].ExpiresAt) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (s *Service) RevokeGrant(ctx context.Context, tenantID, grantID, actorID, reason string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.grants[grantKey(tenantID, grantID)]
	if !ok {
		return fmt.Errorf("%w: %s", ErrNoGrant, grantID)
	}
	if actorID != g.IssuerID && actorID != g.AuthorizerID && actorID != g.OwnerID {
		return fmt.Errorf("%w: only issuer, authorizer or owner can revoke", ErrGrantScope)
	}
	if g.RevokedAt != nil {
		return nil
	}
	now := time.Now().UTC()
	g.RevokedAt = &now
	if s.audit != nil {
		s.audit.Append(governance.AuditEntry{TenantID: tenantID, ActorID: actorID, Action: "grant.revoke", Subject: grantID, Result: reason})
	}
	return nil
}

func grantKey(tenantID, id string) string  { return tenantID + "\x00" + id }
func resultKey(tenantID, id string) string { return tenantID + "\x00" + id }
