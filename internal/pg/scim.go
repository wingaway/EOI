package pg

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"eoi/internal/enterprise"
	"eoi/internal/governance"
)

func (s *Service) PutSCIMUser(ctx context.Context, tenantID string, u enterprise.SCIMUser) (*enterprise.SCIMUser, error) {
	if u.TenantID == "" {
		u.TenantID = tenantID
	}
	if u.TenantID != tenantID || u.UserName == "" {
		return nil, fmt.Errorf("%w: tenant and userName are required", enterprise.ErrSCIMInvalid)
	}
	if len(u.Emails) == 0 && !strings.Contains(u.UserName, "@") {
		return nil, fmt.Errorf("%w: user must have an email or email-shaped userName", enterprise.ErrSCIMInvalid)
	}
	// SCIM is the enterprise SSO directory. Selling "sso" as a plan feature
	// only means something if provisioning actually checks it.
	if err := s.CheckPlanFeature(ctx, tenantID, "sso"); err != nil {
		return nil, err
	}
	if u.ID == "" {
		u.ID = "scim-" + randomID()
	}
	if err := s.EnsureTenant(ctx, tenantID, ""); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	emails, _ := json.Marshal(u.Emails)
	groups, _ := json.Marshal(u.Groups)
	var created time.Time
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `INSERT INTO eoi_core.scim_user
			(tenant_id, user_id, external_id, user_name, active, emails, groups, created_at, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6::jsonb,$7::jsonb,$8,$8)
			ON CONFLICT (tenant_id, user_id) DO UPDATE SET
			external_id=EXCLUDED.external_id, user_name=EXCLUDED.user_name, active=EXCLUDED.active,
			emails=EXCLUDED.emails, groups=EXCLUDED.groups, updated_at=now()
			RETURNING created_at`,
			tenantID, u.ID, u.ExternalID, u.UserName, u.Active, emails, groups, now).Scan(&created)
		if err != nil {
			return err
		}
		return appendAuditTx(ctx, tx, governance.AuditEntry{TenantID: tenantID, ActorID: "scim", Action: "scim.user", Subject: u.ID, Result: "upserted"})
	})
	if err != nil {
		return nil, err
	}
	u.CreatedAt = created
	u.UpdatedAt = now
	return &u, nil
}

func (s *Service) SCIMUser(ctx context.Context, tenantID, userID string) (*enterprise.SCIMUser, error) {
	var u enterprise.SCIMUser
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var emails, groups []byte
		err := tx.QueryRow(ctx, `SELECT user_id, external_id, user_name, active, emails, groups, created_at, updated_at
			FROM eoi_core.scim_user WHERE tenant_id=$1 AND user_id=$2`, tenantID, userID).
			Scan(&u.ID, &u.ExternalID, &u.UserName, &u.Active, &emails, &groups, &u.CreatedAt, &u.UpdatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("scim user %s not found", userID)
		}
		if err != nil {
			return err
		}
		u.TenantID = tenantID
		_ = json.Unmarshal(emails, &u.Emails)
		_ = json.Unmarshal(groups, &u.Groups)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *Service) ListSCIMUsers(ctx context.Context, tenantID, rawFilter string) ([]enterprise.SCIMUser, error) {
	out := []enterprise.SCIMUser{}
	var filter enterprise.Filter
	if strings.TrimSpace(rawFilter) != "" {
		parsed, err := enterprise.ParseFilter(rawFilter)
		if err != nil {
			return nil, err
		}
		filter = parsed
	}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT user_id, external_id, user_name, active, emails, groups, created_at, updated_at
			FROM eoi_core.scim_user WHERE tenant_id=$1 ORDER BY user_name`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var u enterprise.SCIMUser
			var emails, groups []byte
			if err := rows.Scan(&u.ID, &u.ExternalID, &u.UserName, &u.Active, &emails, &groups, &u.CreatedAt, &u.UpdatedAt); err != nil {
				return err
			}
			u.TenantID = tenantID
			_ = json.Unmarshal(emails, &u.Emails)
			_ = json.Unmarshal(groups, &u.Groups)
			if rawFilter == "" || filter.Match(u) {
				out = append(out, u)
			}
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) DeactivateSCIMUser(ctx context.Context, tenantID, userID string) (*enterprise.SCIMUser, error) {
	u, err := s.SCIMUser(ctx, tenantID, userID)
	if err != nil {
		return nil, err
	}
	u.Active = false
	return s.PutSCIMUser(ctx, tenantID, *u)
}

func (s *Service) PutSCIMGroup(ctx context.Context, tenantID string, g enterprise.SCIMGroup) (*enterprise.SCIMGroup, error) {
	if g.TenantID == "" {
		g.TenantID = tenantID
	}
	if g.TenantID != tenantID || g.Name == "" {
		return nil, fmt.Errorf("%w: tenant and name are required", enterprise.ErrSCIMInvalid)
	}
	if g.ID == "" {
		g.ID = "scim-group-" + randomID()
	}
	if err := s.EnsureTenant(ctx, tenantID, ""); err != nil {
		return nil, err
	}
	members, _ := json.Marshal(g.Members)
	now := time.Now().UTC()
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.scim_group (tenant_id, group_id, name, members, updated_at)
			VALUES ($1,$2,$3,$4::jsonb,$5)
			ON CONFLICT (tenant_id, group_id) DO UPDATE SET name=EXCLUDED.name, members=EXCLUDED.members, updated_at=now()`,
			tenantID, g.ID, g.Name, members, now)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &g, nil
}
