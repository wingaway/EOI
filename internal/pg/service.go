package pg

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"eoi/internal/billing"
	"eoi/internal/eep"
	"eoi/internal/governance"
	"eoi/internal/kernel"
	"eoi/internal/kms"
	"eoi/internal/model"
	"eoi/internal/risk"
	"eoi/internal/runtime"
)

type Service struct {
	pool              *pgxpool.Pool
	kms               kms.Provider
	mu                sync.RWMutex
	models            map[string]map[string]*model.Compiled
	active            map[string]string
	claimCursor       atomic.Uint64
	adapters          map[string]ExecutionAdapter
	modelSigner       model.Signer
	modelVerifier     model.Verifier
	requireSigned     bool
	allowLegacyGrants bool
	grantKeyID        string
	grantSecret       []byte
	failureSpool      string
	spoolMu           sync.Mutex
}

func New(pool *pgxpool.Pool) *Service {
	s := &Service{
		pool:     pool,
		models:   map[string]map[string]*model.Compiled{},
		active:   map[string]string{},
		adapters: NewExecutionAdapters(),
	}
	s.grantKeyID = envOr("EOI_GRANT_KEY_ID", "local-grant-key-1")
	s.grantSecret = []byte(envOr("EOI_GRANT_SIGNING_KEY", "eoi-local-grant-signing-key-v1"))
	s.failureSpool = envOr("EOI_FAILURE_SPOOL", "artifacts/failure-spool.jsonl")
	if key := strings.TrimSpace(os.Getenv("EOI_MODEL_SIGNING_KEY")); key != "" {
		keyID := envOr("EOI_MODEL_KEY_ID", "local-model-key-1")
		hmac := model.HMACSigner{KeyID: keyID, Secret: []byte(key)}
		s.modelSigner = hmac
		s.modelVerifier = hmac
	}
	s.requireSigned = strings.TrimSpace(os.Getenv("EOI_REQUIRE_SIGNED_MODEL")) == "1"
	s.allowLegacyGrants = strings.TrimSpace(os.Getenv("EOI_ALLOW_LEGACY_GRANTS")) == "1"
	return s
}

func envOr(name, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		return v
	}
	return fallback
}

func (s *Service) Close() { s.pool.Close() }

func (s *Service) Ready(ctx context.Context) error { return s.pool.Ping(ctx) }

func (s *Service) Pool() *pgxpool.Pool { return s.pool }

func (s *Service) EnsureTenant(ctx context.Context, tenantID, name string) error {
	if strings.TrimSpace(tenantID) == "" {
		return fmt.Errorf("tenant id is required")
	}
	displayName := strings.TrimSpace(name)
	return TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.tenant (tenant_id, name) VALUES ($1, COALESCE(NULLIF($2,''), $1)) ON CONFLICT (tenant_id) DO NOTHING`, tenantID, displayName); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.audit_chain (tenant_id) VALUES ($1) ON CONFLICT (tenant_id) DO NOTHING`, tenantID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.event_chain (tenant_id) VALUES ($1) ON CONFLICT (tenant_id) DO NOTHING`, tenantID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.tenant_plan
			(tenant_id, plan_code, execution_quota, seat_quota, rate_limit, rate_burst)
			SELECT $1, plan_code, execution_quota, seat_quota, rate_limit, rate_burst
			FROM eoi_core.plan_catalog WHERE plan_code='free'
			ON CONFLICT (tenant_id) DO NOTHING`, tenantID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.tenant_usage (tenant_id, period_start) VALUES ($1, date_trunc('month', now())::date) ON CONFLICT DO NOTHING`, tenantID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.platform_directory (tenant_id, name, plan_code) VALUES ($1, COALESCE(NULLIF($2,''), $1), 'free')
			ON CONFLICT (tenant_id) DO UPDATE SET name=COALESCE(NULLIF($2,''), eoi_core.platform_directory.name), updated_at=now()`, tenantID, displayName); err != nil {
			return err
		}
		return nil
	})
}

func (s *Service) SetRolePermission(ctx context.Context, tenantID, role, permission string) error {
	if role == "" || permission == "" {
		return fmt.Errorf("role and permission are required")
	}
	if err := s.EnsureTenant(ctx, tenantID, ""); err != nil {
		return err
	}
	return TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.role_permission (tenant_id, role, permission) VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`, tenantID, role, permission)
		return err
	})
}

func (s *Service) Load(ctx context.Context, tenantID string, c *model.Compiled) error {
	if c == nil {
		return fmt.Errorf("model is required")
	}
	if s.requireSigned && s.modelSigner == nil {
		return fmt.Errorf("signed model required but EOI_MODEL_SIGNING_KEY is not configured")
	}
	artifact := model.Artifact{MediaType: "application/vnd.eoi.model+json", SHA256: c.Digest, Immutable: true}
	if s.modelSigner != nil {
		signed, err := model.SignArtifact(c.Package, s.modelSigner)
		if err != nil {
			return err
		}
		artifact = *signed
	}
	if err := s.EnsureTenant(ctx, tenantID, ""); err != nil {
		return err
	}
	raw, err := json.Marshal(c.Package)
	if err != nil {
		return err
	}
	sigRaw, err := json.Marshal(artifact.Signature)
	if err != nil {
		return err
	}
	err = TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var existing string
		err := tx.QueryRow(ctx, `SELECT digest FROM eoi_core.model_package WHERE tenant_id=$1 AND version=$2`, tenantID, c.Package.Version).Scan(&existing)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.model_package (tenant_id, version, digest, package_json, signature) VALUES ($1,$2,$3,$4::jsonb,$5::jsonb)`, tenantID, c.Package.Version, c.Digest, raw, sigRaw); err != nil {
				return err
			}
		case err != nil:
			return err
		case existing != c.Digest:
			return fmt.Errorf("model %s version %s already pinned with a different digest", tenantID, c.Package.Version)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.active_model (tenant_id, version, digest) VALUES ($1,$2,$3) ON CONFLICT (tenant_id) DO UPDATE SET version=EXCLUDED.version, digest=EXCLUDED.digest, updated_at=now()`, tenantID, c.Package.Version, c.Digest); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.cacheModel(tenantID, c)
	s.setActive(tenantID, c.Package.Version)
	return nil
}

func (s *Service) LoadActive(ctx context.Context, tenantID string) error {
	var version string
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT version FROM eoi_core.active_model WHERE tenant_id=$1`, tenantID).Scan(&version)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: tenant %s has no active model", runtime.ErrNotFound, tenantID)
		}
		if err != nil {
			return err
		}
		_, err = s.loadModelTx(ctx, tx, tenantID, version)
		return err
	})
	if err != nil {
		return err
	}
	s.setActive(tenantID, version)
	return nil
}

