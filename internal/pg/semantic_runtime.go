package pg

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"eoi/internal/capability"
	"eoi/internal/experience"
	"eoi/internal/governance"
	"eoi/internal/kernel"
	"eoi/internal/model"
	"eoi/internal/operating"
	"eoi/internal/organization"
)

// CapabilityPortfolioView keeps the existing binding-oriented portfolio while
// adding the decision-complete assessment. The old fields stay at the top level
// so existing consoles can keep reading `bindings` and `gaps`.
type CapabilityPortfolioView struct {
	capability.Portfolio
	Assessment capability.PortfolioAssessment `json:"assessment"`
}

// MigrationPreview is the plan an operator sees before any instance is moved.
// It is also the contract used by the API and by the release derivation path.
type MigrationPreview struct {
	From string              `json:"from"`
	To   string              `json:"to"`
	Plan model.MigrationPlan `json:"plan"`
}

// MigrationRun records both preview and replay attempts. A run is evidence, so
// errors are retained instead of being reduced to a count.
type MigrationRun struct {
	ID          string              `json:"id"`
	FromVersion string              `json:"from_version"`
	ToVersion   string              `json:"to_version"`
	Mode        string              `json:"mode"`
	Percent     int                 `json:"percent"`
	Status      string              `json:"status"`
	Plan        model.MigrationPlan `json:"plan"`
	Migrated    int64               `json:"migrated"`
	Skipped     int64               `json:"skipped"`
	Errors      []string            `json:"errors,omitempty"`
	Actor       string              `json:"actor,omitempty"`
	CreatedAt   time.Time           `json:"created_at,omitempty"`
	CompletedAt *time.Time          `json:"completed_at,omitempty"`
}

// OperatingStepResult is the scheduler's decision plus the tasks it actually
// dispatched. A decision without dispatch was the previous gap: the runtime
// looked correct but nothing entered the durable execution path.
type OperatingStepResult struct {
	Decision   operating.RuntimeDecision `json:"decision"`
	Dispatched []string                  `json:"dispatched"`
	Failures   map[string]string         `json:"failures,omitempty"`
}

