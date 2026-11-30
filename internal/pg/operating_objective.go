package pg

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5"

	"eoi/internal/kernel"
	"eoi/internal/operating"
)

func operatingBlueprintFromPackage(pkg kernel.Package) *operating.ModelBlueprint {
	blueprint := &operating.ModelBlueprint{
		Goals:          []operating.ModelGoal{},
		Activities:     []operating.ModelActivity{},
		Orchestrations: []operating.ModelOrchestration{},
	}
	for _, goal := range pkg.Goals {
		blueprint.Goals = append(blueprint.Goals, operating.ModelGoal{
			ID: goal.ID, Metric: goal.Metric, Capability: goal.Capability, Owner: goal.Owner,
		})
	}
	for _, activity := range pkg.Activities {
		modelActivity := operating.ModelActivity{
			ID: activity.ID, Name: activity.Name, Goal: activity.Goal,
			Capability: activity.Capability, DependsOn: append([]string(nil), activity.DependsOn...),
		}
		for _, task := range activity.Tasks {
			modelTask := operating.ModelTask{
				ID: task.ID, Name: task.Name, Capability: task.Capability,
				DependsOn: append([]string(nil), task.DependsOn...),
			}
			modelActivity.Tasks = append(modelActivity.Tasks, modelTask)
		}
		blueprint.Activities = append(blueprint.Activities, modelActivity)
	}
	for _, orchestration := range pkg.Orchestrations {
		blueprint.Orchestrations = append(blueprint.Orchestrations, operating.ModelOrchestration{
			ID: orchestration.ID, Goal: orchestration.Goal, Mode: orchestration.Mode,
			Activities: append([]string(nil), orchestration.Activities...),
		})
	}
	return blueprint
}