func (s *Service) Create(ctx context.Context, tenantID, typeName, id string, attrs map[string]any) (*runtime.Instance, error) {
	if err := s.EnsureTenant(ctx, tenantID, ""); err != nil {
		return nil, err
	}
	var inst *runtime.Instance
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var version string
		version, err := s.selectModelVersionTx(ctx, tx, tenantID, id)
		if err != nil {
			return err
		}
		c, err := s.loadModelTx(ctx, tx, tenantID, version)
		if err != nil {
			return err
		}
		entity, ok := c.Package.Entity(typeName)
		if !ok {
			return fmt.Errorf("%w: entity %s", runtime.ErrNotFound, typeName)
		}
		if id == "" {
			return fmt.Errorf("%w: instance id is required", runtime.ErrValidation)
		}
		if err := runtime.ValidateAttributes(entity, attrs); err != nil {
			return err
		}
		raw, err := json.Marshal(attrs)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.entity_instance (tenant_id, type_name, instance_id, model_version, state, attributes) VALUES ($1,$2,$3,$4,$5,$6::jsonb)`, tenantID, typeName, id, version, entity.Initial, raw); err != nil {
			if uniqueViolation(err) {
				return fmt.Errorf("%w: instance %s/%s already exists", runtime.ErrValidation, typeName, id)
			}
			return err
		}
		inst = &runtime.Instance{TenantID: tenantID, TypeName: typeName, ID: id, ModelVersion: version, State: entity.Initial, Attributes: cloneMap(attrs)}
		return nil
	})
	return inst, err
}

func (s *Service) Get(ctx context.Context, tenantID, typeName, id string) (*runtime.Instance, error) {
	var inst *runtime.Instance
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var attrs []byte
		inst = &runtime.Instance{TenantID: tenantID, TypeName: typeName, ID: id}
		err := tx.QueryRow(ctx, `SELECT model_version, state, attributes FROM eoi_core.entity_instance WHERE tenant_id=$1 AND type_name=$2 AND instance_id=$3`, tenantID, typeName, id).
			Scan(&inst.ModelVersion, &inst.State, &attrs)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: instance %s/%s", runtime.ErrNotFound, typeName, id)
		}
		if err != nil {
			return err
		}
		return json.Unmarshal(attrs, &inst.Attributes)
	})
	return inst, err
}

// ListEntities is the query surface for experience schema v2 list sections.
// It returns tenant-scoped instances ordered by most recent update.
func (s *Service) ListEntities(ctx context.Context, tenantID, typeName string, limit int) ([]*runtime.Instance, error) {
	if strings.TrimSpace(typeName) == "" {
		return nil, fmt.Errorf("entity type is required")
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	out := []*runtime.Instance{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT instance_id, model_version, state, attributes
			FROM eoi_core.entity_instance WHERE tenant_id=$1 AND type_name=$2
			ORDER BY updated_at DESC, instance_id LIMIT $3`, tenantID, typeName, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			inst := &runtime.Instance{TenantID: tenantID, TypeName: typeName}
			var attrs []byte
			if err := rows.Scan(&inst.ID, &inst.ModelVersion, &inst.State, &attrs); err != nil {
				return err
			}
			_ = json.Unmarshal(attrs, &inst.Attributes)
			out = append(out, inst)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) ListEntitiesPage(ctx context.Context, tenantID, typeName string, limit int, cursor string) ([]*runtime.Instance, string, error) {
	if strings.TrimSpace(typeName) == "" {
		return nil, "", fmt.Errorf("entity type is required")
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	out := []*runtime.Instance{}
	next := ""
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		query := `SELECT instance_id, model_version, state, attributes
			FROM eoi_core.entity_instance WHERE tenant_id=$1 AND type_name=$2`
		args := []any{tenantID, typeName}
		if cursor != "" {
			query += ` AND instance_id > $3`
			args = append(args, cursor)
		}
		query += fmt.Sprintf(` ORDER BY instance_id LIMIT $%d`, len(args)+1)
		args = append(args, limit+1)
		rows, err := tx.Query(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			inst := &runtime.Instance{TenantID: tenantID, TypeName: typeName}
			var attrs []byte
			if err := rows.Scan(&inst.ID, &inst.ModelVersion, &inst.State, &attrs); err != nil {
				return err
			}
			_ = json.Unmarshal(attrs, &inst.Attributes)
			out = append(out, inst)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if len(out) > limit {
			next = out[limit-1].ID
			out = out[:limit]
		}
		return nil
	})
	return out, next, err
}

func (s *Service) IssueGrant(ctx context.Context, actor governance.Identity, g eep.Grant) (*eep.Grant, error) {
	if g.IssuerID == "" {
		g.IssuerID = actor.ID
	}
	if g.ActorID == "" {
		g.ActorID = actor.ID
	}
	if g.OwnerKind == "" {
		g.OwnerKind = "human"
	}
	if g.MaxCalls <= 0 {
		g.MaxCalls = 1
	}
	if g.Scope == nil {
		g.Scope = &eep.GrantScope{}
	}
	if g.Scope.Environment == "" {
		g.Scope.Environment = "business"
	}
	if g.Limits == nil {
		g.Limits = &eep.GrantLimits{MaxCalls: g.MaxCalls}
	}
	if g.Limits.MaxCalls <= 0 {
		g.Limits.MaxCalls = g.MaxCalls
	}
	if len(g.ApprovalIDs) == 0 && strings.TrimSpace(g.ApprovalID) != "" {
		g.ApprovalIDs = []string{strings.TrimSpace(g.ApprovalID)}
	}
	if g.RequiredApprovals <= 0 && len(g.ApprovalIDs) > 0 {
		g.RequiredApprovals = len(g.ApprovalIDs)
	}
	if g.RequiredApprovals > 0 && len(g.ApprovalIDs) < g.RequiredApprovals {
		return nil, fmt.Errorf("%w: %d approvals required but only %d supplied", eep.ErrApproval, g.RequiredApprovals, len(g.ApprovalIDs))
	}
	if err := validateGrant(actor, g); err != nil {
		return nil, err
	}
	if err := s.EnsureTenant(ctx, g.TenantID, ""); err != nil {
		return nil, err
	}
	var stored *eep.Grant
	err := TenantTx(ctx, s.pool, g.TenantID, func(tx pgx.Tx) error {
		allowed, err := hasPermissionTx(ctx, tx, g.TenantID, actor.Roles, g.Permission)
		if err != nil {
			return err
		}
		if !allowed {
			return fmt.Errorf("%w: role cannot grant %s", eep.ErrPolicy, g.Permission)
		}
		version, err := s.selectModelVersionTx(ctx, tx, g.TenantID, g.EntityID)
		if err != nil {
			return err
		}
		compiled, err := s.loadModelTx(ctx, tx, g.TenantID, version)
		if err != nil {
			return err
		}
		cmd, found := commandForGrant(compiled.Package, g.EntityType, g.Permission, g.Capability, g.Command)
		if !found {
			return fmt.Errorf("%w: grant must name exactly one command mapping permission %s on %s", eep.ErrPolicy, g.Permission, g.EntityType)
		}
		g.Command = cmd.Name
		if g.ModelVersion == "" {
			g.ModelVersion = version
		}
		if g.ModelVersion != version {
			return fmt.Errorf("%w: grant model version %s is not active %s", eep.ErrGrantScope, g.ModelVersion, version)
		}
		assessment := risk.Classify(cmd.Risk, g.Scope.AmountCents, g.ActorKind, g.Scope.DataClasses, cmd.RequiresApproval)
		if risk.AtLeast(assessment.Class, risk.R3) || cmd.RequiresApproval {
			approver, err := requireApprovalsTx(ctx, tx, g)
			if err != nil {
				return err
			}
			g.AuthorizerID = approver
			if g.RequiredApprovals <= 0 {
				g.RequiredApprovals = 1
			}
		}
		if g.DelegatedFrom != "" {
			depth, err := validateDelegationTx(ctx, tx, g)
			if err != nil {
				return err
			}
			g.DelegationDepth = depth
		}
		g.RiskClass = assessment.Class
		g.RiskReasons = assessment.Reasons
		g.Risk = cmd.Risk
		if g.Risk == "" || !risk.AtLeast(g.Risk, assessment.Class) {
			g.Risk = assessment.Class
		}
		g.PolicyVersion = "v1"
		d, err := s.decidePolicyTx(ctx, tx, g.TenantID, actor, g.Permission, "grant:"+g.ID, g.Risk, g.Scope.DataClasses, g.Scope.Environment)
		if err != nil {
			return err
		}
		if !d.Allowed {
			return fmt.Errorf("%w: %s", eep.ErrPolicy, d.Reason)
		}
		g.DecisionID = "policy:" + d.Policy + ":" + g.ID
		if g.AuthorizerID == "" {
			g.AuthorizerID = actor.ID
		}
		signed, err := eep.SignGrant(g, s.grantKeyID, s.grantSecret)
		if err != nil {
			return err
		}
		g = signed
		scopeRaw, _ := json.Marshal(g.Scope)
		limitsRaw, _ := json.Marshal(g.Limits)
		reasonsRaw, _ := json.Marshal(g.RiskReasons)
		approvalsRaw, _ := json.Marshal(g.ApprovalIDs)
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.grant_record
			(tenant_id, grant_id, owner_id, owner_kind, actor_id, actor_kind, issuer_id, authorizer_id,
			 capability, command, model_version, entity_type, entity_id, permission, risk, risk_class, risk_reasons, scope, limits,
			 max_calls, expires_at, not_before, approval_id, approval_ids, required_approvals, decision_id, policy_version,
			 delegated_from, delegation_depth, signature, signature_key_id, used_amount_cents)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17::jsonb,$18::jsonb,$19::jsonb,$20,$21,
			        NULLIF($22,'0001-01-01 00:00:00+00'::timestamptz),$23,$24::jsonb,$25,$26,$27,$28,$29,$30,$31,$32)`,
			g.TenantID, g.ID, g.OwnerID, g.OwnerKind, g.ActorID, g.ActorKind, g.IssuerID, g.AuthorizerID,
			g.Capability, g.Command, g.ModelVersion, g.EntityType, g.EntityID, g.Permission, g.Risk, g.RiskClass,
			reasonsRaw, scopeRaw, limitsRaw, g.MaxCalls, g.ExpiresAt, g.NotBefore, g.ApprovalID, approvalsRaw,
			g.RequiredApprovals, g.DecisionID, g.PolicyVersion, g.DelegatedFrom, g.DelegationDepth,
			g.Signature, g.SignatureKeyID, g.UsedAmountCents); err != nil {
			if uniqueViolation(err) {
				return fmt.Errorf("%w: duplicate grant %s", eep.ErrPolicy, g.ID)
			}
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.tenant_usage SET grants=grants+1, updated_at=now()
			WHERE tenant_id=$1 AND period_start=date_trunc('month', now())::date`, g.TenantID); err != nil {
			return err
		}
		if err := appendAuditTx(ctx, tx, governance.AuditEntry{TenantID: g.TenantID, ActorID: actor.ID, Action: "grant", Subject: g.ID, Result: "issued"}); err != nil {
			return err
		}
		stored = &g
		return nil
	})
	if err != nil {
		return nil, err
	}
	return stored, nil
}

