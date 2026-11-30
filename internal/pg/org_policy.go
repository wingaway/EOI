package pg

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"eoi/internal/eep"
	"eoi/internal/organization"
)

func (s *Service) PutOrganizationPolicy(ctx context.Context, tenantID string, p organization.Policy) (*organization.Policy, error) {
	if strings.TrimSpace(tenantID) == "" || strings.TrimSpace(p.NodeID) == "" {
		return nil, fmt.Errorf("tenant and node_id are required")
	}
	p.TenantID = tenantID
	p.UpdatedAt = time.Now().UTC()
	allowed, _ := json.Marshal(p.AllowedCapabilities)
	denied, _ := json.Marshal(p.DeniedPermissions)
	classes, _ := json.Marshal(p.AllowedDataClasses)
	environments, _ := json.Marshal(p.Environments)
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM eoi_core.organization_node
			WHERE tenant_id=$1 AND node_id=$2)`, tenantID, p.NodeID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("%w: organization node %s", organization.ErrNode, p.NodeID)
		}
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.organization_policy
			(tenant_id, node_id, allowed_capabilities, denied_permissions, max_concurrent_sessions,
			 max_daily_calls, max_amount_cents, allowed_data_classes, environments, updated_at)
			VALUES ($1,$2,$3::jsonb,$4::jsonb,$5,$6,$7,$8::jsonb,$9::jsonb,$10)
			ON CONFLICT (tenant_id, node_id) DO UPDATE SET
				allowed_capabilities=EXCLUDED.allowed_capabilities,
				denied_permissions=EXCLUDED.denied_permissions,
				max_concurrent_sessions=EXCLUDED.max_concurrent_sessions,
				max_daily_calls=EXCLUDED.max_daily_calls,
				max_amount_cents=EXCLUDED.max_amount_cents,
				allowed_data_classes=EXCLUDED.allowed_data_classes,
				environments=EXCLUDED.environments,
				updated_at=EXCLUDED.updated_at`,
			tenantID, p.NodeID, allowed, denied, p.MaxConcurrentSessions, p.MaxDailyCalls,
			p.MaxAmountCents, classes, environments, p.UpdatedAt)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Service) ListOrganizationPolicies(ctx context.Context, tenantID string) ([]organization.Policy, error) {
	out := []organization.Policy{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT node_id, allowed_capabilities, denied_permissions,
			max_concurrent_sessions, max_daily_calls, max_amount_cents, allowed_data_classes, environments, updated_at
			FROM eoi_core.organization_policy WHERE tenant_id=$1 ORDER BY node_id`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var p organization.Policy
			var allowed, denied, classes, environments []byte
			if err := rows.Scan(&p.NodeID, &allowed, &denied, &p.MaxConcurrentSessions,
				&p.MaxDailyCalls, &p.MaxAmountCents, &classes, &environments, &p.UpdatedAt); err != nil {
				return err
			}
			_ = json.Unmarshal(allowed, &p.AllowedCapabilities)
			_ = json.Unmarshal(denied, &p.DeniedPermissions)
			_ = json.Unmarshal(classes, &p.AllowedDataClasses)
			_ = json.Unmarshal(environments, &p.Environments)
			p.TenantID = tenantID
			out = append(out, p)
		}
		return rows.Err()
	})
	return out, err
}

func checkOrganizationPolicyTx(ctx context.Context, tx pgx.Tx, req eep.Request, permission, environment string, amountCents int64) error {
	if strings.TrimSpace(req.OrgNodeID) == "" {
		return nil
	}
	var p organization.Policy
	var allowed, denied, classes, environments []byte
	err := tx.QueryRow(ctx, `SELECT node_id, allowed_capabilities, denied_permissions, max_concurrent_sessions,
		max_daily_calls, max_amount_cents, allowed_data_classes, environments FROM eoi_core.organization_policy
		WHERE tenant_id=$1 AND node_id=$2`, req.TenantID, req.OrgNodeID).
		Scan(&p.NodeID, &allowed, &denied, &p.MaxConcurrentSessions, &p.MaxDailyCalls,
			&p.MaxAmountCents, &classes, &environments)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	_ = json.Unmarshal(allowed, &p.AllowedCapabilities)
	_ = json.Unmarshal(denied, &p.DeniedPermissions)
	_ = json.Unmarshal(classes, &p.AllowedDataClasses)
	_ = json.Unmarshal(environments, &p.Environments)
	if len(p.AllowedCapabilities) > 0 && !contains(p.AllowedCapabilities, req.Capability) {
		return fmt.Errorf("%w: capability %s is not allowed at node %s", eep.ErrPolicy, req.Capability, p.NodeID)
	}
	if contains(p.DeniedPermissions, permission) {
		return fmt.Errorf("%w: permission %s is denied at node %s", eep.ErrPolicy, permission, p.NodeID)
	}
	if len(p.Environments) > 0 && !contains(p.Environments, environment) {
		return fmt.Errorf("%w: environment %s is not allowed at node %s", eep.ErrPolicy, environment, p.NodeID)
	}
	for _, class := range req.DataClasses {
		if len(p.AllowedDataClasses) > 0 && !contains(p.AllowedDataClasses, class) {
			return fmt.Errorf("%w: data class %s is not allowed at node %s", eep.ErrPolicy, class, p.NodeID)
		}
	}
	if p.MaxAmountCents > 0 && amountCents > p.MaxAmountCents {
		return fmt.Errorf("%w: amount %d exceeds node max_amount_cents %d", eep.ErrPolicy, amountCents, p.MaxAmountCents)
	}
	if p.MaxDailyCalls > 0 {
		var count int
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM eoi_core.eep_session
			WHERE tenant_id=$1 AND (request_payload->>'OrgNodeID')=$2
			  AND created_at >= date_trunc('day', now())`, req.TenantID, req.OrgNodeID).Scan(&count); err != nil {
			return err
		}
		if count >= p.MaxDailyCalls {
			return fmt.Errorf("%w: node %s daily call quota %d exhausted", eep.ErrPolicy, p.NodeID, p.MaxDailyCalls)
		}
	}
	if p.MaxConcurrentSessions > 0 {
		var count int
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM eoi_core.eep_session
			WHERE tenant_id=$1 AND (request_payload->>'OrgNodeID')=$2
			  AND status IN ('requested','authorized','running','waiting','suspended')`,
			req.TenantID, req.OrgNodeID).Scan(&count); err != nil {
			return err
		}
		if count >= p.MaxConcurrentSessions {
			return fmt.Errorf("%w: node %s concurrent session quota %d exhausted", eep.ErrPolicy, p.NodeID, p.MaxConcurrentSessions)
		}
	}
	return nil
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
