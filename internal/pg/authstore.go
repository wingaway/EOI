package pg

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"eoi/internal/authn"
)

func (s *Service) CreateSession(ctx context.Context, rec authn.SessionRecord) (string, error) {
	raw, err := authn.NewOpaqueToken()
	if err != nil {
		return "", err
	}
	if rec.TenantID == "" || rec.ActorID == "" || rec.ExpiresAt.IsZero() {
		return "", fmt.Errorf("incomplete session")
	}
	roles, err := json.Marshal(rec.Roles)
	if err != nil {
		return "", err
	}
	permissions, err := json.Marshal(rec.Permissions)
	if err != nil {
		return "", err
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO eoi_auth.auth_session
		(token_hash, tenant_id, actor_id, actor_type, roles, permissions, issuer, subject, csrf, created_at, expires_at)
		VALUES ($1,$2,$3,$4,$5::jsonb,$6::jsonb,$7,$8,$9,$10,$11)`,
		authn.HashOpaqueToken(raw), rec.TenantID, rec.ActorID, rec.ActorType, roles, permissions,
		rec.Issuer, rec.Subject, rec.CSRF, rec.CreatedAt, rec.ExpiresAt)
	if err != nil {
		return "", err
	}
	return raw, nil
}

func (s *Service) LookupSession(ctx context.Context, raw string) (*authn.Principal, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, authn.ErrUnauthenticated
	}
	var rec authn.SessionRecord
	var roles, permissions []byte
	err := s.pool.QueryRow(ctx, `SELECT tenant_id, actor_id, actor_type, roles, permissions, issuer, subject, csrf, created_at, expires_at
		FROM eoi_auth.auth_session
		WHERE token_hash=$1 AND revoked_at IS NULL AND expires_at > now()`, authn.HashOpaqueToken(raw)).
		Scan(&rec.TenantID, &rec.ActorID, &rec.ActorType, &roles, &permissions, &rec.Issuer, &rec.Subject, &rec.CSRF, &rec.CreatedAt, &rec.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, authn.ErrUnauthenticated
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(roles, &rec.Roles); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(permissions, &rec.Permissions); err != nil {
		return nil, err
	}
	return authn.SessionPrincipal(rec), nil
}

func (s *Service) RevokeSession(ctx context.Context, raw string) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	_, err := s.pool.Exec(ctx, `UPDATE eoi_auth.auth_session SET revoked_at=now() WHERE token_hash=$1 AND revoked_at IS NULL`, authn.HashOpaqueToken(raw))
	return err
}

func (s *Service) CreateAPIKey(ctx context.Context, tenantID, actorID, name string, roles, permissions []string, expiresAt *time.Time) (string, *authn.APIKeyRecord, error) {
	if tenantID == "" || actorID == "" {
		return "", nil, fmt.Errorf("tenant and actor are required")
	}
	if err := s.CheckPlanFeature(ctx, tenantID, "api_keys"); err != nil {
		return "", nil, err
	}
	raw, err := authn.NewOpaqueToken()
	if err != nil {
		return "", nil, err
	}
	raw = authn.APIKeyPrefix + raw
	rolesJSON, _ := json.Marshal(roles)
	permissionsJSON, _ := json.Marshal(permissions)
	prefix := raw
	if len(prefix) > 16 {
		prefix = prefix[:16]
	}
	record := &authn.APIKeyRecord{
		TenantID: tenantID, ActorID: actorID, ActorType: "software",
		Roles: roles, Permissions: permissions, Prefix: prefix, Name: name, CreatedAt: time.Now().UTC(),
	}
	if expiresAt != nil {
		record.ExpiresAt = *expiresAt
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO eoi_auth.api_key
		(key_hash, tenant_id, actor_id, actor_type, roles, permissions, prefix, name, created_at, expires_at)
		VALUES ($1,$2,$3,'software',$4::jsonb,$5::jsonb,$6,$7,$8,$9)`,
		authn.HashOpaqueToken(raw), tenantID, actorID, rolesJSON, permissionsJSON, prefix, name, record.CreatedAt, nullTime(expiresAt))
	if err != nil {
		return "", nil, err
	}
	return raw, record, nil
}

func (s *Service) LookupAPIKey(ctx context.Context, raw string) (*authn.Principal, error) {
	if !strings.HasPrefix(raw, authn.APIKeyPrefix) {
		return nil, authn.ErrUnauthenticated
	}
	var rec authn.APIKeyRecord
	var roles, permissions []byte
	var expires *time.Time
	err := s.pool.QueryRow(ctx, `SELECT tenant_id, actor_id, actor_type, roles, permissions, prefix, name, created_at, expires_at
		FROM eoi_auth.api_key
		WHERE key_hash=$1 AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > now())`, authn.HashOpaqueToken(raw)).
		Scan(&rec.TenantID, &rec.ActorID, &rec.ActorType, &roles, &permissions, &rec.Prefix, &rec.Name, &rec.CreatedAt, &expires)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, authn.ErrUnauthenticated
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(roles, &rec.Roles); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(permissions, &rec.Permissions); err != nil {
		return nil, err
	}
	if expires != nil {
		rec.ExpiresAt = *expires
	}
	return authn.APIKeyPrincipal(rec), nil
}

func (s *Service) ListAPIKeys(ctx context.Context, tenantID string) ([]authn.APIKeyRecord, error) {
	var out []authn.APIKeyRecord
	rows, err := s.pool.Query(ctx, `SELECT tenant_id, actor_id, actor_type, roles, permissions, prefix, name, created_at, expires_at
		FROM eoi_auth.api_key WHERE tenant_id=$1 ORDER BY created_at DESC`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var rec authn.APIKeyRecord
		var roles, permissions []byte
		var expires *time.Time
		if err := rows.Scan(&rec.TenantID, &rec.ActorID, &rec.ActorType, &roles, &permissions, &rec.Prefix, &rec.Name, &rec.CreatedAt, &expires); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(roles, &rec.Roles)
		_ = json.Unmarshal(permissions, &rec.Permissions)
		if expires != nil {
			rec.ExpiresAt = *expires
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (s *Service) RevokeAPIKey(ctx context.Context, tenantID, prefix string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE eoi_auth.api_key SET revoked_at=now() WHERE tenant_id=$1 AND prefix=$2 AND revoked_at IS NULL`, tenantID, prefix)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("api key not found")
	}
	return nil
}

func (s *Service) RolePermissions(ctx context.Context, tenantID string, roles []string) ([]string, error) {
	var out []string
	if len(roles) == 0 {
		return out, nil
	}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT DISTINCT permission FROM eoi_core.role_permission WHERE tenant_id=$1 AND role = ANY($2)`, tenantID, roles)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var permission string
			if err := rows.Scan(&permission); err != nil {
				return err
			}
			out = append(out, permission)
		}
		return rows.Err()
	})
	return out, err
}

func nullTime(value *time.Time) any {
	if value == nil {
		return nil
	}
	return *value
}