func commandForGrant(pkg kernel.Package, entity, permission, capability, command string) (kernel.Command, bool) {
	matches := commandsForGrant(pkg, entity, permission, capability, command)
	if len(matches) != 1 {
		return kernel.Command{}, false
	}
	return matches[0], true
}

func commandsForGrant(pkg kernel.Package, entity, permission, capability, command string) []kernel.Command {
	out := []kernel.Command{}
	for _, cmd := range pkg.Commands {
		if cmd.Entity != entity || cmd.Permission != permission {
			continue
		}
		if capability != "" && cmd.Capability != capability {
			continue
		}
		if command != "" && cmd.Name != command {
			continue
		}
		out = append(out, cmd)
	}
	if permission == "entity.write" && (command == "UpdateAttributes" || (command == "" && len(out) == 0)) && (capability == "" || capability == "entity.update") {
		out = append(out, kernel.Command{Name: "UpdateAttributes", Entity: entity, Capability: "entity.update",
			Permission: "entity.write", Risk: "R2", From: []string{"*"}, To: "*"})
	}
	return out
}

func requireApprovalTx(ctx context.Context, tx pgx.Tx, g eep.Grant) (string, error) {
	return requireApprovalsTx(ctx, tx, g)
}

// requireApprovalsTx verifies every approval in the grant's approval set,
// enforces distinct approvers, and applies the requested approval count. A
// single approval_id remains supported for callers created before P9.
func requireApprovalsTx(ctx context.Context, tx pgx.Tx, g eep.Grant) (string, error) {
	ids := append([]string(nil), g.ApprovalIDs...)
	if len(ids) == 0 && strings.TrimSpace(g.ApprovalID) != "" {
		ids = []string{strings.TrimSpace(g.ApprovalID)}
	}
	required := g.RequiredApprovals
	if required <= 0 {
		required = 1
	}
	if len(ids) == 0 {
		return "", fmt.Errorf("%w: approval_id or approval_ids is required for %s", eep.ErrApproval, g.RiskClass)
	}
	if len(ids) < required {
		return "", fmt.Errorf("%w: %d approvals required but only %d supplied", eep.ErrApproval, required, len(ids))
	}
	seenIDs := map[string]bool{}
	seenApprovers := map[string]bool{}
	approverOrder := []string{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seenIDs[id] {
			return "", fmt.Errorf("%w: duplicate or empty approval %q", eep.ErrApproval, id)
		}
		seenIDs[id] = true
		var approver string
		var approved bool
		var subject, permission string
		err := tx.QueryRow(ctx, `SELECT approver_id, approved, subject, permission
			FROM eoi_core.approval_record WHERE tenant_id=$1 AND approval_id=$2`, g.TenantID, id).
			Scan(&approver, &approved, &subject, &permission)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", fmt.Errorf("%w: approval %s not found", eep.ErrApproval, id)
		}
		if err != nil {
			return "", err
		}
		if !approved {
			return "", fmt.Errorf("%w: approval %s is not approved", eep.ErrApproval, id)
		}
		if subject != g.EntityType+"/"+g.EntityID && subject != g.EntityType+"/"+g.EntityID+":"+g.Permission {
			return "", fmt.Errorf("%w: approval %s is for subject %s", eep.ErrApproval, id, subject)
		}
		if permission != g.Permission {
			return "", fmt.Errorf("%w: approval %s is for permission %s", eep.ErrApproval, id, permission)
		}
		if approver == g.ActorID || approver == g.IssuerID || approver == g.OwnerID {
			return "", fmt.Errorf("%w: approver must differ from requester, actor and owner", eep.ErrApproval)
		}
		if seenApprovers[approver] {
			return "", fmt.Errorf("%w: approver %s appears more than once", eep.ErrApproval, approver)
		}
		seenApprovers[approver] = true
		approverOrder = append(approverOrder, approver)
	}
	if len(approverOrder) < required {
		return "", fmt.Errorf("%w: %d distinct approvals required, got %d", eep.ErrApproval, required, len(approverOrder))
	}
	if g.AuthorizerID != "" && !seenApprovers[g.AuthorizerID] {
		return "", fmt.Errorf("%w: authorizer %s is not in the approval set", eep.ErrApproval, g.AuthorizerID)
	}
	if g.AuthorizerID != "" {
		return g.AuthorizerID, nil
	}
	return approverOrder[0], nil
}

