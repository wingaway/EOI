package pg

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"eoi/internal/operating"
)

func (s *Service) PutOperatingFact(ctx context.Context, tenantID string, fact operating.Fact) (*operating.Fact, error) {
	tenantID = strings.TrimSpace(tenantID)
	if tenantID == "" || fact.Metric == "" {
		return nil, fmt.Errorf("%w: tenant and metric are required", operating.ErrObjectiveInvalid)
	}
	if fact.ID == "" {
		fact.ID = fmt.Sprintf("fact:%d", time.Now().UTC().UnixNano())
	}
	if fact.RecordedAt.IsZero() {
		fact.RecordedAt = time.Now().UTC()
	}
	fact.TenantID = tenantID
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.operating_fact
			(tenant_id, fact_id, metric_id, value, unit, source, evidence, recorded_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
			tenantID, fact.ID, fact.Metric, fact.Value, fact.Unit, fact.Source, fact.Evidence, fact.RecordedAt)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &fact, nil
}

func (s *Service) ListOperatingFacts(ctx context.Context, tenantID, metric string) ([]operating.Fact, error) {
	out := []operating.Fact{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		query := `SELECT fact_id, metric_id, value, unit, source, evidence, recorded_at
			FROM eoi_core.operating_fact WHERE tenant_id=$1`
		args := []any{tenantID}
		if metric != "" {
			query += ` AND metric_id=$2`
			args = append(args, metric)
		}
		query += ` ORDER BY recorded_at DESC, created_at DESC LIMIT 200`
		rows, err := tx.Query(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var fact operating.Fact
			if err := rows.Scan(&fact.ID, &fact.Metric, &fact.Value, &fact.Unit, &fact.Source, &fact.Evidence, &fact.RecordedAt); err != nil {
				return err
			}
			fact.TenantID = tenantID
			out = append(out, fact)
		}
		return rows.Err()
	})
	return out, err
}

