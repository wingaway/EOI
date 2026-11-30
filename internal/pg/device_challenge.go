package pg

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"eoi/internal/device"
)

// IssueDeviceChallenge stores a fresh single-use nonce for a device. The device
// signs it together with the action; the server only accepts the signature if
// this exact nonce is still unused and unexpired.
func (s *Service) IssueDeviceChallenge(ctx context.Context, tenantID, deviceID, challenge string, expires time.Time) error {
	if challenge == "" || expires.IsZero() {
		return fmt.Errorf("challenge and expiry are required")
	}
	return TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE eoi_core.device_registry
			SET challenge=$3, challenge_at=now(), challenge_expires_at=$4, challenge_used=false
			WHERE tenant_id=$1 AND device_id=$2`, tenantID, deviceID, challenge, expires)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("%w: device %s not found", device.ErrDevice, deviceID)
		}
		return nil
	})
}

// ConsumeDeviceChallenge atomically marks the nonce used. Two concurrent
// requests carrying the same signature therefore produce exactly one success.
func (s *Service) ConsumeDeviceChallenge(ctx context.Context, tenantID, deviceID, challenge string, now time.Time) error {
	return TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE eoi_core.device_registry SET challenge_used=true
			WHERE tenant_id=$1 AND device_id=$2 AND challenge=$3 AND challenge_used=false
				AND challenge_expires_at > $4`, tenantID, deviceID, challenge, now)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("%w: challenge is unknown, expired or already used", device.ErrSignature)
		}
		return nil
	})
}

// UnusedDeviceChallenge lets the handler distinguish a bad signature from a
// replay without leaking which one happened to the caller.
func (s *Service) UnusedDeviceChallenge(ctx context.Context, tenantID, deviceID, challenge string, now time.Time) (bool, error) {
	var used bool
	var expires *time.Time
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT challenge_used, challenge_expires_at FROM eoi_core.device_registry
			WHERE tenant_id=$1 AND device_id=$2 AND challenge=$3`, tenantID, deviceID, challenge).
			Scan(&used, &expires)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return !used && expires != nil && expires.After(now), nil
}
