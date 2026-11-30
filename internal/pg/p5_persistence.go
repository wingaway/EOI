package pg

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"eoi/internal/capability"
	"eoi/internal/device"
	"eoi/internal/organization"
)

// AddOrganizationNode validates the node against the persisted tree and then
// inserts it. Loading the tree in the same transaction keeps cycle and parent
// checks correct across multiple API instances.
func (s *Service) AddOrganizationNode(ctx context.Context, tenantID string, n organization.Node) (organization.Node, error) {
	n.TenantID = tenantID
	var out organization.Node
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		nodes, err := listOrganizationNodesTx(ctx, tx, tenantID)
		if err != nil {
			return err
		}
		tree := organization.NewTreeFromNodes(nodes)
		created, err := tree.Add(n)
		if err != nil {
			return err
		}
		caps, err := json.Marshal(created.Capabilities)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.organization_node
			(tenant_id, node_id, name, parent_id, kind, model_package_id, capabilities, created_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb,$8)`,
			tenantID, created.ID, created.Name, created.ParentID, created.Kind, created.ModelPackageID, caps, created.CreatedAt); err != nil {
			return err
		}
		out = created
		return nil
	})
	if err != nil {
		return organization.Node{}, err
	}
	return out, nil
}

func (s *Service) GetOrganizationNode(ctx context.Context, tenantID, id string) (organization.Node, bool, error) {
	var out organization.Node
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var capsRaw []byte
		err := tx.QueryRow(ctx, `SELECT tenant_id, node_id, name, parent_id, kind, model_package_id, capabilities, created_at
			FROM eoi_core.organization_node WHERE tenant_id=$1 AND node_id=$2`, tenantID, id).
			Scan(&out.TenantID, &out.ID, &out.Name, &out.ParentID, &out.Kind, &out.ModelPackageID, &capsRaw, &out.CreatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return json.Unmarshal(capsRaw, &out.Capabilities)
	})
	if err != nil {
		return organization.Node{}, false, err
	}
	if out.ID == "" {
		return organization.Node{}, false, nil
	}
	return out, true, nil
}

func (s *Service) UpdateOrganizationNode(ctx context.Context, tenantID string, n organization.Node) (organization.Node, error) {
	n.TenantID = tenantID
	var out organization.Node
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		nodes, err := listOrganizationNodesTx(ctx, tx, tenantID)
		if err != nil {
			return err
		}
		tree := organization.NewTreeFromNodes(nodes)
		updated, err := tree.Update(tenantID, n)
		if err != nil {
			return err
		}
		caps, err := json.Marshal(updated.Capabilities)
		if err != nil {
			return err
		}
		cmd, err := tx.Exec(ctx, `UPDATE eoi_core.organization_node
			SET name=$3, kind=$4, model_package_id=$5, capabilities=$6::jsonb
			WHERE tenant_id=$1 AND node_id=$2`,
			tenantID, updated.ID, updated.Name, updated.Kind, updated.ModelPackageID, caps)
		if err != nil {
			return err
		}
		if cmd.RowsAffected() == 0 {
			return fmt.Errorf("%w: node %s not found", organization.ErrTree, n.ID)
		}
		out = updated
		return nil
	})
	if err != nil {
		return organization.Node{}, err
	}
	return out, nil
}

func (s *Service) DeleteOrganizationNode(ctx context.Context, tenantID, id string) error {
	return TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		nodes, err := listOrganizationNodesTx(ctx, tx, tenantID)
		if err != nil {
			return err
		}
		tree := organization.NewTreeFromNodes(nodes)
		if err := tree.Delete(tenantID, id); err != nil {
			return err
		}
		cmd, err := tx.Exec(ctx, `DELETE FROM eoi_core.organization_node WHERE tenant_id=$1 AND node_id=$2`, tenantID, id)
		if err != nil {
			return err
		}
		if cmd.RowsAffected() == 0 {
			return fmt.Errorf("%w: node %s not found", organization.ErrTree, id)
		}
		return nil
	})
}

func (s *Service) ListOrganizationNodes(ctx context.Context, tenantID string) ([]organization.Node, error) {
	var out []organization.Node
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var err error
		out, err = listOrganizationNodesTx(ctx, tx, tenantID)
		return err
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []organization.Node{}
	}
	return out, nil
}

func listOrganizationNodesTx(ctx context.Context, tx pgx.Tx, tenantID string) ([]organization.Node, error) {
	rows, err := tx.Query(ctx, `SELECT tenant_id, node_id, name, parent_id, kind, model_package_id, capabilities, created_at
		FROM eoi_core.organization_node WHERE tenant_id=$1 ORDER BY node_id`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []organization.Node{}
	for rows.Next() {
		var n organization.Node
		var capsRaw []byte
		if err := rows.Scan(&n.TenantID, &n.ID, &n.Name, &n.ParentID, &n.Kind, &n.ModelPackageID, &capsRaw, &n.CreatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(capsRaw, &n.Capabilities); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Service) RegisterDevice(ctx context.Context, tenantID string, d device.Device) (*device.Device, error) {
	d.TenantID = tenantID
	var out *device.Device
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		existing, err := listDevicesTx(ctx, tx, tenantID)
		if err != nil {
			return err
		}
		registry := device.NewRegistryFromDevices(existing)
		created, err := registry.Register(d)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if len(created.Capabilities) > 0 {
			created.Capabilities = uniqueStrings(created.Capabilities)
		}
		if created.Challenge == "" {
			created.Challenge = randomToken()
			created.ChallengeAt = now
		}
		caps, _ := json.Marshal(created.Capabilities)
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.device_registry
			(tenant_id, device_id, name, kind, public_key, fingerprint, capabilities, challenge, challenge_at,
			 trusted, status, last_heartbeat, created_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb,$8,$9,$10,$11,$12,$13)`,
			tenantID, created.ID, created.Name, created.Kind, created.PublicKey, created.Fingerprint,
			caps, created.Challenge, created.ChallengeAt,
			created.Trusted, created.Status, nullTimeValue(created.LastHeartbeat), created.CreatedAt); err != nil {
			return err
		}
		out = created
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) GetDevice(ctx context.Context, tenantID, id string) (*device.Device, bool, error) {
	var out *device.Device
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var err error
		out, err = getDeviceTx(ctx, tx, tenantID, id)
		return err
	})
	if err != nil {
		return nil, false, err
	}
	return out, out != nil, nil
}

