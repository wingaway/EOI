package pg

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"eoi/internal/model"
	"eoi/internal/operating"
	"eoi/internal/runtime"
	"eoi/internal/verify"
)

func (s *Service) DecideModelChangeProposal(ctx context.Context, tenantID, proposalID, decision, actor string, details map[string]any) (*operating.ModelChangeProposal, error) {
	if decision != "approved" && decision != "rejected" {
		return nil, fmt.Errorf("%w: decision must be approved or rejected", operating.ErrInvalid)
	}
	if actor == "" {
		return nil, fmt.Errorf("%w: decided_by is required", operating.ErrInvalid)
	}
	if details == nil {
		details = map[string]any{}
	}
	rawDetails, _ := json.Marshal(details)
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE eoi_core.model_change_proposal
			SET decision=$3, status=$3, decided_by=$4, decided_at=now(), details=COALESCE(details, '{}'::jsonb) || $5::jsonb
			WHERE tenant_id=$1 AND proposal_id=$2 AND decision='proposed'`,
			tenantID, proposalID, decision, actor, string(rawDetails))
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("%w: proposal %s is not open for decision", runtime.ErrTransition, proposalID)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.ModelChangeProposal(ctx, tenantID, proposalID)
}

func (s *Service) ModelChangeProposal(ctx context.Context, tenantID, proposalID string) (*operating.ModelChangeProposal, error) {
	var out *operating.ModelChangeProposal
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var p operating.ModelChangeProposal
		var decidedAt pgtype.Timestamptz
		var details []byte
		err := tx.QueryRow(ctx, `SELECT proposal_id, objective_id, goal_id, metric_id, actual, target, variance,
			status, recommendation, decision, decided_by, decided_at, applied_version, details, created_at
			FROM eoi_core.model_change_proposal WHERE tenant_id=$1 AND proposal_id=$2`, tenantID, proposalID).
			Scan(&p.ID, &p.ObjectiveID, &p.GoalID, &p.Metric, &p.Actual, &p.Target, &p.Variance,
				&p.Status, &p.Recommendation, &p.Decision, &p.DecidedBy, &decidedAt, &p.AppliedVersion,
				&details, &p.CreatedAt)
		if err != nil {
			return err
		}
		if decidedAt.Valid {
			p.DecidedAt = decidedAt.Time
		}
		_ = json.Unmarshal(details, &p.Details)
		p.TenantID = tenantID
		out = &p
		return nil
	})
	return out, err
}

func (s *Service) ApplyModelChangeProposal(ctx context.Context, tenantID, proposalID, actor string, patch map[string]any) (*operating.ModelChangeProposal, error) {
	var out *operating.ModelChangeProposal
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var p operating.ModelChangeProposal
		var decidedAt pgtype.Timestamptz
		var details []byte
		err := tx.QueryRow(ctx, `SELECT proposal_id, objective_id, goal_id, metric_id, actual, target, variance,
			status, recommendation, decision, decided_by, decided_at, applied_version, details, created_at
			FROM eoi_core.model_change_proposal WHERE tenant_id=$1 AND proposal_id=$2 FOR UPDATE`,
			tenantID, proposalID).
			Scan(&p.ID, &p.ObjectiveID, &p.GoalID, &p.Metric, &p.Actual, &p.Target, &p.Variance,
				&p.Status, &p.Recommendation, &p.Decision, &p.DecidedBy, &decidedAt, &p.AppliedVersion,
				&details, &p.CreatedAt)
		if err != nil {
			return err
		}
		if p.Decision != "approved" {
			return fmt.Errorf("%w: proposal %s is not approved", runtime.ErrValidation, proposalID)
		}
		if p.Status == "applied" {
			return fmt.Errorf("%w: proposal %s is already applied", runtime.ErrTransition, proposalID)
		}
		var currentTarget float64
		if err := tx.QueryRow(ctx, `SELECT target FROM eoi_core.operating_objective
			WHERE tenant_id=$1 AND objective_id=$2 FOR UPDATE`, tenantID, p.ObjectiveID).Scan(&currentTarget); err != nil {
			return err
		}
		detailsMap := map[string]any{}
		_ = json.Unmarshal(details, &detailsMap)
		// The approved proposal, not the apply caller, is the source of the
		// change. Reject a caller that tries to substitute a different patch.
		if _, hasChangeSet := patch["change_set"]; hasChangeSet {
			if _, hasProof := patch["proof"]; !hasProof {
				return fmt.Errorf("%w: a change_set requires its proof report", operating.ErrInvalid)
			}
		}
		storedPatch, hasStoredPatch := detailsMap["patch"].(map[string]any)
		if hasStoredPatch {
			if len(patch) > 0 {
				callerRaw, _ := json.Marshal(patch)
				storedRaw, _ := json.Marshal(storedPatch)
				var callerNorm, storedNorm any
				_ = json.Unmarshal(callerRaw, &callerNorm)
				_ = json.Unmarshal(storedRaw, &storedNorm)
				if !reflect.DeepEqual(callerNorm, storedNorm) {
					return fmt.Errorf("%w: apply patch differs from the approved proposal", operating.ErrInvalid)
				}
			}
			patch = storedPatch
		} else if len(patch) > 0 {
			return fmt.Errorf("%w: proposal has no approved patch", operating.ErrInvalid)
		}
		var changeSet *model.ChangeSet
		if raw, ok := patch["change_set"]; ok {
			encoded, err := json.Marshal(raw)
			if err != nil {
				return fmt.Errorf("%w: change_set is invalid: %v", operating.ErrInvalid, err)
			}
			var parsed model.ChangeSet
			if err := json.Unmarshal(encoded, &parsed); err != nil {
				return fmt.Errorf("%w: change_set is invalid: %v", operating.ErrInvalid, err)
			}
			changeSet = &parsed
		}
		var proof *verify.ProofReport
		if raw, ok := patch["proof"]; ok {
			encoded, err := json.Marshal(raw)
			if err != nil {
				return fmt.Errorf("%w: proof is invalid: %v", operating.ErrInvalid, err)
			}
			var parsed verify.ProofReport
			if err := json.Unmarshal(encoded, &parsed); err != nil {
				return fmt.Errorf("%w: proof is invalid: %v", operating.ErrInvalid, err)
			}
			proof = &parsed
		}
		if changeSet != nil && proof == nil {
			return fmt.Errorf("%w: a change_set requires its proof report", operating.ErrInvalid)
		}
		if changeSet == nil && proof != nil {
			return fmt.Errorf("%w: a proof report is only valid with a change_set", operating.ErrInvalid)
		}
		newTarget := currentTarget
		if changeSet == nil {
			if raw, ok := patch["target"]; ok {
				value, ok := numericValue(raw)
				if !ok {
					return fmt.Errorf("%w: patch target must be numeric", operating.ErrInvalid)
				}
				newTarget = value
			} else if p.Recommendation == "review_target" || p.Recommendation == "review_target_and_guardrails" {
				newTarget = p.Actual
			}
			if _, err := tx.Exec(ctx, `UPDATE eoi_core.operating_objective SET target=$3, updated_at=now()
				WHERE tenant_id=$1 AND objective_id=$2`, tenantID, p.ObjectiveID, newTarget); err != nil {
				return err
			}
		}
		merged := detailsMap
		for key, value := range patch {
			merged[key] = value
		}
		merged["previous_target"] = currentTarget
		merged["applied_target"] = newTarget
		merged["objective_id"] = p.ObjectiveID
		merged["applied_by"] = actor
		merged["applied_at"] = time.Now().UTC().Format(time.RFC3339)
		if changeSet != nil {
			merged["change_set_id"] = changeSet.ID
			merged["change_set"] = changeSet
			if proof != nil {
				merged["proof_digest"] = proof.Digest
				merged["proof_strict"] = proof.Strict
			}
		}
		// A change to the enterprise's target or model is a change to its
		// operating model, so it must leave a real release artifact rather than
		// only an objective edit.
		releaseVersion, err := s.deriveModelReleaseTx(ctx, tx, tenantID, p.ID, p.Metric, newTarget, changeSet, proof, actor)
		if err != nil {
			return err
		}
		merged["model_release_version"] = releaseVersion
		version := fmt.Sprintf("objective:%s:%d", p.ObjectiveID, time.Now().UTC().UnixNano())
		merged["applied_version"] = version
		mergedRaw, _ := json.Marshal(merged)
		draft := map[string]any{
			"kind": "objective_target_change", "proposal_id": p.ID, "objective_id": p.ObjectiveID,
			"metric": p.Metric, "previous_target": currentTarget, "target": newTarget,
			"version": version, "details": merged,
		}
		draftRaw, _ := json.Marshal(draft)
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.model_draft
			(tenant_id, draft_id, package_json, status, created_at, updated_at)
			VALUES ($1,$2,$3::jsonb,'applied',now(),now())
			ON CONFLICT (tenant_id, draft_id) DO UPDATE SET package_json=EXCLUDED.package_json,
				status='applied', updated_at=now()`, tenantID, "draft:"+p.ID, string(draftRaw)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.model_change_proposal SET
			status='applied', applied_version=$3, details=$4::jsonb WHERE tenant_id=$1 AND proposal_id=$2`,
			tenantID, p.ID, version, string(mergedRaw)); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out, err = s.ModelChangeProposal(ctx, tenantID, proposalID)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) RollbackModelChangeProposal(ctx context.Context, tenantID, proposalID, actor string) (*operating.ModelChangeProposal, error) {
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var status, decision string
		var details []byte
		err := tx.QueryRow(ctx, `SELECT status, decision, details FROM eoi_core.model_change_proposal
			WHERE tenant_id=$1 AND proposal_id=$2 FOR UPDATE`, tenantID, proposalID).Scan(&status, &decision, &details)
		if err != nil {
			return err
		}
		if status != "applied" {
			return fmt.Errorf("%w: proposal %s is not applied", runtime.ErrTransition, proposalID)
		}
		var merged map[string]any
		if err := json.Unmarshal(details, &merged); err != nil {
			return err
		}
		previous, ok := numericValue(merged["previous_target"])
		if !ok {
			return fmt.Errorf("%w: proposal %s has no previous target", operating.ErrInvalid, proposalID)
		}
		objectiveID, _ := merged["objective_id"].(string)
		if objectiveID == "" {
			if err := tx.QueryRow(ctx, `SELECT objective_id FROM eoi_core.model_change_proposal
				WHERE tenant_id=$1 AND proposal_id=$2`, tenantID, proposalID).Scan(&objectiveID); err != nil {
				return err
			}
		}
		if objectiveID == "" {
			return fmt.Errorf("%w: proposal has no objective", operating.ErrInvalid)
		}
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.operating_objective SET target=$3, updated_at=now()
			WHERE tenant_id=$1 AND objective_id=$2`, tenantID, objectiveID, previous); err != nil {
			return err
		}
		merged["rolled_back_by"] = actor
		merged["rolled_back_at"] = time.Now().UTC().Format(time.RFC3339)
		merged["rolled_back_to"] = previous
		raw, _ := json.Marshal(merged)
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.model_draft SET status='rolled_back', updated_at=now()
			WHERE tenant_id=$1 AND draft_id=$2`, tenantID, "draft:"+proposalID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE eoi_core.model_change_proposal SET status='rolled_back',
			decision='rolled_back', details=$3::jsonb WHERE tenant_id=$1 AND proposal_id=$2`,
			tenantID, proposalID, string(raw))
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.ModelChangeProposal(ctx, tenantID, proposalID)
}

// helper for callers that need to validate a patch target without float64
func patchFloat(value any) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case json.Number:
		f, err := v.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(v, 64)
		return f, err == nil
	}
	return 0, false
}
