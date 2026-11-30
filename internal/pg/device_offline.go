package pg

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"eoi/internal/device"
)

func (s *Service) IssueDeviceOfflineGrant(ctx context.Context, tenantID string, g device.OfflineGrant) (*device.OfflineGrant, error) {
	if strings.TrimSpace(g.ID) == "" || strings.TrimSpace(g.DeviceID) == "" ||
		strings.TrimSpace(g.OperatorID) == "" || strings.TrimSpace(g.Capability) == "" || strings.TrimSpace(g.Command) == "" {
		return nil, fmt.Errorf("%w: incomplete offline grant", device.ErrGrant)
	}
	if g.MaxActions <= 0 {
		g.MaxActions = 1
	}
	if g.ExpiresAt.IsZero() || !g.ExpiresAt.After(time.Now().UTC()) {
		return nil, fmt.Errorf("%w: expiry must be in the future", device.ErrGrant)
	}
	g.TenantID = tenantID
	g.IssuedAt = time.Now().UTC()
	payload, err := json.Marshal(g)
	if err != nil {
		return nil, err
	}
	err = TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.device_offline_grant
			(tenant_id, device_id, grant_id, payload, status, expires_at)
			VALUES ($1,$2,$3,$4::jsonb,'issued',$5)
			ON CONFLICT (tenant_id, device_id, grant_id) DO UPDATE SET
				payload=EXCLUDED.payload, status='issued', expires_at=EXCLUDED.expires_at`,
			tenantID, g.DeviceID, g.ID, string(payload), g.ExpiresAt); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &g, nil
}

func (s *Service) DeviceOfflineGrants(ctx context.Context, tenantID, deviceID string) ([]device.OfflineGrant, error) {
	out := []device.OfflineGrant{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT payload FROM eoi_core.device_offline_grant
			WHERE tenant_id=$1 AND device_id=$2 AND status='issued' AND expires_at > now()
			ORDER BY created_at`, tenantID, deviceID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			if err := rows.Scan(&raw); err != nil {
				return err
			}
			var g device.OfflineGrant
			if err := json.Unmarshal(raw, &g); err != nil {
				return err
			}
			out = append(out, g)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) RevokeDeviceOfflineGrant(ctx context.Context, tenantID, deviceID, grantID string) error {
	return TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE eoi_core.device_offline_grant SET status='revoked'
			WHERE tenant_id=$1 AND device_id=$2 AND grant_id=$3`, tenantID, deviceID, grantID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("%w: grant %s", device.ErrGrant, grantID)
		}
		return nil
	})
}

func (s *Service) AppendDeviceOutbox(ctx context.Context, tenantID, deviceID, kind string, payload any) (int64, error) {
	if strings.TrimSpace(deviceID) == "" || strings.TrimSpace(kind) == "" {
		return 0, fmt.Errorf("%w: device and kind are required", device.ErrDevice)
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return 0, err
	}
	var seq int64
	err = TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.device_sync_state (tenant_id, device_id)
			VALUES ($1,$2) ON CONFLICT (tenant_id, device_id) DO NOTHING`, tenantID, deviceID); err != nil {
			return err
		}
		var cursor int64
		if err := tx.QueryRow(ctx, `SELECT cursor FROM eoi_core.device_sync_state
			WHERE tenant_id=$1 AND device_id=$2 FOR UPDATE`, tenantID, deviceID).Scan(&cursor); err != nil {
			return err
		}
		seq = cursor + 1
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.device_sync_state SET cursor=$3, last_sync=now()
			WHERE tenant_id=$1 AND device_id=$2`, tenantID, deviceID, seq); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.device_outbox
			(tenant_id, device_id, seq, kind, payload, status)
			VALUES ($1,$2,$3,$4,$5::jsonb,'pending')`, tenantID, deviceID, seq, kind, string(raw))
		return err
	})
	return seq, err
}