func (s *Service) loadCapabilityOffersTx(ctx context.Context, tx pgx.Tx, tenantID string) ([]operating.CapabilityOffer, error) {
	type catalogRow struct {
		kind, risk   string
		capabilities []string
		quality      int
		cost         int
		enabled      bool
	}
	catalog := map[string]catalogRow{}
	order := []string{}
	rows, err := tx.Query(ctx, `SELECT provider_id, kind, capabilities, quality, cost_per_call, risk, enabled
		FROM eoi_core.capability_provider WHERE tenant_id=$1 ORDER BY provider_id`, tenantID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		var row catalogRow
		var capsRaw []byte
		if err := rows.Scan(&id, &row.kind, &capsRaw, &row.quality, &row.cost, &row.risk, &row.enabled); err != nil {
			rows.Close()
			return nil, err
		}
		if err := json.Unmarshal(capsRaw, &row.capabilities); err != nil {
			rows.Close()
			return nil, fmt.Errorf("capability provider %s capabilities: %w", id, err)
		}
		catalog[id] = row
		order = append(order, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// A connection is authoritative for transport providers: disabling or
	// removing it must also remove its offers. Connection-only rows are legacy
	// or externally provisioned and still produce a default offer.
	type connectionRow struct {
		capabilities []string
		enabled      bool
	}
	connections := map[string]connectionRow{}
	connRows, err := tx.Query(ctx, `SELECT provider_id, capabilities, enabled
		FROM eoi_core.provider_connection WHERE tenant_id=$1 ORDER BY provider_id`, tenantID)
	if err != nil {
		return nil, err
	}
	for connRows.Next() {
		var id string
		var capsRaw []byte
		var conn connectionRow
		if err := connRows.Scan(&id, &capsRaw, &conn.enabled); err != nil {
			connRows.Close()
			return nil, err
		}
		if err := json.Unmarshal(capsRaw, &conn.capabilities); err != nil {
			connRows.Close()
			return nil, fmt.Errorf("provider connection %s capabilities: %w", id, err)
		}
		connections[id] = conn
	}
	connRows.Close()
	if err := connRows.Err(); err != nil {
		return nil, err
	}

	offers := []operating.CapabilityOffer{}
	seen := map[string]bool{}
	add := func(id string, row catalogRow, enabled bool) {
		if !enabled {
			return
		}
		for _, capability := range row.capabilities {
			key := id + "\x00" + capability
			if seen[key] {
				continue
			}
			seen[key] = true
			offers = append(offers, operating.CapabilityOffer{
				Capability: capability, ProviderID: id, ProviderKind: row.kind,
				Quality: row.quality, CostPerCall: int64(row.cost), Risk: row.risk, Enabled: true,
			})
		}
	}
	for _, id := range order {
		row := catalog[id]
		// An "http" catalog row without a connection is not dispatchable;
		// keeping it out of offers prevents a plan from selecting a provider
		// that enqueue can never reach.
		if row.kind == "http" {
			if _, ok := connections[id]; !ok {
				continue
			}
		}
		enabled := row.enabled
		if conn, ok := connections[id]; ok {
			enabled = conn.enabled
		}
		add(id, row, enabled)
	}
	for id, conn := range connections {
		if _, ok := catalog[id]; ok {
			continue
		}
		add(id, catalogRow{kind: "software", capabilities: conn.capabilities, quality: 80}, conn.enabled)
	}
	sort.Slice(offers, func(i, j int) bool {
		if offers[i].Capability != offers[j].Capability {
			return offers[i].Capability < offers[j].Capability
		}
		return offers[i].ProviderID < offers[j].ProviderID
	})
	return offers, nil
}

// CreateOperatingPlanFromObjective is the target-driven path: it loads the
// available provider offers, derives one activity with a task graph, then
// persists the objective, tasks and measurable outcome atomically.
func (s *Service) CreateOperatingPlanFromObjective(ctx context.Context, tenantID string, obj operating.Objective) (*operating.Plan, error) {
	if err := s.EnsureTenant(ctx, tenantID, ""); err != nil {
		return nil, err
	}
	obj.TenantID = tenantID
	_ = s.LoadActive(ctx, tenantID)
	var blueprint *operating.ModelBlueprint
	var compiledPkg kernel.Package
	if compiled, ok := s.ActiveModel(tenantID); ok && compiled != nil {
		compiledPkg = compiled.Package
		// The EOM is the enterprise's declared operating model. When it can
		// express this objective, it is the source of the plan's activities,
		// ownership and sequencing; the package's goal/activity lists are the
		// fallback for models that do not carry an EOM.
		if eomBlueprint, derivation := eomBlueprintFor(compiled.Package, obj); eomBlueprint != nil {
			blueprint = eomBlueprint
			obj.EOMID = compiled.Package.EOM.ID
			obj.ModelVersion = compiled.Package.Version
			obj.Derivation = derivation
		} else {
			blueprint = operatingBlueprintFromPackage(compiled.Package)
			obj.ModelVersion = compiled.Package.Version
			obj.Derivation = "package:goals+activities"
		}
	}
	var offers []operating.CapabilityOffer
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var err error
		offers, err = s.loadCapabilityOffersTx(ctx, tx, tenantID)
		return err
	})
	if err != nil {
		return nil, err
	}
	plan, err := operating.NewPlanner().PlanFromObjectiveWithBlueprint(obj, blueprint, offers)
	if err != nil {
		return nil, err
	}
	plan.Objective.TenantID = tenantID
	// Ownership is an EOM fact (operating_structure Provides capability), so it
	// overrides the inferred owner before anything is persisted.
	if len(plan.Activities) > 0 {
		withEOMOwners(compiledPkg, plan.Activities, obj.Owner)
		plan.Activity = plan.Activities[0]
	}
	guardrails, _ := json.Marshal(plan.Objective.Guardrails)
	needs, _ := json.Marshal(plan.Objective.Needs)
	outGuardrails, _ := json.Marshal(plan.Outcome.Guardrails)
	attribution, _ := json.Marshal(plan.Outcome.Attribution)
	err = TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.operating_goal
			(tenant_id, goal_id, name, owner, capability, metric, target, status)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
			ON CONFLICT (tenant_id, goal_id) DO UPDATE SET name=EXCLUDED.name, owner=EXCLUDED.owner,
			capability=EXCLUDED.capability, metric=EXCLUDED.metric, target=EXCLUDED.target,
			status=EXCLUDED.status, updated_at=now()`,
			tenantID, plan.Goal.ID, plan.Goal.Name, plan.Goal.Owner,
			firstCapability(plan.Objective.Needs), plan.Goal.Metric, plan.Goal.Target, plan.Goal.Status); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.operating_objective
			(tenant_id, objective_id, name, owner, metric, target, direction, guardrails, needs, max_parallel, status, eom_id, model_version, derivation)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8::jsonb,$9::jsonb,$10,$11,$12,$13,$14)
			ON CONFLICT (tenant_id, objective_id) DO UPDATE SET name=EXCLUDED.name, owner=EXCLUDED.owner,
			metric=EXCLUDED.metric, target=EXCLUDED.target, direction=EXCLUDED.direction,
			guardrails=EXCLUDED.guardrails, needs=EXCLUDED.needs, max_parallel=EXCLUDED.max_parallel,
			status=EXCLUDED.status, eom_id=EXCLUDED.eom_id, model_version=EXCLUDED.model_version,
			derivation=EXCLUDED.derivation, updated_at=now()`,
			tenantID, plan.Objective.ID, plan.Objective.Name, plan.Objective.Owner,
			plan.Objective.Metric, plan.Objective.Target, plan.Objective.Direction,
			guardrails, needs, plan.Objective.MaxParallel, plan.Objective.Status,
			plan.Objective.EOMID, plan.Objective.ModelVersion, plan.Objective.Derivation); err != nil {
			return err
		}
		activities := plan.Activities
		if len(activities) == 0 {
			activities = []operating.Activity{plan.Activity}
		}
		for _, activity := range activities {
			if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.operating_activity
				(tenant_id, activity_id, goal_id, status) VALUES ($1,$2,$3,$4)
				ON CONFLICT (tenant_id, activity_id) DO UPDATE SET status=EXCLUDED.status, updated_at=now()`,
				tenantID, activity.ID, activity.GoalID, activity.Status); err != nil {
				return err
			}
			for _, task := range activity.Tasks {
				deps, _ := json.Marshal(task.DependsOn)
				if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.operating_task
					(tenant_id, task_id, activity_id, name, owner, capability, depends_on, status, priority, risk, max_attempts)
					VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb,$8,$9,$10,$11)
					ON CONFLICT (tenant_id, task_id) DO UPDATE SET name=EXCLUDED.name, owner=EXCLUDED.owner,
					capability=EXCLUDED.capability, depends_on=EXCLUDED.depends_on, priority=EXCLUDED.priority,
					risk=EXCLUDED.risk, max_attempts=EXCLUDED.max_attempts, updated_at=now()`,
					tenantID, task.ID, task.ActivityID, task.Name, task.Owner, task.Capability,
					deps, task.Status, task.Priority, task.Risk, task.MaxAttempts); err != nil {
					return err
				}
			}
		}
		_, err = tx.Exec(ctx, `INSERT INTO eoi_core.operating_outcome
			(tenant_id, activity_id, total, completed, failed, blocked, goal_met, metric, target, actual, variance, direction, guardrails, attribution, evaluated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13::jsonb,$14::jsonb,$15)
			ON CONFLICT (tenant_id, activity_id) DO UPDATE SET total=EXCLUDED.total, completed=EXCLUDED.completed,
			failed=EXCLUDED.failed, blocked=EXCLUDED.blocked, goal_met=EXCLUDED.goal_met,
			metric=EXCLUDED.metric, target=EXCLUDED.target, actual=EXCLUDED.actual, variance=EXCLUDED.variance,
			direction=EXCLUDED.direction, guardrails=EXCLUDED.guardrails, attribution=EXCLUDED.attribution,
			evaluated_at=EXCLUDED.evaluated_at, updated_at=now()`,
			tenantID, plan.Activity.ID, plan.Outcome.Total, plan.Outcome.Completed,
			plan.Outcome.Failed, plan.Outcome.Blocked, plan.Outcome.GoalMet,
			plan.Outcome.Metric, plan.Outcome.Target, plan.Outcome.Actual, plan.Outcome.Variance,
			plan.Outcome.Direction, outGuardrails, attribution, plan.Outcome.EvaluatedAt)
		if err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return plan, nil
}