// validateDelegationTx verifies a child grant is a strict subset of its parent
// grant. The returned depth is persisted so recursive delegation has a hard
// limit. Parent usage is checked at execution time; this function prevents
// scope, expiry and amount escalation at issuance.
func validateDelegationTx(ctx context.Context, tx pgx.Tx, child eep.Grant) (int, error) {
	parentID := child.DelegatedFrom
	next := child
	depth := 0
	seen := map[string]bool{}
	for parentID != "" {
		if depth >= 8 {
			return 0, fmt.Errorf("%w: delegation chain exceeds 8 hops", eep.ErrGrantScope)
		}
		if seen[parentID] {
			return 0, fmt.Errorf("%w: delegation cycle at %s", eep.ErrGrantScope, parentID)
		}
		seen[parentID] = true
		parent, err := selectGrantTx(ctx, tx, child.TenantID, parentID)
		if err != nil {
			return 0, fmt.Errorf("%w: delegated parent %s: %v", eep.ErrGrantScope, parentID, err)
		}
		if parent.RevokedAt != nil || time.Now().UTC().After(parent.ExpiresAt) {
			return 0, fmt.Errorf("%w: delegated parent %s is not active", eep.ErrGrantScope, parentID)
		}
		if parent.ActorID != next.IssuerID {
			return 0, fmt.Errorf("%w: issuer %s is not the parent actor", eep.ErrGrantScope, next.IssuerID)
		}
		if parent.Capability != next.Capability || parent.Permission != next.Permission ||
			parent.EntityType != next.EntityType || parent.EntityID != next.EntityID {
			return 0, fmt.Errorf("%w: delegation changes capability, permission or entity", eep.ErrGrantScope)
		}
		if next.ExpiresAt.After(parent.ExpiresAt) {
			return 0, fmt.Errorf("%w: delegated grant expires after parent", eep.ErrGrantScope)
		}
		if next.Limits != nil && next.Limits.MaxRisk != "" && !risk.AtLeast(next.Limits.MaxRisk, parent.RiskClass) {
			return 0, fmt.Errorf("%w: delegated risk exceeds parent", eep.ErrGrantScope)
		}
		if next.Limits != nil && next.Limits.MaxTotalAmountCents > 0 && parent.Limits != nil &&
			parent.Limits.MaxTotalAmountCents > 0 {
			parentRemaining := parent.Limits.MaxTotalAmountCents - parent.UsedAmountCents
			if next.Limits.MaxTotalAmountCents > parentRemaining {
				return 0, fmt.Errorf("%w: delegated amount exceeds parent remaining %d", eep.ErrGrantScope, parentRemaining)
			}
		}
		next = *parent
		parentID = parent.DelegatedFrom
		depth++
	}
	return depth, nil
}

func delegationParentsTx(ctx context.Context, tx pgx.Tx, child eep.Grant, amountCents int64) ([]*eep.Grant, error) {
	parentID := child.DelegatedFrom
	next := child
	out := []*eep.Grant{}
	seen := map[string]bool{}
	for parentID != "" {
		if len(out) >= 8 || seen[parentID] {
			return nil, fmt.Errorf("%w: invalid delegation chain", eep.ErrGrantScope)
		}
		seen[parentID] = true
		parent, err := selectGrantTx(ctx, tx, child.TenantID, parentID)
		if err != nil {
			return nil, err
		}
		if parent.RevokedAt != nil || time.Now().UTC().After(parent.ExpiresAt) {
			return nil, fmt.Errorf("%w: delegated parent %s is not active", eep.ErrGrantScope, parentID)
		}
		if parent.ActorID != next.IssuerID {
			return nil, fmt.Errorf("%w: issuer %s is not the parent actor", eep.ErrGrantScope, next.IssuerID)
		}
		if parent.Capability != next.Capability || parent.Permission != next.Permission ||
			parent.EntityType != next.EntityType || parent.EntityID != next.EntityID {
			return nil, fmt.Errorf("%w: delegation changes capability, permission or entity", eep.ErrGrantScope)
		}
		if parent.Used >= parent.MaxCalls {
			return nil, fmt.Errorf("%w: delegated parent %s exhausted", eep.ErrGrantExhausted, parentID)
		}
		if parent.Limits != nil && parent.Limits.MaxTotalAmountCents > 0 &&
			parent.UsedAmountCents+amountCents > parent.Limits.MaxTotalAmountCents {
			return nil, fmt.Errorf("%w: delegated parent %s cumulative amount exceeded", eep.ErrRisk, parentID)
		}
		out = append(out, parent)
		next = *parent
		parentID = parent.DelegatedFrom
	}
	return out, nil
}

