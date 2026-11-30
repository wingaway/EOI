package pg

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"eoi/internal/data"
)

// AppendDataEvent persists one change event in the tenant's append-only log.
func (s *Service) AppendDataEvent(ctx context.Context, e data.ChangeEvent) (data.ChangeEvent, error) {
	if e.TenantID == "" || e.ContractID == "" || e.ID == "" {
		return data.ChangeEvent{}, fmt.Errorf("%w: tenant, contract and event id are required", data.ErrInvalid)
	}
	switch e.Operation {
	case "upsert", "delete", "snapshot":
	default:
		return data.ChangeEvent{}, fmt.Errorf("%w: unsupported operation %s", data.ErrInvalid, e.Operation)
	}
	if e.OccurredAt.IsZero() {
		e.OccurredAt = time.Now().UTC()
	}
	raw, err := json.Marshal(e.Payload)
	if err != nil {
		return data.ChangeEvent{}, err
	}
	err = TenantTx(ctx, s.pool, e.TenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO eoi_core.data_change_event
			(tenant_id, event_id, contract_id, operation, payload, occurred_at, source)
			VALUES ($1,$2,$3,$4,$5::jsonb,$6,$7)
			RETURNING sequence`,
			e.TenantID, e.ID, e.ContractID, e.Operation, raw, e.OccurredAt, e.Source).Scan(&e.Sequence)
	})
	if err != nil {
		return data.ChangeEvent{}, err
	}
	return e, nil
}

// ListDataEvents returns events after a sequence for one tenant/contract.
func (s *Service) ListDataEvents(ctx context.Context, tenantID, contractID string, after int64) ([]data.ChangeEvent, error) {
	out := []data.ChangeEvent{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT event_id, contract_id, operation, payload, sequence, occurred_at, source
			FROM eoi_core.data_change_event
			WHERE tenant_id=$1 AND sequence > $2 AND ($3='' OR contract_id=$3)
			ORDER BY sequence`, tenantID, after, contractID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var e data.ChangeEvent
			e.TenantID = tenantID
			var payload []byte
			if err := rows.Scan(&e.ID, &e.ContractID, &e.Operation, &payload, &e.Sequence, &e.OccurredAt, &e.Source); err != nil {
				return err
			}
			_ = json.Unmarshal(payload, &e.Payload)
			out = append(out, e)
		}
		return rows.Err()
	})
	return out, err
}