func (s *Service) PutAccountabilityAssignment(ctx context.Context, tenantID string, a kernel.AccountabilityAssignment) (*kernel.AccountabilityAssignment, error) {
	a.TenantID = tenantID
	if strings.TrimSpace(a.ID) == "" {
		a.ID = fmt.Sprintf("accountability:%s:%d", a.Capability, time.Now().UTC().UnixNano())
	}
	if a.EffectiveFrom.IsZero() {
		a.EffectiveFrom = time.Now().UTC()
	}
	if err := a.Validate(); err != nil {
		return nil, err
	}
	if err := s.EnsureTenant(ctx, tenantID, ""); err != nil {
		return nil, err
	}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.accountability_assignment
			(tenant_id, assignment_id, capability, owner_id, quality_owner, change_approver,
			 outcome_owner, authorization_owner, effective_from, effective_to, source, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,now())
			ON CONFLICT (tenant_id, assignment_id) DO UPDATE SET
				capability=EXCLUDED.capability, owner_id=EXCLUDED.owner_id,
				quality_owner=EXCLUDED.quality_owner, change_approver=EXCLUDED.change_approver,
				outcome_owner=EXCLUDED.outcome_owner, authorization_owner=EXCLUDED.authorization_owner,
				effective_from=EXCLUDED.effective_from, effective_to=EXCLUDED.effective_to,
				source=EXCLUDED.source, updated_at=now()`,
			tenantID, a.ID, a.Capability, a.OwnerID, a.QualityOwner, a.ChangeApprover,
			a.OutcomeOwner, a.AuthorizationOwner, a.EffectiveFrom, nullableTime(a.EffectiveTo), a.Source)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (s *Service) ListAccountabilityAssignments(ctx context.Context, tenantID, capabilityID string) ([]kernel.AccountabilityAssignment, error) {
	out := []kernel.AccountabilityAssignment{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT assignment_id, capability, owner_id, quality_owner,
			change_approver, outcome_owner, authorization_owner, effective_from, effective_to, source
			FROM eoi_core.accountability_assignment
			WHERE tenant_id=$1 AND ($2='' OR capability=$2)
			ORDER BY capability, effective_from DESC`, tenantID, capabilityID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var a kernel.AccountabilityAssignment
			var effectiveTo *time.Time
			a.TenantID = tenantID
			if err := rows.Scan(&a.ID, &a.Capability, &a.OwnerID, &a.QualityOwner,
				&a.ChangeApprover, &a.OutcomeOwner, &a.AuthorizationOwner,
				&a.EffectiveFrom, &effectiveTo, &a.Source); err != nil {
				return err
			}
			if effectiveTo != nil {
				a.EffectiveTo = *effectiveTo
			}
			out = append(out, a)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) CapabilityPortfolioAssessment(ctx context.Context, tenantID string, demand map[string]int, compositions []capability.Composition) (*CapabilityPortfolioView, error) {
	defs, err := s.ListCapabilityDefinitions(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	providers, err := s.ListCapabilityProviders(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	portfolio := capability.BuildPortfolio(tenantID, defs, providers)
	if demand == nil {
		demand = map[string]int{}
	}
	for _, d := range defs {
		if demand[d.ID] <= 0 {
			demand[d.ID] = 1
		}
	}
	assessment := capability.AssessPortfolio(tenantID, defs, providers, demand, compositions)
	return &CapabilityPortfolioView{Portfolio: portfolio, Assessment: assessment}, nil
}

func (s *Service) SaveCapabilityPortfolioRecord(ctx context.Context, tenantID string, view CapabilityPortfolioView) (*capability.PortfolioAssessment, error) {
	view.Assessment.TenantID = tenantID
	raw, err := json.Marshal(view.Assessment)
	if err != nil {
		return nil, err
	}
	recordID := fmt.Sprintf("portfolio:%d", time.Now().UTC().UnixNano())
	err = TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.capability_portfolio_record
			(tenant_id, record_id, assessment) VALUES ($1,$2,$3::jsonb)`,
			tenantID, recordID, raw)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &view.Assessment, nil
}

func (s *Service) PreviewModelMigration(ctx context.Context, tenantID, fromVersion, toVersion string) (*MigrationPreview, error) {
	var preview *MigrationPreview
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		base, err := loadModelPackageTx(ctx, tx, tenantID, fromVersion)
		if err != nil {
			return err
		}
		next, err := loadModelPackageTx(ctx, tx, tenantID, toVersion)
		if err != nil {
			return err
		}
		diff := model.DiffPackages(base, next)
		plan := model.PlanMigration(base, next, diff)
		preview = &MigrationPreview{From: base.Version, To: next.Version, Plan: plan}
		return nil
	})
	return preview, err
}

// RunModelMigration replays the field-level steps over pinned instances. A
// preview only records the plan; a replay applies it transactionally and
// reports every instance it refused to guess about.
func (s *Service) RunModelMigration(ctx context.Context, tenantID, fromVersion, toVersion, mode string, percent int, actor string) (*MigrationRun, error) {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		mode = "preview"
	}
	if mode != "preview" && mode != "replay" {
		return nil, fmt.Errorf("migration mode must be preview or replay")
	}
	if percent <= 0 || percent > 100 {
		percent = 100
	}
	run := &MigrationRun{ID: fmt.Sprintf("migration:%d", time.Now().UTC().UnixNano()), Mode: mode, Percent: percent, Actor: actor, Errors: []string{}}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		base, err := loadModelPackageTx(ctx, tx, tenantID, fromVersion)
		if err != nil {
			return err
		}
		next, err := loadModelPackageTx(ctx, tx, tenantID, toVersion)
		if err != nil {
			return err
		}
		if mode == "replay" {
			var releaseStatus string
			if err := tx.QueryRow(ctx, `SELECT release_status FROM eoi_core.model_package
				WHERE tenant_id=$1 AND version=$2`, tenantID, next.Version).Scan(&releaseStatus); err != nil {
				return err
			}
			if releaseStatus != "published" && releaseStatus != "active" && releaseStatus != "gray" {
				return fmt.Errorf("model version %s is %s; publish it before replaying instances", next.Version, releaseStatus)
			}
		}
		diff := model.DiffPackages(base, next)
		plan := model.PlanMigration(base, next, diff)
		run.FromVersion, run.ToVersion, run.Plan = base.Version, next.Version, plan
		run.Status = "planned"
		rawPlan, _ := json.Marshal(plan)
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.model_migration_run
			(tenant_id, run_id, from_version, to_version, mode, percent, status, plan, actor)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8::jsonb,$9)`,
			tenantID, run.ID, run.FromVersion, run.ToVersion, mode, percent, run.Status, rawPlan, actor); err != nil {
			return err
		}
		if mode == "preview" || len(plan.Steps) == 0 {
			return nil
		}
		rows, err := tx.Query(ctx, `SELECT type_name, instance_id, attributes
			FROM eoi_core.entity_instance WHERE tenant_id=$1 AND model_version=$2
			ORDER BY type_name, instance_id FOR UPDATE`, tenantID, base.Version)
		if err != nil {
			return err
		}
		type instanceRow struct {
			entity string
			id     string
			attrs  map[string]any
		}
		instances := []instanceRow{}
		for rows.Next() {
			var entity, id string
			var raw []byte
			if err := rows.Scan(&entity, &id, &raw); err != nil {
				rows.Close()
				return err
			}
			attrs := map[string]any{}
			if err := json.Unmarshal(raw, &attrs); err != nil {
				rows.Close()
				return fmt.Errorf("%s/%s attributes: %w", entity, id, err)
			}
			instances = append(instances, instanceRow{entity: entity, id: id, attrs: attrs})
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, instance := range instances {
			if percent < 100 && int(hashPercent(instance.entity+"/"+instance.id)) >= percent {
				run.Skipped++
				continue
			}
			migrated, err := model.MigrateInstance(instance.entity, instance.attrs, plan.Steps)
			if err != nil {
				run.Skipped++
				if len(run.Errors) < 100 {
					run.Errors = append(run.Errors, instance.entity+"/"+instance.id+": "+err.Error())
				}
				continue
			}
			encoded, err := json.Marshal(migrated)
			if err != nil {
				run.Skipped++
				run.Errors = append(run.Errors, instance.entity+"/"+instance.id+": encode: "+err.Error())
				continue
			}
			if _, err := tx.Exec(ctx, `UPDATE eoi_core.entity_instance
				SET attributes=$1::jsonb, model_version=$2, updated_at=now()
				WHERE tenant_id=$3 AND type_name=$4 AND instance_id=$5`,
				encoded, next.Version, tenantID, instance.entity, instance.id); err != nil {
				return err
			}
			run.Migrated++
		}
		run.Status = "completed"
		if len(run.Errors) > 0 {
			run.Status = "partial"
		}
		now := time.Now().UTC()
		run.CompletedAt = &now
		rawErrors, _ := json.Marshal(run.Errors)
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.model_migration_run
			SET status=$2, migrated=$3, skipped=$4, errors=$5::jsonb, completed_at=$6
			WHERE tenant_id=$1 AND run_id=$7`,
			tenantID, run.Status, run.Migrated, run.Skipped, rawErrors, now, run.ID); err != nil {
			return err
		}
		return appendAuditTx(ctx, tx, governance.AuditEntry{
			TenantID: tenantID, ActorID: actor, Action: "model.migration." + mode,
			Subject: run.ID, Result: run.Status,
		})
	})
	if err != nil {
		return nil, err
	}
	return run, nil
}

// StepActiveObjectives is the worker entry point. It keeps the same semantics
// as the HTTP step endpoint, so a scheduled worker and an operator-triggered
// step cannot diverge into two schedulers.
func (s *Service) StepActiveObjectives(ctx context.Context, tenantID string) ([]OperatingStepResult, error) {
	snapshot, err := s.OperatingSnapshot(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := []OperatingStepResult{}
	for _, objective := range snapshot.Objectives {
		if objective.Status != "" && objective.Status != "active" {
			continue
		}
		result, err := s.StepOperatingObjective(ctx, tenantID, objective.ID, nil)
		if err != nil {
			return out, err
		}
		if len(result.Dispatched) > 0 || len(result.Failures) > 0 || result.Decision.Replan {
			out = append(out, *result)
		}
	}
	return out, nil
}

func (s *Service) StepOperatingObjective(ctx context.Context, tenantID, objectiveID string, conditions operating.ConditionContext) (*OperatingStepResult, error) {
	snapshot, err := s.OperatingSnapshot(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	var objective *operating.Objective
	for i := range snapshot.Objectives {
		if snapshot.Objectives[i].ID == objectiveID {
			objective = &snapshot.Objectives[i]
			break
		}
	}
	if objective == nil {
		return nil, fmt.Errorf("%w: objective %s", operating.ErrObjectiveInvalid, objectiveID)
	}
	assignments, err := s.ListAccountabilityAssignments(ctx, tenantID, "")
	if err != nil {
		return nil, err
	}
	activeByCapability := map[string]kernel.AccountabilityAssignment{}
	now := time.Now().UTC()
	for _, assignment := range assignments {
		if !assignment.ActiveAt(now) {
			continue
		}
		if current, ok := activeByCapability[assignment.Capability]; !ok || assignment.EffectiveFrom.After(current.EffectiveFrom) {
			activeByCapability[assignment.Capability] = assignment
		}
	}
	activities := []operating.Activity{}
	for _, activity := range snapshot.Activities {
		if activity.GoalID != objectiveID {
			continue
		}
		activities = append(activities, activity)
	}
	for i := range activities {
		for _, task := range snapshot.Tasks {
			if task.ActivityID != activities[i].ID {
				continue
			}
			status := task.Status
			if status == "assigned" || status == "running" {
				status = "running"
			}
			task.Status = status
			if task.Owner == "" {
				if assignment, ok := activeByCapability[task.Capability]; ok {
					task.Owner = assignment.OwnerID
				}
			}
			activities[i].Tasks = append(activities[i].Tasks, task)
		}
	}
	plan := &operating.Plan{Goal: operating.Goal{ID: objective.ID, TenantID: tenantID, Name: objective.Name}, Objective: objective, Activities: activities}
	if len(activities) > 0 {
		plan.Activity = activities[0]
	}
	state := operating.BuildRuntimeState(plan, objective)
	decision := state.Step(conditions)
	result := &OperatingStepResult{Decision: decision, Dispatched: []string{}, Failures: map[string]string{}}
	for _, taskID := range decision.Start {
		if _, _, err := s.DispatchOperatingTaskWithInput(ctx, tenantID, taskID, "", nil); err != nil {
			result.Failures[taskID] = err.Error()
			continue
		}
		result.Dispatched = append(result.Dispatched, taskID)
	}
	return result, nil
}

func (s *Service) GenerateExperienceSchema(ctx context.Context, tenantID string, install bool) (*experience.ModelSchema, error) {
	if err := s.LoadActive(ctx, tenantID); err != nil {
		return nil, err
	}
	compiled, ok := s.ActiveModel(tenantID)
	if !ok || compiled == nil {
		return nil, fmt.Errorf("no active model for tenant %s", tenantID)
	}
	rolePermissions := map[string][]string{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT role, permission FROM eoi_core.role_permission WHERE tenant_id=$1 ORDER BY role, permission`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var role, permission string
			if err := rows.Scan(&role, &permission); err != nil {
				return err
			}
			rolePermissions[role] = append(rolePermissions[role], permission)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	schema := experience.GenerateModelSchema(compiled.Package, rolePermissions)
	if install {
		for _, role := range schema.Roles {
			role.TenantID = tenantID
			if _, err := s.PutRoleSchema(ctx, tenantID, role); err != nil {
				return nil, err
			}
		}
	}
	return &schema, nil
}

// EffectiveOrganizationPolicy resolves a node's inherited policy. The execution
// path calls the same narrowing rules, so a child cannot widen a parent limit.
func (s *Service) EffectiveOrganizationPolicy(ctx context.Context, tenantID, nodeID string) (*organization.Policy, error) {
	nodes, err := s.ListOrganizationNodes(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	policies, err := s.ListOrganizationPolicies(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	tree := organization.NewTreeFromNodes(nodes)
	for _, policy := range policies {
		_ = tree.SetPolicy(policy)
	}
	out := tree.EffectivePolicy(tenantID, nodeID, organization.Policy{})
	return &out, nil
}

func (s *Service) ConsolidateGroup(ctx context.Context, tenantID string, group organization.Group, transactions []organization.InternalTransaction) (*organization.ConsolidationReport, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	group.TenantID = tenantID
	report, err := group.Consolidate(transactions, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	return &report, nil
}

func loadModelPackageTx(ctx context.Context, tx pgx.Tx, tenantID, version string) (kernel.Package, error) {
	var raw []byte
	var err error
	if strings.TrimSpace(version) == "" {
		err = tx.QueryRow(ctx, `SELECT package_json FROM eoi_core.model_package
			WHERE tenant_id=$1 AND release_status='active' ORDER BY updated_at DESC LIMIT 1`, tenantID).Scan(&raw)
	} else {
		err = tx.QueryRow(ctx, `SELECT package_json FROM eoi_core.model_package
			WHERE tenant_id=$1 AND version=$2`, tenantID, version).Scan(&raw)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		if version == "" {
			return kernel.Package{}, fmt.Errorf("no active model package")
		}
		return kernel.Package{}, fmt.Errorf("model version %s does not exist", version)
	}
	if err != nil {
		return kernel.Package{}, err
	}
	var pkg kernel.Package
	if err := json.Unmarshal(raw, &pkg); err != nil {
		return kernel.Package{}, err
	}
	return pkg, nil
}

func hashPercent(value string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(value))
	return h.Sum32() % 100
}

func nullableTime(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	return &value
}