func (s *Service) SetOperatingActual(ctx context.Context, tenantID, activityID string, actual float64) (*operating.Outcome, error) {
	var out operating.Outcome
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var obj operating.Objective
		var guardrailsRaw []byte
		err := tx.QueryRow(ctx, `SELECT o.objective_id, o.name, o.owner, o.metric, o.target, o.direction, o.guardrails
			FROM eoi_core.operating_objective o
			JOIN eoi_core.operating_activity a ON a.tenant_id=o.tenant_id AND a.goal_id=o.objective_id
			WHERE o.tenant_id=$1 AND a.activity_id=$2`, tenantID, activityID).
			Scan(&obj.ID, &obj.Name, &obj.Owner, &obj.Metric, &obj.Target, &obj.Direction, &guardrailsRaw)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("objective for activity %s not found", activityID)
		}
		if err != nil {
			return err
		}
		obj.TenantID = tenantID
		if err := json.Unmarshal(guardrailsRaw, &obj.Guardrails); err != nil {
			return err
		}
		act := &operating.Activity{ID: activityID}
		rows, err := tx.Query(ctx, `SELECT task_id, capability, status FROM eoi_core.operating_task WHERE tenant_id=$1 AND activity_id=$2 ORDER BY task_id`, tenantID, activityID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var task operating.Task
			if err := rows.Scan(&task.ID, &task.Capability, &task.Status); err != nil {
				rows.Close()
				return err
			}
			act.Tasks = append(act.Tasks, task)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		out = operating.EvaluateObjective(&obj, actual, act)
		gRaw, _ := json.Marshal(out.Guardrails)
		aRaw, _ := json.Marshal(out.Attribution)
		_, err = tx.Exec(ctx, `INSERT INTO eoi_core.operating_outcome
			(tenant_id, activity_id, total, completed, failed, blocked, goal_met, metric, target, actual, variance, direction, guardrails, attribution, evaluated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13::jsonb,$14::jsonb,$15)
			ON CONFLICT (tenant_id, activity_id) DO UPDATE SET total=EXCLUDED.total, completed=EXCLUDED.completed,
			failed=EXCLUDED.failed, blocked=EXCLUDED.blocked, goal_met=EXCLUDED.goal_met,
			metric=EXCLUDED.metric, target=EXCLUDED.target, actual=EXCLUDED.actual, variance=EXCLUDED.variance,
			direction=EXCLUDED.direction, guardrails=EXCLUDED.guardrails, attribution=EXCLUDED.attribution,
			evaluated_at=EXCLUDED.evaluated_at, updated_at=now()`,
			tenantID, activityID, out.Total, out.Completed, out.Failed, out.Blocked, out.GoalMet,
			out.Metric, out.Target, out.Actual, out.Variance, out.Direction, gRaw, aRaw, out.EvaluatedAt)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *Service) ListOperatingObjectives(ctx context.Context, tenantID string) ([]operating.Objective, error) {
	out := []operating.Objective{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT objective_id, name, owner, metric, target, direction, guardrails, needs, max_parallel, status
			FROM eoi_core.operating_objective WHERE tenant_id=$1 ORDER BY created_at DESC`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var obj operating.Objective
			var gRaw, nRaw []byte
			if err := rows.Scan(&obj.ID, &obj.Name, &obj.Owner, &obj.Metric, &obj.Target,
				&obj.Direction, &gRaw, &nRaw, &obj.MaxParallel, &obj.Status); err != nil {
				return err
			}
			obj.TenantID = tenantID
			_ = json.Unmarshal(gRaw, &obj.Guardrails)
			_ = json.Unmarshal(nRaw, &obj.Needs)
			out = append(out, obj)
		}
		return rows.Err()
	})
	return out, err
}

func firstCapability(needs []operating.CapabilityNeed) string {
	if len(needs) == 0 {
		return ""
	}
	return needs[0].Capability
}