// SyncDevice returns durable offline authority and pending outbound work, then
// records the device's reported results. The cursor is not used as a "read"
// marker because an unacknowledged outbox row must remain retryable.
func (s *Service) SyncDevice(ctx context.Context, tenantID, deviceID string, results []device.LocalResult) (map[string]any, error) {
	bundle := map[string]any{"device_id": deviceID, "cursor": int64(0), "outbox": []any{}, "confirmed_grants": []device.OfflineGrant{}}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.device_sync_state (tenant_id, device_id)
			VALUES ($1,$2) ON CONFLICT (tenant_id, device_id) DO NOTHING`, tenantID, deviceID); err != nil {
			return err
		}
		var cursor int64
		if err := tx.QueryRow(ctx, `SELECT cursor FROM eoi_core.device_sync_state
			WHERE tenant_id=$1 AND device_id=$2 FOR UPDATE`, tenantID, deviceID).Scan(&cursor); err != nil {
			return err
		}
		bundle["cursor"] = cursor
		grantRows, err := tx.Query(ctx, `SELECT payload FROM eoi_core.device_offline_grant
			WHERE tenant_id=$1 AND device_id=$2 AND status='issued' AND expires_at > now()
			ORDER BY created_at`, tenantID, deviceID)
		if err != nil {
			return err
		}
		grants := []device.OfflineGrant{}
		for grantRows.Next() {
			var raw []byte
			if err := grantRows.Scan(&raw); err != nil {
				grantRows.Close()
				return err
			}
			var g device.OfflineGrant
			if err := json.Unmarshal(raw, &g); err != nil {
				grantRows.Close()
				return err
			}
			grants = append(grants, g)
		}
		if err := grantRows.Err(); err != nil {
			grantRows.Close()
			return err
		}
		grantRows.Close()
		bundle["confirmed_grants"] = grants
		rows, err := tx.Query(ctx, `SELECT seq, kind, payload, attempts FROM eoi_core.device_outbox
			WHERE tenant_id=$1 AND device_id=$2 AND status IN ('pending','retry')
			ORDER BY seq LIMIT 100`, tenantID, deviceID)
		if err != nil {
			return err
		}
		defer rows.Close()
		outbox := []map[string]any{}
		for rows.Next() {
			var seq int64
			var kind string
			var raw []byte
			var attempts int
			if err := rows.Scan(&seq, &kind, &raw, &attempts); err != nil {
				return err
			}
			outbox = append(outbox, map[string]any{"seq": seq, "kind": kind, "payload": json.RawMessage(raw), "attempts": attempts})
		}
		if err := rows.Err(); err != nil {
			return err
		}
		bundle["outbox"] = outbox
		rows.Close()
		for _, result := range results {
			if result.SyncedAt.IsZero() {
				result.SyncedAt = time.Now().UTC()
			}
			raw, _ := json.Marshal(result)
			var nextSeq int64
			if err := tx.QueryRow(ctx, `SELECT cursor FROM eoi_core.device_sync_state
				WHERE tenant_id=$1 AND device_id=$2 FOR UPDATE`, tenantID, deviceID).Scan(&nextSeq); err != nil {
				return err
			}
			nextSeq++
			if _, err := tx.Exec(ctx, `UPDATE eoi_core.device_sync_state SET cursor=$3, last_sync=now()
				WHERE tenant_id=$1 AND device_id=$2`, tenantID, deviceID, nextSeq); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.device_outbox
				(tenant_id, device_id, seq, kind, payload, status, delivered_at)
				VALUES ($1,$2,$3,'result',$4::jsonb,'delivered',$5)`,
				tenantID, deviceID, nextSeq, string(raw), result.SyncedAt); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `UPDATE eoi_core.device_sync_state SET last_sync=now()
			WHERE tenant_id=$1 AND device_id=$2`, tenantID, deviceID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return bundle, nil
}

func (s *Service) AckDeviceOutbox(ctx context.Context, tenantID, deviceID string, seq int64, success bool, detail string) error {
	if seq <= 0 {
		return fmt.Errorf("%w: seq is required", device.ErrDevice)
	}
	return TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		status := "retry"
		if success {
			status = "delivered"
		}
		_, err := tx.Exec(ctx, `UPDATE eoi_core.device_outbox
			SET status=$4, attempts=attempts+1, last_error=$5, delivered_at=$6
			WHERE tenant_id=$1 AND device_id=$2 AND seq=$3`,
			tenantID, deviceID, seq, status, truncate(detail, 500), time.Now().UTC())
		return err
	})
}

// DeviceOfflineState is a read-only operator view of persisted offline state.
func (s *Service) DeviceOfflineState(ctx context.Context, tenantID, deviceID string) (map[string]any, error) {
	bundle, err := s.SyncDevice(ctx, tenantID, deviceID, nil)
	if err != nil {
		return nil, err
	}
	var pending int
	err = TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT COUNT(*) FROM eoi_core.device_outbox
			WHERE tenant_id=$1 AND device_id=$2 AND status IN ('pending','retry')`,
			tenantID, deviceID).Scan(&pending)
	})
	if err != nil {
		return nil, err
	}
	bundle["pending"] = pending
	return bundle, nil
}