func (s *Service) Execute(ctx context.Context, req eep.Request) (*eep.Result, error) {
	if req.TenantID == "" {
		req.TenantID = req.Actor.TenantID
	}
	if req.ID == "" || req.TenantID == "" || req.Actor.TenantID != req.TenantID ||
		req.Capability == "" || req.EntityType == "" || req.EntityID == "" || req.Command == "" {
		return nil, fmt.Errorf("%w: incomplete request", eep.ErrPolicy)
	}
	if err := s.EnsureTenant(ctx, req.TenantID, ""); err != nil {
		return nil, err
	}
	var result *eep.Result
	err := TenantTx(ctx, s.pool, req.TenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, req.TenantID+"|"+req.ID); err != nil {
			return err
		}
		var raw []byte
		err := tx.QueryRow(ctx, `SELECT result_json FROM eoi_core.request_result WHERE tenant_id=$1 AND request_id=$2`, req.TenantID, req.ID).Scan(&raw)
		if err == nil {
			var previous eep.Result
			if err := json.Unmarshal(raw, &previous); err != nil {
				return err
			}
			if previous.Accountability.ActorID != req.Actor.ID {
				return fmt.Errorf("%w: request id belongs to another actor", eep.ErrGrantScope)
			}
			result = &previous
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err := reserveExecutionTx(ctx, tx, req.TenantID); err != nil {
			return err
		}

		var version, state string
		var attrs []byte
		err = tx.QueryRow(ctx, `SELECT model_version, state, attributes FROM eoi_core.entity_instance WHERE tenant_id=$1 AND type_name=$2 AND instance_id=$3 FOR UPDATE`, req.TenantID, req.EntityType, req.EntityID).
			Scan(&version, &state, &attrs)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: instance %s/%s", runtime.ErrNotFound, req.EntityType, req.EntityID)
		}
		if err != nil {
			return err
		}
		attrsNow := map[string]any{}
		if err := json.Unmarshal(attrs, &attrsNow); err != nil {
			return err
		}
		if req.OrgNodeID != "" {
			var nodeModel, nodeName string
			if err := tx.QueryRow(ctx, `SELECT model_package_id, name FROM eoi_core.organization_node
				WHERE tenant_id=$1 AND node_id=$2`, req.TenantID, req.OrgNodeID).Scan(&nodeModel, &nodeName); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return fmt.Errorf("%w: organization node %s", runtime.ErrNotFound, req.OrgNodeID)
				}
				return err
			}
			if nodeModel != "" {
				version = nodeModel
			}
		}
		req.ModelVersion = version
		c, err := s.loadModelTx(ctx, tx, req.TenantID, version)
		if err != nil {
			return err
		}
		updateForm := req.Command == "UpdateAttributes"
		cmd := kernel.Command{Name: req.Command, Entity: req.EntityType, To: state}
		var applyAttrs []byte
		if updateForm {
			if req.Capability != "entity.update" || len(req.Attributes) == 0 {
				return fmt.Errorf("%w: UpdateAttributes requires entity.update and a non-empty form", runtime.ErrValidation)
			}
			entity, ok := c.Package.Entity(req.EntityType)
			if !ok {
				return fmt.Errorf("%w: entity %s", runtime.ErrNotFound, req.EntityType)
			}
			merged := map[string]any{}
			if err := json.Unmarshal(attrs, &merged); err != nil {
				return err
			}
			for k, v := range req.Attributes {
				merged[k] = v
			}
			if err := runtime.ValidateAttributes(entity, merged); err != nil {
				return err
			}
			applyAttrs, err = json.Marshal(merged)
			if err != nil {
				return err
			}
			cmd.To = state
		} else {
			var ok bool
			cmd, ok = c.Package.Command(req.EntityType, req.Command)
			if !ok {
				return fmt.Errorf("%w: command %s on %s", runtime.ErrTransition, req.Command, req.EntityType)
			}
			if !fromAllowed(cmd.From, state) {
				return fmt.Errorf("%w: %s cannot run from %s", runtime.ErrTransition, req.Command, state)
			}
		}

		g, err := selectGrantTx(ctx, tx, req.TenantID, req.GrantID)
		if err != nil {
			return err
		}
		if g.ActorID != req.Actor.ID || g.Capability != req.Capability || g.EntityType != req.EntityType || g.EntityID != req.EntityID {
			return fmt.Errorf("%w: grant %s", eep.ErrGrantScope, g.ID)
		}
		if updateForm {
			if g.Permission != "entity.write" || g.Command != "UpdateAttributes" || g.Capability != "entity.update" {
				return fmt.Errorf("%w: form grant must be bound to UpdateAttributes", eep.ErrGrantScope)
			}
		} else {
			if g.Command == "" {
				matches := commandsForGrant(c.Package, req.EntityType, g.Permission, g.Capability, "")
				if len(matches) != 1 {
					return fmt.Errorf("%w: legacy grant %s does not name a command", eep.ErrGrantScope, g.ID)
				}
			}
			if g.Command != "" && g.Command != cmd.Name {
				return fmt.Errorf("%w: grant %s is bound to %s, not %s", eep.ErrGrantScope, g.ID, g.Command, cmd.Name)
			}
			if g.Capability != cmd.Capability || g.Permission != cmd.Permission {
				return fmt.Errorf("%w: grant %s command %s does not match capability/permission", eep.ErrGrantScope, g.ID, cmd.Name)
			}
		}
		if g.ModelVersion == "" {
			if !s.allowLegacyGrants {
				return fmt.Errorf("%w: grant %s has no model version", eep.ErrGrantScope, g.ID)
			}
		} else if g.ModelVersion != version {
			return fmt.Errorf("%w: grant model %s is not active %s", eep.ErrGrantScope, g.ModelVersion, version)
		}
		now := time.Now().UTC()
		if (!g.NotBefore.IsZero() && now.Before(g.NotBefore)) || now.After(g.ExpiresAt) || g.Used >= g.MaxCalls || g.RevokedAt != nil {
			return fmt.Errorf("%w: %s", eep.ErrGrantExpired, g.ID)
		}
		if g.Scope != nil {
			if g.Scope.OrgNodeID != "" && g.Scope.OrgNodeID != req.OrgNodeID {
				return fmt.Errorf("%w: grant is scoped to org node %s", eep.ErrGrantScope, g.Scope.OrgNodeID)
			}
			if g.Scope.Resource != "" && g.Scope.Resource != req.EntityType+"/"+req.EntityID {
				return fmt.Errorf("%w: grant is scoped to resource %s", eep.ErrGrantScope, g.Scope.Resource)
			}
			for _, dc := range req.DataClasses {
				if !scopeHasDataClass(g.Scope.DataClasses, dc) {
					return fmt.Errorf("%w: data class %s is outside grant scope", eep.ErrGrantScope, dc)
				}
			}
		}
		amountCents := req.AmountCents
		if amountCents == 0 {
			amountCents = amountFromAttributes(req.Attributes)
		}
		if g.Limits != nil {
			if g.Limits.MaxAmountCents > 0 && amountCents > g.Limits.MaxAmountCents {
				return fmt.Errorf("%w: amount %d exceeds max_amount_cents %d", eep.ErrRisk, amountCents, g.Limits.MaxAmountCents)
			}
			if g.Limits.MaxPerCallCents > 0 && amountCents > g.Limits.MaxPerCallCents {
				return fmt.Errorf("%w: amount %d exceeds max_per_call_cents %d", eep.ErrRisk, amountCents, g.Limits.MaxPerCallCents)
			}
			if g.Limits.MaxTotalAmountCents > 0 && g.UsedAmountCents+amountCents > g.Limits.MaxTotalAmountCents {
				return fmt.Errorf("%w: cumulative amount %d exceeds max_total_amount_cents %d", eep.ErrRisk, g.UsedAmountCents+amountCents, g.Limits.MaxTotalAmountCents)
			}
		}
		var delegatedParents []*eep.Grant
		if g.DelegatedFrom != "" {
			delegatedParents, err = delegationParentsTx(ctx, tx, *g, amountCents)
			if err != nil {
				return err
			}
		}
		dataClasses := append([]string(nil), req.DataClasses...)
		if len(dataClasses) == 0 && g.Scope != nil {
			dataClasses = append(dataClasses, g.Scope.DataClasses...)
		}
		assessment := risk.Classify(cmd.Risk, amountCents, req.Actor.Kind, dataClasses, cmd.RequiresApproval)
		grantedRisk := g.RiskClass
		if grantedRisk == "" {
			grantedRisk = g.Risk
		}
		if !risk.AtLeast(grantedRisk, assessment.Class) {
			return fmt.Errorf("%w: execution is %s but grant is %s", eep.ErrRisk, assessment.Class, grantedRisk)
		}
		if g.Limits != nil && g.Limits.MaxRisk != "" && !risk.AtLeast(g.Limits.MaxRisk, assessment.Class) {
			return fmt.Errorf("%w: execution %s exceeds max_risk %s", eep.ErrRisk, assessment.Class, g.Limits.MaxRisk)
		}
		if assessment.RequiresApproval || risk.AtLeast(grantedRisk, risk.R3) {
			approver, err := requireApprovalsTx(ctx, tx, *g)
			if err != nil {
				return err
			}
			if g.AuthorizerID != "" && g.AuthorizerID != approver {
				return fmt.Errorf("%w: grant authorizer %s is not approval %s", eep.ErrApproval, g.AuthorizerID, approver)
			}
		}
		// Legacy grants are only accepted when explicitly enabled by the
		// deployment. The default is fail-closed.
		if g.Signature == "" || g.IssuerID == "" {
			if !s.allowLegacyGrants {
				return fmt.Errorf("%w: unsigned legacy grant %s is disabled", eep.ErrSignature, g.ID)
			}
		} else if err := eep.VerifyGrant(*g, s.grantKeyID, s.grantSecret); err != nil {
			return err
		}
		allowed, err := hasPermissionTx(ctx, tx, req.TenantID, req.Actor.Roles, g.Permission)
		if err != nil {
			return err
		}
		if !allowed {
			return fmt.Errorf("%w: %s", eep.ErrPolicy, g.Permission)
		}
		env := "business"
		if g.Scope != nil && g.Scope.Environment != "" {
			env = g.Scope.Environment
		}
		if err := checkOrganizationPolicyTx(ctx, tx, req, g.Permission, env, amountCents); err != nil {
			return err
		}
		policyDecision, err := s.decidePolicyTx(ctx, tx, req.TenantID, req.Actor, g.Permission, req.EntityType+"/"+req.EntityID, grantedRisk, dataClasses, env)
		if err != nil {
			return err
		}
		if !policyDecision.Allowed {
			return fmt.Errorf("%w: %s", eep.ErrPolicy, policyDecision.Reason)
		}
		selfAttrs := map[string]any{}
		for k, v := range attrsNow {
			selfAttrs[k] = v
		}
		if updateForm {
			for k, v := range req.Attributes {
				selfAttrs[k] = v
			}
		}
		selfAttrs["state"] = state
		commandAttrs := map[string]any{"state": state}
		for k, v := range req.Attributes {
			commandAttrs[k] = v
		}
		ruleCtx := map[string]any{
			"self": selfAttrs, "command": commandAttrs,
			"actor": map[string]any{"id": req.Actor.ID, "kind": req.Actor.Kind, "roles": rolesAny(req.Actor.Roles)},
			"grant": map[string]any{
				"id": g.ID, "risk": grantedRisk, "permission": g.Permission,
				"owner_id": g.OwnerID, "issuer_id": g.IssuerID,
			},
			"tenant": req.TenantID, "now": now.Format(time.RFC3339),
			"risk": map[string]any{"class": assessment.Class, "base": assessment.Base},
		}
		if err := c.Package.EvaluateRuntimeRules(req.EntityType, req.Command, ruleCtx); err != nil {
			return fmt.Errorf("%w: %v", eep.ErrSemantic, err)
		}

		adapter, ok := s.adapters[req.Actor.Kind]
		if !ok {
			return fmt.Errorf("%w: no execution adapter for actor kind %q", eep.ErrPolicy, req.Actor.Kind)
		}
		outcome, err := adapter.Execute(ctx, s, tx, req, state, cmd, applyAttrs)
		if err != nil {
			return err
		}
		if !updateForm {
			fields := make(map[string]any, len(selfAttrs)+len(commandAttrs))
			for key, value := range selfAttrs {
				fields[key] = value
			}
			for key, value := range commandAttrs {
				fields[key] = value
			}
			if err := c.Package.ValidateEventContract(req.EntityType, req.Command, fields, len(outcome.Evidence) > 0); err != nil {
				return fmt.Errorf("%w: %w", eep.ErrEventContract, err)
			}
		}
		ev := outcome.Event
		at := ev.At
		state = outcome.State
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.grant_record
			SET used=used+1, used_amount_cents=used_amount_cents+$3
			WHERE tenant_id=$1 AND grant_id=$2`, req.TenantID, g.ID, amountCents); err != nil {
			return err
		}
		for _, parent := range delegatedParents {
			if _, err := tx.Exec(ctx, `UPDATE eoi_core.grant_record
				SET used=used+1, used_amount_cents=used_amount_cents+$3
				WHERE tenant_id=$1 AND grant_id=$2`, req.TenantID, parent.ID, amountCents); err != nil {
				return err
			}
		}
		result = &eep.Result{
			RequestID: req.ID, TenantID: req.TenantID, EntityType: req.EntityType, EntityID: req.EntityID,
			State: cmd.To, Event: ev,
			Accountability: eep.Accountability{
				RequesterID: req.RequesterID, ActorID: req.Actor.ID, AuthorizerID: g.AuthorizerID, OwnerID: g.OwnerID,
				GrantID: g.ID, Capability: g.Capability, Command: cmd.Name, Permission: g.Permission, ModelVersion: version,
			},
			At: at,
		}
		if !updateForm {
			providerPayload := map[string]any{
				"request_id": req.ID, "tenant_id": req.TenantID, "capability": req.Capability,
				"entity_type": req.EntityType, "entity_id": req.EntityID, "command": req.Command,
				"state": cmd.To, "event": ev, "grant_id": g.ID, "actor_id": req.Actor.ID, "at": at,
			}
			jobIDs, err := s.enqueueProviderJobsTx(ctx, tx, req.TenantID, req.ID, eepSessionID(req.TenantID, req.ID), "", req.Capability, providerPayload)
			if err != nil {
				return err
			}
			result.ProviderJobs = jobIDs
			if len(jobIDs) > 0 {
				if _, err := tx.Exec(ctx, `UPDATE eoi_core.tenant_usage SET provider_calls=provider_calls+$1, updated_at=now()
					WHERE tenant_id=$2 AND period_start=date_trunc('month', now())::date`, len(jobIDs), req.TenantID); err != nil {
					return err
				}
			}
		}
		for _, e := range outcome.Evidence {
			if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.eep_evidence
				(tenant_id, evidence_id, session_id, kind, uri, sha256, detail, at)
				VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb,$8)`,
				req.TenantID, e.ID, eepSessionID(req.TenantID, req.ID), e.Kind, e.URI, e.SHA256, e.Detail, e.At); err != nil {
				return err
			}
		}
		if err := recordAutomaticFactsTx(ctx, tx, req, selfAttrs, state); err != nil {
			return err
		}
		if err := recordEEPSessionTx(ctx, tx, req, result); err != nil {
			return err
		}
		raw, err = json.Marshal(result)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.request_result (tenant_id, request_id, grant_id, entity_type, entity_id, state, result_json) VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb)`, req.TenantID, req.ID, g.ID, req.EntityType, req.EntityID, cmd.To, raw); err != nil {
			return err
		}
		return appendAuditTx(ctx, tx, governance.AuditEntry{TenantID: req.TenantID, ActorID: req.Actor.ID, Action: "execute", Subject: req.ID, Result: "success"})
	})
	if err != nil {
		_ = s.appendDenialAudit(context.Background(), req, err)
		s.recordFailureEEPSession(context.Background(), req, err)
		return nil, err
	}
	return result, nil
}

// ResetTenant removes every tenant-scoped row so the offline demo can be
// rebuilt deterministically with one command. It is intentionally limited to
// the tenant row and cascades; platform metadata is removed explicitly.
func (s *Service) ResetTenant(ctx context.Context, tenantID string) error {
	if strings.TrimSpace(tenantID) == "" {
		return fmt.Errorf("tenant is required")
	}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM eoi_core.tenant WHERE tenant_id=$1`, tenantID); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.models, tenantID)
	delete(s.active, tenantID)
	s.mu.Unlock()
	return nil
}