func (s *Service) ListDevices(ctx context.Context, tenantID string) ([]device.Device, error) {
	var out []device.Device
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var err error
		out, err = listDevicesTx(ctx, tx, tenantID)
		return err
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []device.Device{}
	}
	return out, nil
}

func (s *Service) TrustDevice(ctx context.Context, tenantID, id string, trusted bool) (*device.Device, error) {
	var out *device.Device
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		existing, err := getDeviceTx(ctx, tx, tenantID, id)
		if err != nil {
			return err
		}
		if existing == nil {
			return fmt.Errorf("%w: device %s not found", device.ErrDevice, id)
		}
		status := "untrusted"
		if trusted {
			status = "trusted"
		}
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.device_registry SET trusted=$3, status=$4
			WHERE tenant_id=$1 AND device_id=$2`, tenantID, id, trusted, status); err != nil {
			return err
		}
		existing.Trusted = trusted
		existing.Status = status
		out = existing
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) HeartbeatDevice(ctx context.Context, tenantID, id string) (*device.Device, error) {
	var out *device.Device
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		existing, err := getDeviceTx(ctx, tx, tenantID, id)
		if err != nil {
			return err
		}
		if existing == nil {
			return fmt.Errorf("%w: device %s not found", device.ErrDevice, id)
		}
		if !existing.Trusted {
			return fmt.Errorf("%w: device %s is not trusted", device.ErrDevice, id)
		}
		now := time.Now().UTC()
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.device_registry
			SET last_heartbeat=$3, status='online' WHERE tenant_id=$1 AND device_id=$2`, tenantID, id, now); err != nil {
			return err
		}
		existing.LastHeartbeat = now
		existing.Status = "online"
		out = existing
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func getDeviceTx(ctx context.Context, tx pgx.Tx, tenantID, id string) (*device.Device, error) {
	var d device.Device
	var lastHeartbeat, challengeAt, challengeExpires pgtype.Timestamptz
	var caps []byte
	err := tx.QueryRow(ctx, `SELECT tenant_id, device_id, name, kind, public_key, fingerprint, capabilities,
		challenge, challenge_at, challenge_expires_at, challenge_used, trusted, status, last_heartbeat, created_at
		FROM eoi_core.device_registry WHERE tenant_id=$1 AND device_id=$2`, tenantID, id).
		Scan(&d.TenantID, &d.ID, &d.Name, &d.Kind, &d.PublicKey, &d.Fingerprint, &caps,
			&d.Challenge, &challengeAt, &challengeExpires, &d.ChallengeUsed, &d.Trusted, &d.Status, &lastHeartbeat, &d.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(caps, &d.Capabilities)
	if lastHeartbeat.Valid {
		d.LastHeartbeat = lastHeartbeat.Time
	}
	if challengeAt.Valid {
		d.ChallengeAt = challengeAt.Time
	}
	if challengeExpires.Valid {
		d.ChallengeExpiresAt = challengeExpires.Time
	}
	return &d, nil
}

func listDevicesTx(ctx context.Context, tx pgx.Tx, tenantID string) ([]device.Device, error) {
	rows, err := tx.Query(ctx, `SELECT tenant_id, device_id, name, kind, public_key, fingerprint, capabilities,
		challenge, challenge_at, challenge_expires_at, challenge_used, trusted, status, last_heartbeat, created_at
		FROM eoi_core.device_registry WHERE tenant_id=$1 ORDER BY device_id`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []device.Device{}
	for rows.Next() {
		var d device.Device
		var lastHeartbeat, challengeAt, challengeExpires pgtype.Timestamptz
		var caps []byte
		if err := rows.Scan(&d.TenantID, &d.ID, &d.Name, &d.Kind, &d.PublicKey, &d.Fingerprint, &caps,
			&d.Challenge, &challengeAt, &challengeExpires, &d.ChallengeUsed, &d.Trusted, &d.Status, &lastHeartbeat, &d.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(caps, &d.Capabilities)
		if lastHeartbeat.Valid {
			d.LastHeartbeat = lastHeartbeat.Time
		}
		if challengeAt.Valid {
			d.ChallengeAt = challengeAt.Time
		}
		if challengeExpires.Valid {
			d.ChallengeExpiresAt = challengeExpires.Time
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func nullTimeValue(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

func (s *Service) PublishNetworkOffer(ctx context.Context, o capability.NetworkOffer) (*capability.NetworkOffer, error) {
	probe := capability.NewNetwork()
	out, err := probe.Publish(o)
	if err != nil {
		return nil, err
	}
	env, err := json.Marshal(out.Environments)
	if err != nil {
		return nil, err
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO eoi_core.capability_network_offer
		(offer_id, owner_tenant, owner_node_id, capability, name, environments, visibility, quality, price_cents, currency, contract_id, status, created_at)
		VALUES ($1,$2,$3,$4,$5,$6::jsonb,$7,$8,$9,$10,$11,$12,$13)`,
		out.ID, out.OwnerTenant, out.OwnerNodeID, out.Capability, out.Name, env, out.Visibility, out.Quality,
		out.Price, out.Currency, out.ContractID, out.Status, out.CreatedAt); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) ListVisibleOffers(ctx context.Context, viewerTenant string, now time.Time) (capability.NetworkView, error) {
	rows, err := s.pool.Query(ctx, `SELECT o.offer_id, o.owner_tenant, o.owner_node_id, o.capability, o.name, o.environments,
		o.visibility, o.quality, o.price_cents, o.currency, o.contract_id, o.status, o.created_at
		FROM eoi_core.capability_network_offer o
		WHERE o.owner_tenant=$1
		UNION
		SELECT o.offer_id, o.owner_tenant, o.owner_node_id, o.capability, o.name, o.environments,
		o.visibility, o.quality, o.price_cents, o.currency, o.contract_id, o.status, o.created_at
		FROM eoi_core.capability_network_offer o
		JOIN eoi_core.capability_network_share sh ON sh.offer_id=o.offer_id
		WHERE sh.to_tenant=$1 AND (sh.expires_at IS NULL OR sh.expires_at > $2)
		ORDER BY offer_id`, viewerTenant, now)
	if err != nil {
		return capability.NetworkView{}, err
	}
	defer rows.Close()
	view := capability.NetworkView{TenantID: viewerTenant, Offers: []capability.NetworkOffer{}}
	for rows.Next() {
		o, err := scanNetworkOffer(rows)
		if err != nil {
			return capability.NetworkView{}, err
		}
		view.Offers = append(view.Offers, o)
	}
	return view, rows.Err()
}

func (s *Service) GetVisibleOffer(ctx context.Context, viewerTenant, offerID string, now time.Time) (capability.NetworkOffer, bool, error) {
	rows, err := s.pool.Query(ctx, `SELECT offer_id, owner_tenant, owner_node_id, capability, name, environments,
		visibility, quality, price_cents, currency, contract_id, status, created_at
		FROM eoi_core.capability_network_offer WHERE offer_id=$1`, offerID)
	if err != nil {
		return capability.NetworkOffer{}, false, err
	}
	defer rows.Close()
	if !rows.Next() {
		return capability.NetworkOffer{}, false, rows.Err()
	}
	o, err := scanNetworkOffer(rows)
	if err != nil {
		return capability.NetworkOffer{}, false, err
	}
	if o.OwnerTenant == viewerTenant {
		return o, true, nil
	}
	var expires pgtype.Timestamptz
	err = s.pool.QueryRow(ctx, `SELECT expires_at FROM eoi_core.capability_network_share
		WHERE offer_id=$1 AND to_tenant=$2`, offerID, viewerTenant).Scan(&expires)
	if errors.Is(err, pgx.ErrNoRows) {
		return capability.NetworkOffer{}, false, nil
	}
	if err != nil {
		return capability.NetworkOffer{}, false, err
	}
	if expires.Valid && !expires.Time.After(now) {
		return capability.NetworkOffer{}, false, nil
	}
	return o, true, nil
}

func (s *Service) ShareNetworkOffer(ctx context.Context, offerID, ownerTenant, toTenant, grantedBy string, expires time.Time) (*capability.Share, error) {
	if ownerTenant == "" || toTenant == "" || grantedBy == "" {
		return nil, fmt.Errorf("%w: target tenant and grantor are required", capability.ErrNetwork)
	}
	var owner string
	err := s.pool.QueryRow(ctx, `SELECT owner_tenant FROM eoi_core.capability_network_offer WHERE offer_id=$1`, offerID).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("%w: offer %s not found", capability.ErrNetwork, offerID)
	}
	if err != nil {
		return nil, err
	}
	if owner != ownerTenant {
		return nil, fmt.Errorf("%w: only the owner tenant can share offer %s", capability.ErrNetwork, offerID)
	}
	if toTenant == ownerTenant {
		return nil, fmt.Errorf("%w: owner already sees its own offer", capability.ErrNetwork)
	}
	share := capability.Share{OfferID: offerID, ToTenant: toTenant, GrantedBy: grantedBy, ExpiresAt: expires, CreatedAt: time.Now().UTC()}
	if _, err := s.pool.Exec(ctx, `INSERT INTO eoi_core.capability_network_share
		(offer_id, to_tenant, granted_by, expires_at, created_at) VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (offer_id, to_tenant) DO UPDATE SET
		granted_by=EXCLUDED.granted_by, expires_at=EXCLUDED.expires_at, created_at=EXCLUDED.created_at`,
		offerID, toTenant, grantedBy, nullTimeValue(expires), share.CreatedAt); err != nil {
		return nil, err
	}
	return &share, nil
}

func (s *Service) RevokeNetworkShare(ctx context.Context, offerID, ownerTenant, toTenant string) error {
	var owner string
	err := s.pool.QueryRow(ctx, `SELECT owner_tenant FROM eoi_core.capability_network_offer WHERE offer_id=$1`, offerID).Scan(&owner)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: offer not owned by tenant", capability.ErrNetwork)
		}
		return err
	}
	if owner != ownerTenant {
		return fmt.Errorf("%w: offer not owned by tenant", capability.ErrNetwork)
	}
	_, err = s.pool.Exec(ctx, `DELETE FROM eoi_core.capability_network_share WHERE offer_id=$1 AND to_tenant=$2`, offerID, toTenant)
	return err
}

func scanNetworkOffer(row pgx.Row) (capability.NetworkOffer, error) {
	var o capability.NetworkOffer
	var envRaw []byte
	if err := row.Scan(&o.ID, &o.OwnerTenant, &o.OwnerNodeID, &o.Capability, &o.Name, &envRaw,
		&o.Visibility, &o.Quality, &o.Price, &o.Currency, &o.ContractID, &o.Status, &o.CreatedAt); err != nil {
		return capability.NetworkOffer{}, err
	}
	if err := json.Unmarshal(envRaw, &o.Environments); err != nil {
		return capability.NetworkOffer{}, err
	}
	return o, nil
}

func randomToken() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("challenge-%d", time.Now().UTC().UnixNano())
	}
	return hex.EncodeToString(b)
}

func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}
