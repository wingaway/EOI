package pg

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"eoi/internal/capability"
)

// SaveCapabilityBindings records the dated provider choice for each capability.
// It is idempotent: a new selection replaces the previous row so the expiry and
// reason remain auditable at the current point in time.
func (s *Service) SaveCapabilityBindings(ctx context.Context, tenantID string, bindings []capability.Binding) error {
	if tenantID == "" {
		return fmt.Errorf("%w: tenant is required", capability.ErrInvalid)
	}
	return TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		for _, b := range bindings {
			if b.Capability == "" || b.Selected == nil {
				continue
			}
			providersRaw, err := json.Marshal(b.Providers)
			if err != nil {
				return err
			}
			selectedRaw, err := json.Marshal(b.Selected)
			if err != nil {
				return err
			}
			selectedAt := b.SelectedAt
			if selectedAt.IsZero() {
				selectedAt = time.Now().UTC()
			}
			expiresAt := b.ExpiresAt
			if expiresAt.IsZero() {
				expiresAt = selectedAt.Add(24 * time.Hour)
			}
			if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.capability_binding
				(tenant_id, capability_id, providers, selected, reason, contract_version, score, selected_at, expires_at)
				VALUES ($1,$2,$3::jsonb,$4::jsonb,$5,$6,$7,$8,$9)
				ON CONFLICT (tenant_id, capability_id) DO UPDATE SET
					providers=EXCLUDED.providers, selected=EXCLUDED.selected, reason=EXCLUDED.reason,
					contract_version=EXCLUDED.contract_version, score=EXCLUDED.score,
					selected_at=EXCLUDED.selected_at, expires_at=EXCLUDED.expires_at`,
				tenantID, b.Capability, providersRaw, selectedRaw, b.Reason, b.ContractVersion, b.Score, selectedAt, expiresAt); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) ListCapabilityBindings(ctx context.Context, tenantID string) ([]capability.Binding, error) {
	out := []capability.Binding{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT capability_id, providers, selected, reason, contract_version, score, selected_at, expires_at
			FROM eoi_core.capability_binding WHERE tenant_id=$1 ORDER BY capability_id`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var providersRaw, selectedRaw []byte
			var binding capability.Binding
			if err := rows.Scan(&binding.Capability, &providersRaw, &selectedRaw, &binding.Reason,
				&binding.ContractVersion, &binding.Score, &binding.SelectedAt, &binding.ExpiresAt); err != nil {
				return err
			}
			var selected capability.Manifest
			if err := json.Unmarshal(selectedRaw, &selected); err != nil {
				return err
			}
			if err := json.Unmarshal(providersRaw, &binding.Providers); err != nil {
				return err
			}
			binding.Selected = &selected
			out = append(out, binding)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