// TenantStatus returns the lifecycle status of a tenant. The query is scoped
// through TenantTx so the tenant table stays behind the same RLS boundary as
// every other tenant-owned row.
func (s *Service) TenantStatus(ctx context.Context, tenantID string) (string, error) {
	var status string
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT status FROM eoi_core.tenant WHERE tenant_id=$1`, tenantID).Scan(&status)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("tenant %s not found", tenantID)
	}
	return status, err
}

func (s *Service) Allowed(ctx context.Context, tenantID string, roles []string, permission string) (bool, error) {
	var allowed bool
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var err error
		allowed, err = hasPermissionTx(ctx, tx, tenantID, roles, permission)
		return err
	})
	return allowed, err
}

func (s *Service) AppendAudit(ctx context.Context, entry governance.AuditEntry) error {
	if err := s.EnsureTenant(ctx, entry.TenantID, ""); err != nil {
		return err
	}
	return TenantTx(ctx, s.pool, entry.TenantID, func(tx pgx.Tx) error {
		return appendAuditTx(ctx, tx, entry)
	})
}

func (s *Service) Audit(ctx context.Context, tenantID string, limit int) ([]governance.AuditEntry, error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	var out []governance.AuditEntry
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT seq, actor_id, action, subject, result, prev_hash, hash, at FROM eoi_core.audit_entry ORDER BY seq DESC LIMIT $1`, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			e := governance.AuditEntry{TenantID: tenantID}
			if err := rows.Scan(&e.Seq, &e.ActorID, &e.Action, &e.Subject, &e.Result, &e.PrevHash, &e.Hash, &e.At); err != nil {
				return err
			}
			out = append(out, e)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) ActiveModel(tenantID string) (*model.Compiled, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	version := s.active[tenantID]
	if version == "" {
		return nil, false
	}
	c := s.models[tenantID][version]
	return c, c != nil
}

func (s *Service) loadModelTx(ctx context.Context, tx pgx.Tx, tenantID, version string) (*model.Compiled, error) {
	if c := s.cachedModel(tenantID, version); c != nil {
		return c, nil
	}
	var raw []byte
	var digest string
	var sigRaw []byte
	if err := tx.QueryRow(ctx, `SELECT package_json, digest, COALESCE(signature, 'null'::jsonb) FROM eoi_core.model_package WHERE tenant_id=$1 AND version=$2`, tenantID, version).Scan(&raw, &digest, &sigRaw); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: model %s/%s", runtime.ErrNotFound, tenantID, version)
		}
		return nil, err
	}
	c, err := model.CompileBytes(raw)
	if err != nil {
		return nil, err
	}
	if c.Digest != digest {
		return nil, fmt.Errorf("model digest mismatch for %s/%s", tenantID, version)
	}
	if err := s.verifyStoredModel(c.Package, c.Digest, sigRaw); err != nil {
		return nil, err
	}
	s.cacheModel(tenantID, c)
	return c, nil
}

