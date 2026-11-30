package pg

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"eoi/internal/intelligence"
)

func (s *Service) SaveUnderstanding(ctx context.Context, u intelligence.Understanding) (*intelligence.Understanding, error) {
	if u.TenantID == "" || u.ID == "" {
		return nil, fmt.Errorf("tenant and understanding id are required")
	}
	raw, err := json.Marshal(u)
	if err != nil {
		return nil, err
	}
	err = TenantTx(ctx, s.pool, u.TenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.enterprise_understanding
			(tenant_id, understanding_id, subject, payload, created_at)
			VALUES ($1,$2,$3,$4::jsonb,$5)
			ON CONFLICT (tenant_id, understanding_id) DO UPDATE SET
				subject=EXCLUDED.subject, payload=EXCLUDED.payload`,
			u.TenantID, u.ID, u.Subject, string(raw), u.CreatedAt)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *Service) GetUnderstanding(ctx context.Context, tenantID, id string) (*intelligence.Understanding, error) {
	var out *intelligence.Understanding
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var raw []byte
		err := tx.QueryRow(ctx, `SELECT payload FROM eoi_core.enterprise_understanding
			WHERE tenant_id=$1 AND understanding_id=$2`, tenantID, id).Scan(&raw)
		if err != nil {
			return err
		}
		var u intelligence.Understanding
		if err := json.Unmarshal(raw, &u); err != nil {
			return err
		}
		u.TenantID = tenantID
		out = &u
		return nil
	})
	return out, err
}

func (s *Service) ListUnderstandings(ctx context.Context, tenantID string) ([]intelligence.Understanding, error) {
	out := []intelligence.Understanding{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT payload FROM eoi_core.enterprise_understanding
			WHERE tenant_id=$1 ORDER BY created_at DESC LIMIT 100`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			if err := rows.Scan(&raw); err != nil {
				return err
			}
			var u intelligence.Understanding
			if err := json.Unmarshal(raw, &u); err != nil {
				return err
			}
			u.TenantID = tenantID
			out = append(out, u)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) SaveModelDraft(ctx context.Context, d intelligence.ModelDraft) (*intelligence.ModelDraft, error) {
	if d.TenantID == "" || d.ID == "" {
		return nil, fmt.Errorf("tenant and draft id are required")
	}
	raw, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	err = TenantTx(ctx, s.pool, d.TenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.model_draft
			(tenant_id, draft_id, package_json, status, created_at, updated_at)
			VALUES ($1,$2,$3::jsonb,'draft',$4,$4)
			ON CONFLICT (tenant_id, draft_id) DO UPDATE SET
				package_json=EXCLUDED.package_json, updated_at=EXCLUDED.updated_at`,
			d.TenantID, d.ID, string(raw), now)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (s *Service) GetModelDraft(ctx context.Context, tenantID, id string) (*intelligence.ModelDraft, error) {
	var out *intelligence.ModelDraft
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var raw []byte
		if err := tx.QueryRow(ctx, `SELECT package_json FROM eoi_core.model_draft
			WHERE tenant_id=$1 AND draft_id=$2`, tenantID, id).Scan(&raw); err != nil {
			return err
		}
		var d intelligence.ModelDraft
		if err := json.Unmarshal(raw, &d); err != nil {
			return err
		}
		d.TenantID = tenantID
		out = &d
		return nil
	})
	return out, err
}

func (s *Service) ListModelDrafts(ctx context.Context, tenantID string) ([]intelligence.ModelDraft, error) {
	out := []intelligence.ModelDraft{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT package_json FROM eoi_core.model_draft
			WHERE tenant_id=$1 ORDER BY updated_at DESC LIMIT 100`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			if err := rows.Scan(&raw); err != nil {
				return err
			}
			var d intelligence.ModelDraft
			if err := json.Unmarshal(raw, &d); err != nil {
				return err
			}
			d.TenantID = tenantID
			out = append(out, d)
		}
		return rows.Err()
	})
	return out, err
}
