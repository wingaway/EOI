package pg

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"eoi/internal/billing"
	"eoi/internal/organization"
)

func seatUsageTx(ctx context.Context, tx pgx.Tx, tenantID string) (quota, used int, err error) {
	err = tx.QueryRow(ctx, `SELECT seat_quota FROM eoi_core.tenant_plan WHERE tenant_id=$1`, tenantID).Scan(&quota)
	if err == pgx.ErrNoRows {
		quota = 3 // free-plan default for a tenant provisioned before a plan row exists
	} else if err != nil {
		return 0, 0, err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM eoi_core.organization_member
		WHERE tenant_id=$1 AND active`, tenantID).Scan(&used); err != nil {
		return 0, 0, err
	}
	return quota, used, nil
}

// CheckPlanFeature is the runtime gate for features that used to be stored in
// plan_catalog.features but never consulted. A missing or false flag denies.
func (s *Service) CheckPlanFeature(ctx context.Context, tenantID, feature string) error {
	var raw []byte
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT pc.features FROM eoi_core.tenant_plan tp
			JOIN eoi_core.plan_catalog pc ON pc.plan_code=tp.plan_code
			WHERE tp.tenant_id=$1`, tenantID).Scan(&raw)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // no plan row: legacy tenant, do not silently disable core features
	}
	if err != nil {
		return err
	}
	var features map[string]any
	if err := json.Unmarshal(raw, &features); err != nil {
		return fmt.Errorf("plan features are not an object: %w", err)
	}
	enabled, _ := features[feature].(bool)
	if !enabled {
		return fmt.Errorf("%w: %s", billing.ErrFeatureNotAllowed, feature)
	}
	return nil
}

// AddOrganizationMember records who works in which node. It refuses a node
// that is not in this tenant, so a membership edge can never cross trees.
func (s *Service) AddOrganizationMember(ctx context.Context, tenantID string, m organization.Member) (organization.Member, error) {
	m.TenantID = tenantID
	m, err := organization.ValidateMember(m)
	if err != nil {
		return organization.Member{}, err
	}
	err = TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM eoi_core.organization_node
			WHERE tenant_id=$1 AND node_id=$2)`, tenantID, m.NodeID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("%w: node %s does not exist in tenant", organization.ErrTree, m.NodeID)
		}
		// A seat is an active membership. Adding one must respect the plan's
		// seat_quota; without this the field was only a label in the catalog.
		if m.Active {
			var alreadyActive bool
			err := tx.QueryRow(ctx, `SELECT active FROM eoi_core.organization_member
				WHERE tenant_id=$1 AND member_id=$2`, tenantID, m.MemberID).Scan(&alreadyActive)
			if err != nil && err != pgx.ErrNoRows {
				return err
			}
			if !alreadyActive {
				quota, used, err := seatUsageTx(ctx, tx, tenantID)
				if err != nil {
					return err
				}
				if quota > 0 && used >= quota {
					return fmt.Errorf("%w: %d/%d seats used", billing.ErrSeatQuotaExceeded, used, quota)
				}
			}
		}
		now := time.Now().UTC()
		m.CreatedAt = now
		m.UpdatedAt = now
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.organization_member
			(tenant_id, member_id, node_id, user_id, name, role, title, active, created_at, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$9)
			ON CONFLICT (tenant_id, member_id) DO UPDATE SET
				node_id=EXCLUDED.node_id, user_id=EXCLUDED.user_id, name=EXCLUDED.name,
				role=EXCLUDED.role, title=EXCLUDED.title, active=EXCLUDED.active, updated_at=now()`,
			tenantID, m.MemberID, m.NodeID, m.UserID, m.Name, m.Role, m.Title, m.Active, now); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT created_at FROM eoi_core.organization_member
			WHERE tenant_id=$1 AND member_id=$2`, tenantID, m.MemberID).Scan(&m.CreatedAt)
	})
	return m, err
}

func (s *Service) ListOrganizationMembers(ctx context.Context, tenantID, nodeID string) ([]organization.Member, error) {
	out := []organization.Member{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT tenant_id, member_id, node_id, user_id, name, role, title, active, created_at, updated_at
			FROM eoi_core.organization_member
			WHERE tenant_id=$1 AND ($2='' OR node_id=$2) ORDER BY node_id, member_id`, tenantID, nodeID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var m organization.Member
			var created, updated pgtype.Timestamptz
			if err := rows.Scan(&m.TenantID, &m.MemberID, &m.NodeID, &m.UserID, &m.Name, &m.Role, &m.Title,
				&m.Active, &created, &updated); err != nil {
				return err
			}
			m.CreatedAt = created.Time
			m.UpdatedAt = updated.Time
			out = append(out, m)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) GetOrganizationMember(ctx context.Context, tenantID, memberID string) (organization.Member, bool, error) {
	var out organization.Member
	var found bool
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var created, updated pgtype.Timestamptz
		err := tx.QueryRow(ctx, `SELECT tenant_id, member_id, node_id, user_id, name, role, title, active, created_at, updated_at
			FROM eoi_core.organization_member WHERE tenant_id=$1 AND member_id=$2`, tenantID, memberID).
			Scan(&out.TenantID, &out.MemberID, &out.NodeID, &out.UserID, &out.Name, &out.Role, &out.Title,
				&out.Active, &created, &updated)
		if err == pgx.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		out.CreatedAt = created.Time
		out.UpdatedAt = updated.Time
		found = true
		return nil
	})
	return out, found, err
}

// OrganizationMemberForUser resolves an authenticated user to their active
// membership, which is what binds an opaque actor id to a place in the org.
func (s *Service) OrganizationMemberForUser(ctx context.Context, tenantID, userID string) (organization.Member, bool, error) {
	var out organization.Member
	var found bool
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var created, updated pgtype.Timestamptz
		err := tx.QueryRow(ctx, `SELECT tenant_id, member_id, node_id, user_id, name, role, title, active, created_at, updated_at
			FROM eoi_core.organization_member
			WHERE tenant_id=$1 AND user_id=$2 AND active=true`, tenantID, userID).
			Scan(&out.TenantID, &out.MemberID, &out.NodeID, &out.UserID, &out.Name, &out.Role, &out.Title,
				&out.Active, &created, &updated)
		if err == pgx.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		out.CreatedAt = created.Time
		out.UpdatedAt = updated.Time
		found = true
		return nil
	})
	return out, found, err
}