func (s *Service) verifyStoredModel(pkg kernel.Package, digest string, sigRaw []byte) error {
	var sig *model.PackageSignature
	if len(sigRaw) > 0 && string(sigRaw) != "null" {
		var parsed model.PackageSignature
		if err := json.Unmarshal(sigRaw, &parsed); err != nil {
			return fmt.Errorf("decode model signature: %w", err)
		}
		sig = &parsed
	}
	if sig != nil {
		if s.modelVerifier == nil {
			return fmt.Errorf("%w: model is signed but no model verifier is configured", model.ErrSignature)
		}
		artifact := model.Artifact{MediaType: "application/vnd.eoi.model+json", SHA256: digest, Signature: sig, Immutable: true}
		if err := model.VerifyArtifact(pkg, artifact, s.modelVerifier); err != nil {
			return fmt.Errorf("%w: %v", model.ErrSignature, err)
		}
	} else if s.requireSigned {
		return fmt.Errorf("%w: model is unsigned and EOI_REQUIRE_SIGNED_MODEL=1", model.ErrSignature)
	}
	return nil
}

func (s *Service) cacheModel(tenantID string, c *model.Compiled) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.models[tenantID] == nil {
		s.models[tenantID] = map[string]*model.Compiled{}
	}
	s.models[tenantID][c.Package.Version] = c
}

func (s *Service) cachedModel(tenantID, version string) *model.Compiled {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.models[tenantID][version]
}

func (s *Service) setActive(tenantID, version string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.active[tenantID] = version
}

func (s *Service) appendEventTx(ctx context.Context, tx pgx.Tx, tenantID, typeName, instanceID, command, from, to, actorID, actorKind string, at time.Time) (runtime.Event, error) {
	if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.event_chain (tenant_id) VALUES ($1) ON CONFLICT (tenant_id) DO NOTHING`, tenantID); err != nil {
		return runtime.Event{}, err
	}
	var seq int64
	var prev string
	if err := tx.QueryRow(ctx, `UPDATE eoi_core.event_chain SET last_seq=last_seq+1 WHERE tenant_id=$1 RETURNING last_seq,last_hash`, tenantID).Scan(&seq, &prev); err != nil {
		return runtime.Event{}, err
	}
	ev := runtime.Event{TenantID: tenantID, TypeName: typeName, InstanceID: instanceID, Command: command, From: from, To: to, ActorID: actorID, ActorKind: actorKind, At: at}
	hash := eventHash(seq, ev, prev)
	if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.entity_event (tenant_id, seq, event_id, type_name, instance_id, command, from_state, to_state, actor_id, actor_kind, at, prev_hash, hash) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		tenantID, seq, randomID(), typeName, instanceID, command, from, to, actorID, actorKind, at, prev, hash); err != nil {
		return runtime.Event{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE eoi_core.event_chain SET last_hash=$1 WHERE tenant_id=$2`, hash, tenantID); err != nil {
		return runtime.Event{}, err
	}
	return ev, nil
}

func appendAuditTx(ctx context.Context, tx pgx.Tx, entry governance.AuditEntry) error {
	if entry.TenantID == "" {
		return fmt.Errorf("audit tenant is required")
	}
	if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.audit_chain (tenant_id) VALUES ($1) ON CONFLICT (tenant_id) DO NOTHING`, entry.TenantID); err != nil {
		return err
	}
	var seq int64
	var prev string
	if err := tx.QueryRow(ctx, `UPDATE eoi_core.audit_chain SET last_seq=last_seq+1 WHERE tenant_id=$1 RETURNING last_seq,last_hash`, entry.TenantID).Scan(&seq, &prev); err != nil {
		return err
	}
	entry.Seq = int(seq)
	entry.PrevHash = prev
	entry.Hash = governance.EntryHash(entry)
	if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.audit_entry (tenant_id, seq, actor_id, action, subject, result, prev_hash, hash) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		entry.TenantID, entry.Seq, entry.ActorID, entry.Action, entry.Subject, entry.Result, entry.PrevHash, entry.Hash); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE eoi_core.audit_chain SET last_hash=$1 WHERE tenant_id=$2`, entry.Hash, entry.TenantID)
	return err
}

func (s *Service) appendDenialAudit(ctx context.Context, req eep.Request, cause error) error {
	if req.TenantID == "" || req.ID == "" {
		return nil
	}
	result := "denied"
	if errors.Is(cause, runtime.ErrTransition) || errors.Is(cause, runtime.ErrNotFound) {
		result = "failed"
	}
	return s.AppendAudit(ctx, governance.AuditEntry{TenantID: req.TenantID, ActorID: req.Actor.ID, Action: "execute", Subject: req.ID, Result: result})
}

type grantScanner interface {
	Scan(dest ...any) error
}

func scanGrant(scanner grantScanner, tenantID string) (*eep.Grant, error) {
	g := &eep.Grant{TenantID: tenantID}
	var revoked time.Time
	var notBefore time.Time
	var scopeRaw, limitsRaw, reasonsRaw, approvalsRaw []byte
	err := scanner.Scan(&g.ID, &g.OwnerID, &g.OwnerKind, &g.ActorID, &g.ActorKind, &g.IssuerID, &g.AuthorizerID,
		&g.Capability, &g.Command, &g.ModelVersion, &g.EntityType, &g.EntityID, &g.Permission,
		&g.Risk, &g.RiskClass, &reasonsRaw, &scopeRaw, &limitsRaw,
		&g.MaxCalls, &g.Used, &g.UsedAmountCents, &g.ExpiresAt, &notBefore,
		&g.ApprovalID, &approvalsRaw, &g.RequiredApprovals,
		&g.DecisionID, &g.PolicyVersion, &g.DelegatedFrom, &g.DelegationDepth,
		&g.Signature, &g.SignatureKeyID, &revoked)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("%w: grant", eep.ErrNoGrant)
	}
	if err != nil {
		return nil, err
	}
	if !revoked.IsZero() {
		g.RevokedAt = &revoked
	}
	if !notBefore.IsZero() {
		g.NotBefore = notBefore
	}
	if len(reasonsRaw) > 0 {
		_ = json.Unmarshal(reasonsRaw, &g.RiskReasons)
	}
	if len(scopeRaw) > 0 {
		_ = json.Unmarshal(scopeRaw, &g.Scope)
	}
	if len(limitsRaw) > 0 {
		_ = json.Unmarshal(limitsRaw, &g.Limits)
	}
	if len(approvalsRaw) > 0 {
		_ = json.Unmarshal(approvalsRaw, &g.ApprovalIDs)
	}
	if len(g.ApprovalIDs) == 0 && g.ApprovalID != "" {
		g.ApprovalIDs = []string{g.ApprovalID}
	}
	return g, nil
}

func selectGrantTx(ctx context.Context, tx pgx.Tx, tenantID, grantID string) (*eep.Grant, error) {
	row := tx.QueryRow(ctx, `SELECT grant_id, owner_id, owner_kind, actor_id, COALESCE(actor_kind,''),
		COALESCE(issuer_id,''), COALESCE(authorizer_id,''), capability, COALESCE(command,''), COALESCE(model_version,''),
		entity_type, entity_id, permission, risk, COALESCE(risk_class,''), COALESCE(risk_reasons,'[]'::jsonb),
		COALESCE(scope,'{}'::jsonb), COALESCE(limits,'{}'::jsonb), max_calls, used, COALESCE(used_amount_cents,0),
		expires_at, COALESCE(not_before, '0001-01-01 00:00:00+00'::timestamptz),
		COALESCE(approval_id,''), COALESCE(approval_ids,'[]'::jsonb), COALESCE(required_approvals,0),
		COALESCE(decision_id,''), COALESCE(policy_version,''), COALESCE(delegated_from,''), COALESCE(delegation_depth,0),
		COALESCE(signature,''), COALESCE(signature_key_id,''),
		COALESCE(revoked_at, '0001-01-01 00:00:00+00'::timestamptz)
		FROM eoi_core.grant_record WHERE tenant_id=$1 AND grant_id=$2 FOR UPDATE`, tenantID, grantID)
	g, err := scanGrant(row, tenantID)
	if err != nil {
		return nil, err
	}
	return g, nil
}