// RecomputeOperatingOutcome replaces a manually typed actual with the latest
// observed business fact for the objective's metric.
func (s *Service) RecomputeOperatingOutcome(ctx context.Context, tenantID, activityID string) (*operating.Outcome, error) {
	var out *operating.Outcome
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var obj operating.Objective
		var goalID string
		var guardrailsRaw []byte
		err := tx.QueryRow(ctx, `SELECT o.objective_id, o.name, o.owner, o.metric, o.target, o.direction,
			o.guardrails, a.goal_id
			FROM eoi_core.operating_objective o
			JOIN eoi_core.operating_activity a ON a.tenant_id=o.tenant_id AND a.goal_id=o.objective_id
			WHERE o.tenant_id=$1 AND a.activity_id=$2`, tenantID, activityID).
			Scan(&obj.ID, &obj.Name, &obj.Owner, &obj.Metric, &obj.Target, &obj.Direction, &guardrailsRaw, &goalID)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("objective for activity %s not found", activityID)
		}
		if err != nil {
			return err
		}
		obj.TenantID = tenantID
		_ = json.Unmarshal(guardrailsRaw, &obj.Guardrails)
		var actual float64
		err = tx.QueryRow(ctx, `SELECT value FROM eoi_core.operating_fact
			WHERE tenant_id=$1 AND metric_id=$2 ORDER BY recorded_at DESC, created_at DESC LIMIT 1`,
			tenantID, obj.Metric).Scan(&actual)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("no operating fact for metric %s", obj.Metric)
		}
		if err != nil {
			return err
		}
		act := &operating.Activity{ID: activityID, GoalID: goalID}
		rows, err := tx.Query(ctx, `SELECT task_id, capability, status FROM eoi_core.operating_task
			WHERE tenant_id=$1 AND activity_id=$2 ORDER BY task_id`, tenantID, activityID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var task operating.Task
			if err := rows.Scan(&task.ID, &task.Capability, &task.Status); err != nil {
				return err
			}
			act.Tasks = append(act.Tasks, task)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		computed := operating.EvaluateObjective(&obj, actual, act)
		gRaw, _ := json.Marshal(computed.Guardrails)
		aRaw, _ := json.Marshal(computed.Attribution)
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.operating_outcome
			(tenant_id, activity_id, total, completed, failed, blocked, goal_met, metric, target, actual, variance, direction, guardrails, attribution, evaluated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13::jsonb,$14::jsonb,$15)
			ON CONFLICT (tenant_id, activity_id) DO UPDATE SET total=EXCLUDED.total, completed=EXCLUDED.completed,
			failed=EXCLUDED.failed, blocked=EXCLUDED.blocked, goal_met=EXCLUDED.goal_met, metric=EXCLUDED.metric,
			target=EXCLUDED.target, actual=EXCLUDED.actual, variance=EXCLUDED.variance, direction=EXCLUDED.direction,
			guardrails=EXCLUDED.guardrails, attribution=EXCLUDED.attribution, evaluated_at=EXCLUDED.evaluated_at,
			updated_at=now()`,
			tenantID, activityID, computed.Total, computed.Completed, computed.Failed, computed.Blocked,
			computed.GoalMet, computed.Metric, computed.Target, computed.Actual, computed.Variance,
			computed.Direction, gRaw, aRaw, computed.EvaluatedAt); err != nil {
			return err
		}
		out = &computed
		return nil
	})
	return out, err
}

func (s *Service) ProposeModelChangeFromOutcome(ctx context.Context, tenantID, activityID string) (*operating.ModelChangeProposal, error) {
	outcome, err := s.RecomputeOperatingOutcome(ctx, tenantID, activityID)
	if err != nil {
		return nil, err
	}
	var objectiveID, goalID string
	err = TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT o.objective_id, a.goal_id FROM eoi_core.operating_objective o
			JOIN eoi_core.operating_activity a ON a.tenant_id=o.tenant_id AND a.goal_id=o.objective_id
			WHERE o.tenant_id=$1 AND a.activity_id=$2`, tenantID, activityID).Scan(&objectiveID, &goalID)
	})
	if err != nil {
		return nil, err
	}
	recommendation := "review_target"
	if outcome.Variance < 0 {
		recommendation = "review_capability_capacity"
	}
	if outcome.Variance > 0 {
		recommendation = "review_target_and_guardrails"
	}
	for _, guardrail := range outcome.Guardrails {
		if !guardrail.Passed {
			recommendation = "review_guardrail"
			break
		}
	}
	details := map[string]any{}
	if recommendation == "review_target" || recommendation == "review_target_and_guardrails" {
		details["patch"] = map[string]any{"target": outcome.Actual}
	}
	proposal := &operating.ModelChangeProposal{
		ID:             fmt.Sprintf("proposal:%s:%d", objectiveID, time.Now().UTC().UnixNano()),
		TenantID:       tenantID,
		ObjectiveID:    objectiveID,
		GoalID:         goalID,
		Metric:         outcome.Metric,
		Actual:         outcome.Actual,
		Target:         outcome.Target,
		Variance:       outcome.Variance,
		Status:         "proposed",
		Recommendation: recommendation,
		CreatedAt:      time.Now().UTC(),
		Details:        details,
	}
	detailsRaw, _ := json.Marshal(details)
	err = TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.model_change_proposal
			(tenant_id, proposal_id, objective_id, goal_id, metric_id, actual, target, variance, status, recommendation, details, created_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11::jsonb,$12)`,
			tenantID, proposal.ID, proposal.ObjectiveID, proposal.GoalID, proposal.Metric,
			proposal.Actual, proposal.Target, proposal.Variance, proposal.Status,
			proposal.Recommendation, string(detailsRaw), proposal.CreatedAt)
		return err
	})
	if err != nil {
		return nil, err
	}
	return proposal, nil
}

func (s *Service) ListModelChangeProposals(ctx context.Context, tenantID string) ([]operating.ModelChangeProposal, error) {
	out := []operating.ModelChangeProposal{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT proposal_id, objective_id, goal_id, metric_id, actual, target,
			variance, status, recommendation, decision, decided_by, decided_at, applied_version, details, created_at
			FROM eoi_core.model_change_proposal WHERE tenant_id=$1 ORDER BY created_at DESC LIMIT 200`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var proposal operating.ModelChangeProposal
			var decidedAt pgtype.Timestamptz
			var details []byte
			if err := rows.Scan(&proposal.ID, &proposal.ObjectiveID, &proposal.GoalID, &proposal.Metric,
				&proposal.Actual, &proposal.Target, &proposal.Variance, &proposal.Status,
				&proposal.Recommendation, &proposal.Decision, &proposal.DecidedBy, &decidedAt,
				&proposal.AppliedVersion, &details, &proposal.CreatedAt); err != nil {
				return err
			}
			if decidedAt.Valid {
				proposal.DecidedAt = decidedAt.Time
			}
			_ = json.Unmarshal(details, &proposal.Details)
			proposal.TenantID = tenantID
			out = append(out, proposal)
		}
		return rows.Err()
	})
	return out, err
}