func (s *Service) ListGrants(ctx context.Context, tenantID, entityType, entityID string, limit int) ([]eep.Grant, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	out := []eep.Grant{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT grant_id, owner_id, owner_kind, actor_id, COALESCE(actor_kind,''),
			COALESCE(issuer_id,''), COALESCE(authorizer_id,''), capability, COALESCE(command,''), COALESCE(model_version,''),
			entity_type, entity_id, permission, risk, COALESCE(risk_class,''), COALESCE(risk_reasons,'[]'::jsonb),
			COALESCE(scope,'{}'::jsonb), COALESCE(limits,'{}'::jsonb), max_calls, used, COALESCE(used_amount_cents,0),
			expires_at, COALESCE(not_before, '0001-01-01 00:00:00+00'::timestamptz),
			COALESCE(approval_id,''), COALESCE(approval_ids,'[]'::jsonb), COALESCE(required_approvals,0),
			COALESCE(decision_id,''), COALESCE(policy_version,''), COALESCE(delegated_from,''), COALESCE(delegation_depth,0),
			COALESCE(signature,''), COALESCE(signature_key_id,''),
			COALESCE(revoked_at, '0001-01-01 00:00:00+00'::timestamptz)
			FROM eoi_core.grant_record
			WHERE tenant_id=$1 AND ($2='' OR entity_type=$2) AND ($3='' OR entity_id=$3)
			ORDER BY created_at DESC LIMIT $4`, tenantID, entityType, entityID, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			g, err := scanGrant(rows, tenantID)
			if err != nil {
				return err
			}
			out = append(out, *g)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) RevokeGrant(ctx context.Context, tenantID, grantID, actorID, reason string) error {
	if strings.TrimSpace(actorID) == "" {
		return fmt.Errorf("%w: revoking actor is required", eep.ErrPolicy)
	}
	return TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		g, err := selectGrantTx(ctx, tx, tenantID, grantID)
		if err != nil {
			return err
		}
		if actorID != g.IssuerID && actorID != g.AuthorizerID && actorID != g.OwnerID {
			return fmt.Errorf("%w: actor is not accountable for grant %s", eep.ErrGrantScope, grantID)
		}
		if g.RevokedAt != nil {
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.grant_record SET revoked_at=now() WHERE tenant_id=$1 AND grant_id=$2`, tenantID, grantID); err != nil {
			return err
		}
		detail := reason
		if detail == "" {
			detail = "operator revoked grant"
		}
		return appendAuditTx(ctx, tx, governance.AuditEntry{TenantID: tenantID, ActorID: actorID, Action: "grant.revoke", Subject: grantID, Result: "revoked:" + detail})
	})
}

func hasPermissionTx(ctx context.Context, tx pgx.Tx, tenantID string, roles []string, permission string) (bool, error) {
	if len(roles) == 0 || permission == "" {
		return false, nil
	}
	var allowed bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM eoi_core.role_permission WHERE tenant_id=$1 AND permission=$2 AND role = ANY($3))`, tenantID, permission, roles).Scan(&allowed)
	return allowed, err
}

func validateGrant(actor governance.Identity, g eep.Grant) error {
	if actor.ID == "" || actor.TenantID == "" || actor.Kind == "" || g.ID == "" || g.TenantID == "" ||
		g.OwnerID == "" || g.ActorID == "" || g.Capability == "" || g.EntityType == "" ||
		g.EntityID == "" || g.Permission == "" || g.MaxCalls <= 0 || g.ExpiresAt.IsZero() {
		return fmt.Errorf("%w: incomplete grant", eep.ErrPolicy)
	}
	if g.TenantID != actor.TenantID || g.IssuerID != actor.ID {
		return fmt.Errorf("%w: grant tenant/issuer mismatch", eep.ErrGrantScope)
	}
	if g.OwnerKind != "human" {
		return fmt.Errorf("%w: accountability owner must be human", eep.ErrPolicy)
	}
	if !g.NotBefore.IsZero() && g.NotBefore.After(g.ExpiresAt) {
		return fmt.Errorf("%w: not_before is after expires_at", eep.ErrPolicy)
	}
	return nil
}

func eventHash(seq int64, ev runtime.Event, prev string) string {
	payload := fmt.Sprintf("%d|%s|%s|%s|%s|%s|%s|%s|%s", seq, ev.TenantID, ev.TypeName, ev.InstanceID, ev.Command, ev.From, ev.To, ev.ActorID, prev)
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:])
}

func randomID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func uniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func amountFromAttributes(attrs map[string]any) int64 {
	if attrs == nil {
		return 0
	}
	for _, key := range []string{"amount_cents", "amountCents", "total_cents"} {
		if v, ok := attrs[key]; ok {
			if cents, ok := toInt64(v); ok {
				return cents
			}
		}
	}
	for _, key := range []string{"amount", "total", "price"} {
		if v, ok := attrs[key]; ok {
			if amount, ok := toFloat64(v); ok {
				return int64(amount * 100)
			}
		}
	}
	return 0
}

func toInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		return int64(n), true
	case json.Number:
		i, err := n.Int64()
		return i, err == nil
	default:
		return 0, false
	}
}

func toFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case float64:
		return n, true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

func rolesAny(roles []string) []any {
	out := make([]any, 0, len(roles))
	for _, r := range roles {
		out = append(out, r)
	}
	return out
}

func scopeHasDataClass(classes []string, want string) bool {
	for _, c := range classes {
		if strings.EqualFold(strings.TrimSpace(c), strings.TrimSpace(want)) {
			return true
		}
	}
	return false
}

func fromAllowed(from []string, state string) bool {
	for _, s := range from {
		if s == state {
			return true
		}
	}
	return false
}

// reserveExecutionTx atomically consumes one monthly execution unit. If the
// quota is exhausted it returns billing.ErrQuotaExceeded and the transaction
// rolls back, so a failed command does not consume quota.
func reserveExecutionTx(ctx context.Context, tx pgx.Tx, tenantID string) error {
	if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.tenant_usage (tenant_id, period_start)
		VALUES ($1, date_trunc('month', now())::date) ON CONFLICT DO NOTHING`, tenantID); err != nil {
		return err
	}
	var quota int64
	err := tx.QueryRow(ctx, `SELECT execution_quota FROM eoi_core.tenant_plan WHERE tenant_id=$1`, tenantID).Scan(&quota)
	if errors.Is(err, pgx.ErrNoRows) {
		quota = -1
	} else if err != nil {
		return err
	}
	if quota < 0 {
		_, err := tx.Exec(ctx, `UPDATE eoi_core.tenant_usage SET executions=executions+1, updated_at=now()
			WHERE tenant_id=$1 AND period_start=date_trunc('month', now())::date`, tenantID)
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE eoi_core.tenant_usage SET executions=executions+1, updated_at=now()
		WHERE tenant_id=$1 AND period_start=date_trunc('month', now())::date AND executions < $2`, tenantID, quota)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return billing.ErrQuotaExceeded
	}
	return nil
}

func cloneMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
