package pg

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"eoi/internal/capability"
	"eoi/internal/data"
	"eoi/internal/eep"
	"eoi/internal/governance"
	"eoi/internal/intelligence"
	"eoi/internal/runtime"
)

func (s *Service) PutCapabilityDefinition(ctx context.Context, tenantID string, d capability.Definition) (*capability.Definition, error) {
	if d.ID == "" || d.Name == "" {
		return nil, fmt.Errorf("%w: capability id and name are required", capability.ErrInvalid)
	}
	if d.TargetLevel < 0 || d.TargetLevel > 5 {
		return nil, fmt.Errorf("%w: target_level must be 0..5", capability.ErrInvalid)
	}
	if d.Contract != nil {
		if d.Contract.ID == "" {
			d.Contract.ID = d.ID
		}
		if d.Contract.Capability == "" {
			d.Contract.Capability = d.ID
		}
		if err := d.Contract.Validate(); err != nil {
			return nil, err
		}
	}
	if err := s.EnsureTenant(ctx, tenantID, ""); err != nil {
		return nil, err
	}
	env, _ := json.Marshal(d.Environments)
	contractRaw, _ := json.Marshal(d.Contract)
	if d.Contract == nil {
		contractRaw = []byte("{}")
	}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var oldRaw []byte
		err := tx.QueryRow(ctx, `SELECT contract FROM eoi_core.capability_definition
			WHERE tenant_id=$1 AND capability_id=$2`, tenantID, d.ID).Scan(&oldRaw)
		if err == nil && d.Contract != nil {
			var old capability.Contract
			if json.Unmarshal(oldRaw, &old) == nil && old.ID != "" {
				if _, err := capability.CheckContractCompatibility(old, *d.Contract); err != nil {
					return err
				}
			}
		} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO eoi_core.capability_definition
			(tenant_id, capability_id, name, category, description, risk, environments, target_level, contract)
			VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb,$8,$9::jsonb)
			ON CONFLICT (tenant_id, capability_id) DO UPDATE SET name=EXCLUDED.name, category=EXCLUDED.category,
			description=EXCLUDED.description, risk=EXCLUDED.risk, environments=EXCLUDED.environments,
			target_level=EXCLUDED.target_level, contract=EXCLUDED.contract, updated_at=now()`,
			tenantID, d.ID, d.Name, d.Category, d.Description, d.Risk, env, d.TargetLevel, contractRaw)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (s *Service) ListCapabilityDefinitions(ctx context.Context, tenantID string) ([]capability.Definition, error) {
	out := []capability.Definition{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT capability_id, name, category, description, risk, environments, target_level, contract
			FROM eoi_core.capability_definition WHERE tenant_id=$1 ORDER BY capability_id`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var d capability.Definition
			var env, contractRaw []byte
			if err := rows.Scan(&d.ID, &d.Name, &d.Category, &d.Description, &d.Risk, &env, &d.TargetLevel, &contractRaw); err != nil {
				return err
			}
			_ = json.Unmarshal(env, &d.Environments)
			var contract capability.Contract
			if json.Unmarshal(contractRaw, &contract) == nil && contract.ID != "" {
				d.Contract = &contract
			}
			out = append(out, d)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	if c, ok := s.ActiveModel(tenantID); ok {
		existing := map[string]bool{}
		for _, d := range out {
			existing[d.ID] = true
		}
		for _, d := range c.Package.CapabilityCatalog {
			if !existing[d.ID] {
				out = append(out, capability.Definition{ID: d.ID, Name: d.Name, Category: d.Category, Description: d.Description, Risk: d.Risk, Environments: d.Environments, TargetLevel: d.TargetLevel})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (s *Service) PutCapabilityProvider(ctx context.Context, tenantID string, p capability.Manifest) (*capability.Manifest, error) {
	if p.ID == "" || p.Kind == "" {
		return nil, fmt.Errorf("%w: provider id and kind are required", capability.ErrInvalid)
	}
	if p.Enabled == false {
		// zero-value manifests are enabled by default at the API layer; preserve
		// an explicit disabled provider when the caller sets it through the update path.
	}
	if err := s.EnsureTenant(ctx, tenantID, ""); err != nil {
		return nil, err
	}
	caps, _ := json.Marshal(p.Capabilities)
	env, _ := json.Marshal(p.Environments)
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.capability_provider
			(tenant_id, provider_id, kind, capabilities, environments, risk, quality, cost_per_call, utilization, enabled)
			VALUES ($1,$2,$3,$4::jsonb,$5::jsonb,$6,$7,$8,$9,$10)
			ON CONFLICT (tenant_id, provider_id) DO UPDATE SET kind=EXCLUDED.kind, capabilities=EXCLUDED.capabilities,
			environments=EXCLUDED.environments, risk=EXCLUDED.risk, quality=EXCLUDED.quality,
			cost_per_call=EXCLUDED.cost_per_call, utilization=EXCLUDED.utilization, enabled=EXCLUDED.enabled, updated_at=now()`,
			tenantID, p.ID, p.Kind, caps, env, p.Risk, p.Quality, p.CostPerCall, p.Utilization, p.Enabled)
		if err != nil {
			return err
		}
		// If this provider also has a transport connection, keep the
		// connection's dispatchable capabilities and enabled state in sync.
		// The connection remains authoritative for endpoint and effective
		// enablement; catalog metadata (quality/cost/risk) stays here.
		var hasConnection bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM eoi_core.provider_connection
			WHERE tenant_id=$1 AND provider_id=$2)`, tenantID, p.ID).Scan(&hasConnection); err != nil {
			return err
		}
		if hasConnection {
			if _, err := tx.Exec(ctx, `UPDATE eoi_core.provider_connection
				SET capabilities=$3::jsonb, updated_at=now() WHERE tenant_id=$1 AND provider_id=$2`,
				tenantID, p.ID, caps); err != nil {
				return err
			}
			return syncProviderOfferTx(ctx, tx, tenantID, p.ID)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	p.TenantID = tenantID
	return &p, nil
}

func (s *Service) ListCapabilityProviders(ctx context.Context, tenantID string) ([]capability.Manifest, error) {
	out := []capability.Manifest{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT provider_id, kind, capabilities, environments, risk, quality, cost_per_call, utilization, enabled
			FROM eoi_core.capability_provider WHERE tenant_id=$1 ORDER BY provider_id`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var p capability.Manifest
			var caps, env []byte
			p.TenantID = tenantID
			if err := rows.Scan(&p.ID, &p.Kind, &caps, &env, &p.Risk, &p.Quality, &p.CostPerCall, &p.Utilization, &p.Enabled); err != nil {
				return err
			}
			_ = json.Unmarshal(caps, &p.Capabilities)
			_ = json.Unmarshal(env, &p.Environments)
			out = append(out, p)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	// The execution provider connection is also a capability supply source.
	// Skip rows already projected into the catalog so one provider appears once.
	seen := map[string]bool{}
	for _, p := range out {
		seen[p.ID] = true
	}
	if conns, err := s.Providers(ctx, tenantID); err == nil {
		for _, c := range conns {
			if seen[c.ProviderID] {
				continue
			}
			out = append(out, capability.Manifest{TenantID: tenantID, ID: c.ProviderID, Kind: capability.KindSoftware, Capabilities: c.Capabilities, Enabled: c.Enabled, Quality: 80})
		}
	}
	return out, nil
}

func (s *Service) CapabilityMap(ctx context.Context, tenantID string) (*capability.Map, error) {
	defs, err := s.ListCapabilityDefinitions(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	providers, err := s.ListCapabilityProviders(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	demand := map[string]int{}
	err = TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT capability, count(*) FROM eoi_core.operating_task
			WHERE tenant_id=$1 AND status NOT IN ('completed','cancelled') GROUP BY capability`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c string
			var n int
			if err := rows.Scan(&c, &n); err != nil {
				return err
			}
			demand[c] = n
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	m := capability.BuildMap(tenantID, defs, providers, demand)
	return &m, nil
}

func (s *Service) PutCapabilityScore(ctx context.Context, tenantID, capabilityID string, score int, evidence map[string]any) error {
	if capabilityID == "" || score < 0 || score > 100 {
		return fmt.Errorf("capability and score 0..100 are required")
	}
	raw, _ := json.Marshal(evidence)
	return TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.capability_score (tenant_id, capability_id, score, evidence)
			VALUES ($1,$2,$3,$4::jsonb) ON CONFLICT (tenant_id, capability_id) DO UPDATE SET score=EXCLUDED.score, evidence=EXCLUDED.evidence, updated_at=now()`,
			tenantID, capabilityID, score, raw)
		return err
	})
}

func (s *Service) PutDataContract(ctx context.Context, tenantID string, c data.Contract) (*data.Contract, error) {
	if c.ID == "" || c.Name == "" || c.SystemOfRecord == "" {
		return nil, fmt.Errorf("%w: contract id, name and system_of_record are required", data.ErrInvalid)
	}
	raw, _ := json.Marshal(c.Fields)
	if err := s.EnsureTenant(ctx, tenantID, ""); err != nil {
		return nil, err
	}
	existing, err := s.ListDataContracts(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	for i := range existing {
		if existing[i].ID != c.ID {
			continue
		}
		diff := data.DiffContracts(existing[i], c)
		if !diff.Compatible {
			return nil, fmt.Errorf("%w: contract %s is incompatible: %s", data.ErrInvalid, c.ID, strings.Join(diff.Breaking, "; "))
		}
	}
	err = TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.data_contract (tenant_id, contract_id, name, system_of_record, classification, fields)
			VALUES ($1,$2,$3,$4,$5,$6::jsonb) ON CONFLICT (tenant_id, contract_id) DO UPDATE SET name=EXCLUDED.name,
			system_of_record=EXCLUDED.system_of_record, classification=EXCLUDED.classification, fields=EXCLUDED.fields`,
			tenantID, c.ID, c.Name, c.SystemOfRecord, c.Classification, raw)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (s *Service) ListDataContracts(ctx context.Context, tenantID string) ([]data.Contract, error) {
	out := []data.Contract{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT contract_id, name, system_of_record, classification, fields FROM eoi_core.data_contract WHERE tenant_id=$1 ORDER BY contract_id`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c data.Contract
			var raw []byte
			if err := rows.Scan(&c.ID, &c.Name, &c.SystemOfRecord, &c.Classification, &raw); err != nil {
				return err
			}
			_ = json.Unmarshal(raw, &c.Fields)
			out = append(out, c)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) CreateDataConnector(ctx context.Context, tenantID string, c data.Connector, auth string) (*data.Connector, error) {
	if c.ID == "" || c.Name == "" {
		return nil, fmt.Errorf("%w: connector id and name are required", data.ErrInvalid)
	}
	c.TenantID = tenantID
	if c.Kind == "" {
		c.Kind = "http_json"
	}
	if c.Method == "" {
		c.Method = http.MethodGet
	}
	c.Direction = "inbound"
	c.Enabled = true
	if err := c.Validate(); err != nil {
		return nil, err
	}
	authCipher, authKey := "", ""
	if strings.TrimSpace(auth) != "" {
		if s.kms == nil {
			return nil, fmt.Errorf("KMS is not configured")
		}
		var err error
		authCipher, authKey, err = s.kms.Encrypt(ctx, []byte(auth), dataAAD(tenantID, c.ID))
		if err != nil {
			return nil, err
		}
	}
	mapping, _ := json.Marshal(c.Mapping)
	if err := s.EnsureTenant(ctx, tenantID, ""); err != nil {
		return nil, err
	}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.data_connector
			(tenant_id, connector_id, name, kind, url, method, mapping, direction, auth_ciphertext, auth_key_id, enabled)
			VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb,$8,$9,$10,true)
			ON CONFLICT (tenant_id, connector_id) DO UPDATE SET name=EXCLUDED.name, url=EXCLUDED.url, method=EXCLUDED.method,
			mapping=EXCLUDED.mapping, auth_ciphertext=EXCLUDED.auth_ciphertext, auth_key_id=EXCLUDED.auth_key_id, updated_at=now()`,
			tenantID, c.ID, c.Name, c.Kind, c.URL, c.Method, mapping, c.Direction, authCipher, authKey)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (s *Service) ListDataConnectors(ctx context.Context, tenantID string) ([]data.Connector, error) {
	out := []data.Connector{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT connector_id, name, kind, url, method, mapping, direction, enabled FROM eoi_core.data_connector WHERE tenant_id=$1 ORDER BY connector_id`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c data.Connector
			var mapping []byte
			c.TenantID = tenantID
			if err := rows.Scan(&c.ID, &c.Name, &c.Kind, &c.URL, &c.Method, &mapping, &c.Direction, &c.Enabled); err != nil {
				return err
			}
			_ = json.Unmarshal(mapping, &c.Mapping)
			out = append(out, c)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) SyncDataConnector(ctx context.Context, tenantID, connectorID, contractID string) (*data.SyncResult, error) {
	var connector data.Connector
	var authCipher, authKey string
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var mapping []byte
		if err := tx.QueryRow(ctx, `SELECT connector_id, name, kind, url, method, mapping, direction, auth_ciphertext, auth_key_id, enabled
			FROM eoi_core.data_connector WHERE tenant_id=$1 AND connector_id=$2`, tenantID, connectorID).
			Scan(&connector.ID, &connector.Name, &connector.Kind, &connector.URL, &connector.Method, &mapping, &connector.Direction, &authCipher, &authKey, &connector.Enabled); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: connector %s", runtime.ErrNotFound, connectorID)
			}
			return err
		}
		_ = json.Unmarshal(mapping, &connector.Mapping)
		connector.TenantID = tenantID
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !connector.Enabled {
		return nil, fmt.Errorf("connector %s is disabled", connectorID)
	}
	if authCipher != "" {
		if s.kms == nil {
			return nil, fmt.Errorf("KMS is not configured")
		}
		plain, err := s.kms.Decrypt(ctx, authCipher, authKey, dataAAD(tenantID, connectorID))
		if err != nil {
			return nil, err
		}
		connector.Auth = string(plain)
		if connector.Kind != "postgres" {
			connector.Headers = map[string]string{"Authorization": string(plain)}
		}
	}
	var items []map[string]any
	var result data.SyncResult
	var syncErr error
	if connector.Kind == "postgres" {
		items, result, syncErr = s.syncPostgresConnector(ctx, connector)
	} else {
		items, result, syncErr = connector.Sync(ctx, nil)
	}
	if syncErr != nil {
		_ = s.saveSyncRun(ctx, tenantID, connectorID, result)
		return &result, syncErr
	}
	var contract *data.Contract
	if contractID != "" {
		contracts, err := s.ListDataContracts(ctx, tenantID)
		if err != nil {
			return nil, err
		}
		for i := range contracts {
			if contracts[i].ID == contractID {
				contract = &contracts[i]
				break
			}
		}
		if contract == nil {
			return nil, fmt.Errorf("%w: contract %s", runtime.ErrNotFound, contractID)
		}
		for _, item := range items {
			if err := contract.Validate(item); err != nil {
				result.Status = "failed"
				result.Error = err.Error()
				result.FinishedAt = time.Now().UTC()
				_ = s.saveSyncRun(ctx, tenantID, connectorID, result)
				return &result, err
			}
		}
	}
	if contract != nil {
		quality := data.Profile(items, *contract)
		result.Quality = &quality
	}
	if err := s.saveSnapshots(ctx, tenantID, connectorID, contractID, items); err != nil {
		result.Status = "failed"
		result.Error = err.Error()
		result.FinishedAt = time.Now().UTC()
		_ = s.saveSyncRun(ctx, tenantID, connectorID, result)
		return &result, err
	}
	result.Status = "completed"
	result.FinishedAt = time.Now().UTC()
	if err := s.saveSyncRun(ctx, tenantID, connectorID, result); err != nil {
		return &result, err
	}
	return &result, nil
}

func (s *Service) saveSnapshots(ctx context.Context, tenantID, connectorID, contractID string, items []map[string]any) error {
	return TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM eoi_core.data_snapshot WHERE tenant_id=$1 AND connector_id=$2`, tenantID, connectorID); err != nil {
			return err
		}
		for i, item := range items {
			raw, _ := json.Marshal(item)
			if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.data_snapshot (tenant_id, connector_id, contract_id, row_no, payload) VALUES ($1,$2,$3,$4,$5::jsonb)`, tenantID, connectorID, contractID, i+1, raw); err != nil {
				return err
			}
		}
		return nil
	})
}

// ListDataSnapshots returns the most recent synced rows for a connector. It is
// the read side used by pilot promotion to turn source records into model
// entities without exposing the connector auth.
func (s *Service) ListDataSnapshots(ctx context.Context, tenantID, connectorID string) ([]map[string]any, error) {
	out := []map[string]any{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT payload FROM eoi_core.data_snapshot
			WHERE tenant_id=$1 AND connector_id=$2 ORDER BY row_no`, tenantID, connectorID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			if err := rows.Scan(&raw); err != nil {
				return err
			}
			item := map[string]any{}
			if err := json.Unmarshal(raw, &item); err != nil {
				return err
			}
			out = append(out, item)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) saveSyncRun(ctx context.Context, tenantID, connectorID string, result data.SyncResult) error {
	finished := result.FinishedAt
	return TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.data_sync_run (tenant_id, run_id, connector_id, status, records, error, started_at, finished_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
			tenantID, "sync-"+randomID(), connectorID, result.Status, result.Records, result.Error, result.StartedAt, finished)
		return err
	})
}

func (s *Service) ListDataSyncRuns(ctx context.Context, tenantID string, limit int) ([]data.SyncResult, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	out := []data.SyncResult{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT connector_id, status, records, error, started_at, finished_at FROM eoi_core.data_sync_run WHERE tenant_id=$1 ORDER BY started_at DESC LIMIT $2`, tenantID, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r data.SyncResult
			var finished *time.Time
			if err := rows.Scan(&r.ConnectorID, &r.Status, &r.Records, &r.Error, &r.StartedAt, &finished); err != nil {
				return err
			}
			if finished != nil {
				r.FinishedAt = *finished
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) DataLineage(ctx context.Context, tenantID string) (*data.Lineage, error) {
	contracts, err := s.ListDataContracts(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	connectors, err := s.ListDataConnectors(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	runs, err := s.ListDataSyncRuns(ctx, tenantID, 100)
	if err != nil {
		return nil, err
	}
	lineage := data.BuildLineage(tenantID, contracts, connectors, runs)
	return &lineage, nil
}

func (s *Service) DataAccess(ctx context.Context, tenantID, actorID string, roles []string, req data.AccessRequest) (*data.AccessDecision, error) {
	if req.ID == "" || req.Purpose == "" || req.Contract == "" {
		return nil, fmt.Errorf("%w: request id, purpose and contract are required", data.ErrInvalid)
	}
	req.TenantID = tenantID
	req.ActorID = actorID
	if req.Classification == "" {
		req.Classification = "internal"
	}
	roleAllowed, err := s.Allowed(ctx, tenantID, roles, "data.read")
	if err != nil {
		return nil, err
	}
	policyDecision, err := s.DecidePolicy(ctx, tenantID, actorID, roles, "data.read", "contract:"+req.Contract, req.Classification, []string{req.Classification}, "business")
	if err != nil {
		return nil, err
	}
	trust, err := s.TrustScore(ctx, tenantID, actorID)
	if err != nil {
		return nil, err
	}
	d := data.Decide(req, roleAllowed && policyDecision.Allowed, roles, trust >= 70)
	if !policyDecision.Allowed {
		d.Allowed = false
		d.Reason = policyDecision.Reason
	} else if !roleAllowed {
		d.Allowed = false
		d.Reason = "role cannot read this contract"
	}
	raw, _ := json.Marshal(req.Fields)
	masked, _ := json.Marshal(d.Masked)
	err = TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.data_access_request
			(tenant_id, request_id, actor_id, purpose, contract_id, fields, classification, allowed, reason, masked)
			VALUES ($1,$2,$3,$4,$5,$6::jsonb,$7,$8,$9,$10::jsonb)`,
			tenantID, req.ID, actorID, req.Purpose, req.Contract, raw, req.Classification, d.Allowed, d.Reason, masked)
		return err
	})
	if err != nil {
		return nil, err
	}
	d.At = time.Now().UTC().Format(time.RFC3339)
	return &d, nil
}

type AgentProfile struct {
	TenantID    string    `json:"tenant_id"`
	AgentID     string    `json:"agent_id"`
	Name        string    `json:"name"`
	Model       string    `json:"model"`
	Tools       []string  `json:"tools"`
	MaxSteps    int       `json:"max_steps"`
	BudgetCents int64     `json:"budget_cents"`
	Risk        string    `json:"risk"`
	Enabled     bool      `json:"enabled"`
	CreatedAt   time.Time `json:"created_at"`
}

type AgentRun struct {
	TenantID   string                  `json:"tenant_id"`
	RunID      string                  `json:"run_id"`
	AgentID    string                  `json:"agent_id"`
	Goal       string                  `json:"goal"`
	Status     string                  `json:"status"`
	Steps      []intelligence.ToolCall `json:"steps"`
	CostCents  int64                   `json:"cost_cents"`
	Error      string                  `json:"error,omitempty"`
	Outcome    string                  `json:"outcome,omitempty"`
	StartedAt  time.Time               `json:"started_at"`
	FinishedAt *time.Time              `json:"finished_at,omitempty"`
}

func (s *Service) PutAgentProfile(ctx context.Context, tenantID string, p AgentProfile) (*AgentProfile, error) {
	if p.AgentID == "" || p.Name == "" {
		return nil, fmt.Errorf("agent id and name are required")
	}
	if p.MaxSteps <= 0 || p.MaxSteps > 100 || p.BudgetCents < 0 {
		return nil, fmt.Errorf("max_steps must be 1..100 and budget non-negative")
	}
	if err := s.EnsureTenant(ctx, tenantID, ""); err != nil {
		return nil, err
	}
	tools, _ := json.Marshal(p.Tools)
	p.TenantID = tenantID
	p.Enabled = true
	p.CreatedAt = time.Now().UTC()
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.agent_profile (tenant_id, agent_id, name, model, tools, max_steps, budget_cents, risk, enabled)
			VALUES ($1,$2,$3,$4,$5::jsonb,$6,$7,$8,true)
			ON CONFLICT (tenant_id, agent_id) DO UPDATE SET name=EXCLUDED.name, model=EXCLUDED.model, tools=EXCLUDED.tools,
			max_steps=EXCLUDED.max_steps, budget_cents=EXCLUDED.budget_cents, risk=EXCLUDED.risk, enabled=true, updated_at=now()`,
			tenantID, p.AgentID, p.Name, p.Model, tools, p.MaxSteps, p.BudgetCents, p.Risk)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Service) ListAgentProfiles(ctx context.Context, tenantID string) ([]AgentProfile, error) {
	out := []AgentProfile{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT agent_id, name, model, tools, max_steps, budget_cents, risk, enabled, created_at FROM eoi_core.agent_profile WHERE tenant_id=$1 ORDER BY agent_id`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var p AgentProfile
			var tools []byte
			p.TenantID = tenantID
			if err := rows.Scan(&p.AgentID, &p.Name, &p.Model, &tools, &p.MaxSteps, &p.BudgetCents, &p.Risk, &p.Enabled, &p.CreatedAt); err != nil {
				return err
			}
			_ = json.Unmarshal(tools, &p.Tools)
			out = append(out, p)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) StartAgentRun(ctx context.Context, tenantID, agentID, goal string) (*AgentRun, error) {
	var profile AgentProfile
	profiles, err := s.ListAgentProfiles(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	for _, p := range profiles {
		if p.AgentID == agentID {
			profile = p
			break
		}
	}
	if profile.AgentID == "" || !profile.Enabled {
		return nil, fmt.Errorf("agent %s is unavailable", agentID)
	}
	if goal == "" {
		return nil, fmt.Errorf("goal is required")
	}
	run := &AgentRun{TenantID: tenantID, RunID: "run-" + randomID(), AgentID: agentID, Goal: goal, Status: "running", StartedAt: time.Now().UTC()}
	err = TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.agent_run (tenant_id, run_id, agent_id, goal, status, steps, cost_cents, started_at)
			VALUES ($1,$2,$3,$4,$5,'[]'::jsonb,0,$6)`, tenantID, run.RunID, agentID, goal, run.Status, run.StartedAt)
		return err
	})
	if err != nil {
		return nil, err
	}
	return run, nil
}

func (s *Service) RecordAgentStep(ctx context.Context, tenantID, runID string, step intelligence.ToolCall) (*AgentRun, error) {
	var run AgentRun
	var profile AgentProfile
	profiles, err := s.ListAgentProfiles(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	err = TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var steps []byte
		err := tx.QueryRow(ctx, `SELECT run_id, agent_id, goal, status, steps, cost_cents, error, started_at, finished_at FROM eoi_core.agent_run WHERE tenant_id=$1 AND run_id=$2 FOR UPDATE`, tenantID, runID).
			Scan(&run.RunID, &run.AgentID, &run.Goal, &run.Status, &steps, &run.CostCents, &run.Error, &run.StartedAt, &run.FinishedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: agent run %s", runtime.ErrNotFound, runID)
		}
		if err != nil {
			return err
		}
		_ = json.Unmarshal(steps, &run.Steps)
		if run.Status != "running" {
			return fmt.Errorf("agent run is %s", run.Status)
		}
		for _, p := range profiles {
			if p.AgentID == run.AgentID {
				profile = p
				break
			}
		}
		if profile.AgentID == "" || !profile.Enabled {
			return fmt.Errorf("agent profile %s is unavailable", run.AgentID)
		}
		if !containsString(profile.Tools, step.Tool) {
			return fmt.Errorf("tool %s is not allowed", step.Tool)
		}
		if len(run.Steps) >= profile.MaxSteps {
			return fmt.Errorf("agent max steps reached")
		}
		if run.CostCents+step.CostCents > profile.BudgetCents {
			return fmt.Errorf("agent budget exceeded")
		}
		step.Index = len(run.Steps) + 1
		if step.At.IsZero() {
			step.At = time.Now().UTC()
		}
		run.Steps = append(run.Steps, step)
		run.CostCents += step.CostCents
		raw, _ := json.Marshal(run.Steps)
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.agent_run SET steps=$1::jsonb, cost_cents=$2, updated_at=now() WHERE tenant_id=$3 AND run_id=$4`, raw, run.CostCents, tenantID, runID); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &run, nil
}

func (s *Service) FinishAgentRun(ctx context.Context, tenantID, runID, status string) (*AgentRun, error) {
	return s.FinishAgentRunWithOutcome(ctx, tenantID, runID, status, "")
}

// FinishAgentRunWithOutcome records why an autonomous run stopped, so the
// decision is auditable instead of being inferred from the step list.
func (s *Service) FinishAgentRunWithOutcome(ctx context.Context, tenantID, runID, status, outcome string) (*AgentRun, error) {
	if status != "completed" && status != "failed" && status != "cancelled" {
		return nil, fmt.Errorf("invalid finish status %s", status)
	}
	var run AgentRun
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var steps []byte
		err := tx.QueryRow(ctx, `SELECT run_id, agent_id, goal, status, steps, cost_cents, error, outcome, started_at, finished_at FROM eoi_core.agent_run WHERE tenant_id=$1 AND run_id=$2 FOR UPDATE`, tenantID, runID).
			Scan(&run.RunID, &run.AgentID, &run.Goal, &run.Status, &steps, &run.CostCents, &run.Error, &run.Outcome, &run.StartedAt, &run.FinishedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: agent run %s", runtime.ErrNotFound, runID)
		}
		if err != nil {
			return err
		}
		if run.Status != "running" {
			return fmt.Errorf("agent run is %s", run.Status)
		}
		_ = json.Unmarshal(steps, &run.Steps)
		now := time.Now().UTC()
		run.Status = status
		run.Outcome = outcome
		if status == "failed" && outcome != "" {
			run.Error = outcome
		}
		run.FinishedAt = &now
		_, err = tx.Exec(ctx, `UPDATE eoi_core.agent_run SET status=$1, outcome=$2, finished_at=$3,
			error = CASE WHEN $1='failed' AND $2<>'' THEN $2 ELSE error END, updated_at=now()
			WHERE tenant_id=$4 AND run_id=$5`, status, outcome, now, tenantID, runID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &run, nil
}

func (s *Service) ListAgentRuns(ctx context.Context, tenantID string, limit int) ([]AgentRun, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	out := []AgentRun{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT run_id, agent_id, goal, status, steps, cost_cents, error, started_at, finished_at
			FROM eoi_core.agent_run WHERE tenant_id=$1 ORDER BY started_at DESC LIMIT $2`, tenantID, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r AgentRun
			var steps []byte
			r.TenantID = tenantID
			if err := rows.Scan(&r.RunID, &r.AgentID, &r.Goal, &r.Status, &steps, &r.CostCents, &r.Error, &r.StartedAt, &r.FinishedAt); err != nil {
				return err
			}
			_ = json.Unmarshal(steps, &r.Steps)
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) SaveAgentProposal(ctx context.Context, tenantID string, p intelligence.Proposal) (*intelligence.Proposal, error) {
	if p.ID == "" || p.Capability == "" || p.EntityType == "" || p.EntityID == "" || p.Command == "" {
		return nil, fmt.Errorf("%w: incomplete proposal", intelligence.ErrProposal)
	}
	p.TenantID = tenantID
	p.Status = "proposed"
	if p.Actor.Kind == "agent" {
		if err := intelligence.ValidateAccountableOwner(p.AccountableOwner); err != nil {
			return nil, fmt.Errorf("%w: agent proposal requires an accountable natural person: %v", intelligence.ErrProposal, err)
		}
	}
	p.CreatedAt = time.Now().UTC()
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.agent_proposal
			(tenant_id, proposal_id, agent_id, actor_id, actor_kind, capability, entity_type, entity_id, command, rationale, accountable_owner, status)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
			tenantID, p.ID, p.Actor.ID, p.Actor.ID, p.Actor.Kind, p.Capability, p.EntityType, p.EntityID, p.Command, p.Rationale, p.AccountableOwner, p.Status)
		if uniqueViolation(err) {
			return fmt.Errorf("proposal %s already exists", p.ID)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Service) ListAgentProposals(ctx context.Context, tenantID string, limit int) ([]intelligence.Proposal, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	out := []intelligence.Proposal{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT proposal_id, agent_id, actor_kind, capability, entity_type, entity_id, command, rationale, accountable_owner, status, created_at
			FROM eoi_core.agent_proposal WHERE tenant_id=$1 ORDER BY created_at DESC LIMIT $2`, tenantID, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var p intelligence.Proposal
			p.TenantID = tenantID
			if err := rows.Scan(&p.ID, &p.Actor.ID, &p.Actor.Kind, &p.Capability, &p.EntityType, &p.EntityID, &p.Command, &p.Rationale, &p.AccountableOwner, &p.Status, &p.CreatedAt); err != nil {
				return err
			}
			p.Actor.TenantID = tenantID
			out = append(out, p)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) ExecuteAgentProposal(ctx context.Context, tenantID, proposalID, grantID string) (*eep.Result, error) {
	var p intelligence.Proposal
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var actorID, actorKind string
		err := tx.QueryRow(ctx, `SELECT proposal_id, actor_id, actor_kind, capability, entity_type, entity_id, command, rationale, accountable_owner, status
			FROM eoi_core.agent_proposal WHERE tenant_id=$1 AND proposal_id=$2`, tenantID, proposalID).
			Scan(&p.ID, &actorID, &actorKind, &p.Capability, &p.EntityType, &p.EntityID, &p.Command, &p.Rationale, &p.AccountableOwner, &p.Status)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: proposal %s", runtime.ErrNotFound, proposalID)
		}
		if err != nil {
			return err
		}
		p.TenantID = tenantID
		p.Actor = governance.Identity{TenantID: tenantID, ID: actorID, Kind: actorKind}
		if p.Actor.Kind == "agent" {
			if err := intelligence.ValidateAccountableOwner(p.AccountableOwner); err != nil {
				return fmt.Errorf("%w: proposal %s lacks accountable owner: %v", intelligence.ErrProposal, proposalID, err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if p.Status != "proposed" {
		return nil, fmt.Errorf("proposal is %s", p.Status)
	}
	res, err := s.Execute(ctx, eep.Request{
		ID: "proposal:" + p.ID, TenantID: tenantID, Actor: p.Actor, GrantID: grantID,
		Capability: p.Capability, EntityType: p.EntityType, EntityID: p.EntityID, Command: p.Command,
	})
	if err != nil {
		return nil, err
	}
	_ = TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE eoi_core.agent_proposal SET status='executed' WHERE tenant_id=$1 AND proposal_id=$2`, tenantID, proposalID)
		return err
	})
	return res, nil
}

func dataAAD(tenantID, connectorID string) string {
	return tenantID + "|connector|" + connectorID
}

func containsString(items []string, value string) bool {
	for _, item := range items {
		if item == value {
			return true
		}
	}
	return false
}

func (s *Service) PutPolicyRule(ctx context.Context, tenantID string, p governance.PolicyRule) (*governance.PolicyRule, error) {
	if p.ID == "" || p.Name == "" || (p.Effect != "allow" && p.Effect != "deny") {
		return nil, fmt.Errorf("policy id, name and effect allow/deny are required")
	}
	roles, _ := json.Marshal(p.Roles)
	perms, _ := json.Marshal(p.Permissions)
	classes, _ := json.Marshal(p.DataClasses)
	envs, _ := json.Marshal(p.Environments)
	if err := s.EnsureTenant(ctx, tenantID, ""); err != nil {
		return nil, err
	}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.policy_rule
			(tenant_id, policy_id, name, effect, roles, permissions, risk, data_classes, min_trust, environments, enabled)
			VALUES ($1,$2,$3,$4,$5::jsonb,$6::jsonb,$7,$8::jsonb,$9,$10::jsonb,true)
			ON CONFLICT (tenant_id, policy_id) DO UPDATE SET name=EXCLUDED.name, effect=EXCLUDED.effect,
			roles=EXCLUDED.roles, permissions=EXCLUDED.permissions, risk=EXCLUDED.risk, data_classes=EXCLUDED.data_classes,
			min_trust=EXCLUDED.min_trust, environments=EXCLUDED.environments, enabled=true`,
			tenantID, p.ID, p.Name, p.Effect, roles, perms, p.Risk, classes, p.MinTrust, envs)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Service) ListPolicyRules(ctx context.Context, tenantID string) ([]governance.PolicyRule, error) {
	out := []governance.PolicyRule{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT policy_id, name, effect, roles, permissions, risk, data_classes, min_trust, environments
			FROM eoi_core.policy_rule WHERE tenant_id=$1 AND enabled ORDER BY policy_id`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var p governance.PolicyRule
			var roles, perms, classes, envs []byte
			if err := rows.Scan(&p.ID, &p.Name, &p.Effect, &roles, &perms, &p.Risk, &classes, &p.MinTrust, &envs); err != nil {
				return err
			}
			_ = json.Unmarshal(roles, &p.Roles)
			_ = json.Unmarshal(perms, &p.Permissions)
			_ = json.Unmarshal(classes, &p.DataClasses)
			_ = json.Unmarshal(envs, &p.Environments)
			out = append(out, p)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) DecidePolicy(ctx context.Context, tenantID, actorID string, roles []string, permission, resource, risk string, dataClasses []string, environment string) (*governance.Decision, error) {
	rules, err := s.ListPolicyRules(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	trust, err := s.TrustScore(ctx, tenantID, actorID)
	if err != nil {
		return nil, err
	}
	d := governance.NewPolicyEngine(rules...).Decide(governance.Identity{TenantID: tenantID, ID: actorID, Roles: roles}, governance.PolicyInput{
		Permission: permission, Resource: resource, Risk: risk, Environment: environment, DataClasses: dataClasses, Trust: trust,
	})
	err = s.appendPolicyDecision(ctx, tenantID, actorID, permission, resource, risk, d)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (s *Service) appendPolicyDecision(ctx context.Context, tenantID, actorID, permission, resource, risk string, d governance.Decision) error {
	return TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.policy_decision
			(tenant_id, seq, actor_id, permission, resource, risk, allowed, reason, policy_id)
			VALUES ($1, (SELECT COALESCE(MAX(seq),0)+1 FROM eoi_core.policy_decision WHERE tenant_id=$1), $2,$3,$4,$5,$6,$7,$8)`,
			tenantID, actorID, permission, resource, risk, d.Allowed, d.Reason, d.Policy)
		return err
	})
}

func (s *Service) PolicyDecisions(ctx context.Context, tenantID string, limit int) ([]map[string]any, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	out := []map[string]any{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT seq, actor_id, permission, resource, risk, allowed, reason, policy_id, at
			FROM eoi_core.policy_decision WHERE tenant_id=$1 ORDER BY seq DESC LIMIT $2`, tenantID, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var seq int64
			var actorID, permission, resource, risk, reason, policyID string
			var allowed bool
			var at time.Time
			if err := rows.Scan(&seq, &actorID, &permission, &resource, &risk, &allowed, &reason, &policyID, &at); err != nil {
				return err
			}
			out = append(out, map[string]any{"seq": seq, "actor_id": actorID, "permission": permission, "resource": resource, "risk": risk, "allowed": allowed, "reason": reason, "policy_id": policyID, "at": at})
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) PutRisk(ctx context.Context, tenantID, riskID, title, category, level, owner, status, mitigation string) error {
	if riskID == "" || title == "" {
		return fmt.Errorf("risk id and title are required")
	}
	return TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.risk_record (tenant_id, risk_id, title, category, level, owner, status, mitigation)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
			ON CONFLICT (tenant_id, risk_id) DO UPDATE SET title=EXCLUDED.title, category=EXCLUDED.category,
			level=EXCLUDED.level, owner=EXCLUDED.owner, status=EXCLUDED.status, mitigation=EXCLUDED.mitigation, updated_at=now()`,
			tenantID, riskID, title, category, level, owner, status, mitigation)
		return err
	})
}

func (s *Service) ListRisks(ctx context.Context, tenantID string) ([]map[string]any, error) {
	out := []map[string]any{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT risk_id, title, category, level, owner, status, mitigation, created_at, updated_at
			FROM eoi_core.risk_record WHERE tenant_id=$1 ORDER BY level DESC, risk_id`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id, title, category, level, owner, status, mitigation string
			var created, updated time.Time
			if err := rows.Scan(&id, &title, &category, &level, &owner, &status, &mitigation, &created, &updated); err != nil {
				return err
			}
			out = append(out, map[string]any{"id": id, "title": title, "category": category, "level": level, "owner": owner, "status": status, "mitigation": mitigation, "created_at": created, "updated_at": updated})
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) PutTrustScore(ctx context.Context, tenantID, actorID string, score int, evidence map[string]any) error {
	if actorID == "" || score < 0 || score > 100 {
		return fmt.Errorf("actor and score 0..100 are required")
	}
	raw, _ := json.Marshal(evidence)
	return TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.trust_score (tenant_id, actor_id, score, evidence) VALUES ($1,$2,$3,$4::jsonb)
			ON CONFLICT (tenant_id, actor_id) DO UPDATE SET score=EXCLUDED.score, evidence=EXCLUDED.evidence, updated_at=now()`,
			tenantID, actorID, score, raw)
		return err
	})
}

func (s *Service) TrustScore(ctx context.Context, tenantID, actorID string) (int, error) {
	score := 50
	if actorID == "" {
		return score, nil
	}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT score FROM eoi_core.trust_score WHERE tenant_id=$1 AND actor_id=$2`, tenantID, actorID).Scan(&score)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
	return score, err
}

func (s *Service) PutApproval(ctx context.Context, tenantID, approvalID, subject, permission, approverID string, approved bool) error {
	if approvalID == "" || subject == "" || permission == "" || approverID == "" {
		return fmt.Errorf("approval id, subject, permission and approver are required")
	}
	return TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		status := "pending"
		if approved {
			status = "approved"
		}
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.approval_record (tenant_id, approval_id, subject, permission, approver_id, approved, status)
			VALUES ($1,$2,$3,$4,$5,$6,$7) ON CONFLICT (tenant_id, approval_id) DO UPDATE SET approved=EXCLUDED.approved, status=EXCLUDED.status`,
			tenantID, approvalID, subject, permission, approverID, approved, status)
		return err
	})
}

func (s *Service) DecideApproval(ctx context.Context, tenantID, approvalID, approverID string, approved bool) (map[string]any, error) {
	if approvalID == "" || approverID == "" {
		return nil, fmt.Errorf("approval id and approver are required")
	}
	out := map[string]any{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var subject, permission string
		if err := tx.QueryRow(ctx, `SELECT subject, permission FROM eoi_core.approval_record
			WHERE tenant_id=$1 AND approval_id=$2`, tenantID, approvalID).Scan(&subject, &permission); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: approval %s", runtime.ErrNotFound, approvalID)
			}
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.approval_record SET approver_id=$1, approved=$2, status=$3
			WHERE tenant_id=$4 AND approval_id=$5`, approverID, approved, decisionStatus(approved), tenantID, approvalID); err != nil {
			return err
		}
		out = map[string]any{"id": approvalID, "subject": subject, "permission": permission,
			"approver_id": approverID, "approved": approved, "status": decisionStatus(approved)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func approvalStatus(approved bool) string {
	if approved {
		return "approved"
	}
	return "pending"
}

func decisionStatus(approved bool) string {
	if approved {
		return "approved"
	}
	return "rejected"
}

func (s *Service) ListApprovals(ctx context.Context, tenantID string) ([]map[string]any, error) {
	out := []map[string]any{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT approval_id, subject, permission, approver_id, approved, status, created_at FROM eoi_core.approval_record WHERE tenant_id=$1 ORDER BY created_at DESC`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id, subject, permission, approver, status string
			var approved bool
			var at time.Time
			if err := rows.Scan(&id, &subject, &permission, &approver, &approved, &status, &at); err != nil {
				return err
			}
			out = append(out, map[string]any{"id": id, "subject": subject, "permission": permission, "approver_id": approver, "approved": approved, "status": status, "created_at": at})
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) PutDelegation(ctx context.Context, tenantID, delegationID, fromActor, toActor string, permissions []string, expiresAt *time.Time) error {
	if delegationID == "" || fromActor == "" || toActor == "" || len(permissions) == 0 {
		return fmt.Errorf("delegation id, actors and permissions are required")
	}
	raw, _ := json.Marshal(permissions)
	return TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.delegation_grant (tenant_id, delegation_id, from_actor, to_actor, permissions, expires_at)
			VALUES ($1,$2,$3,$4,$5::jsonb,$6) ON CONFLICT (tenant_id, delegation_id) DO UPDATE SET permissions=EXCLUDED.permissions, expires_at=EXCLUDED.expires_at`,
			tenantID, delegationID, fromActor, toActor, raw, expiresAt)
		return err
	})
}

func (s *Service) ListDelegations(ctx context.Context, tenantID string) ([]map[string]any, error) {
	out := []map[string]any{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT delegation_id, from_actor, to_actor, permissions, expires_at, created_at FROM eoi_core.delegation_grant WHERE tenant_id=$1 ORDER BY created_at DESC`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id, from, to string
			var raw []byte
			var expires *time.Time
			var created time.Time
			if err := rows.Scan(&id, &from, &to, &raw, &expires, &created); err != nil {
				return err
			}
			var perms []string
			_ = json.Unmarshal(raw, &perms)
			out = append(out, map[string]any{"id": id, "from_actor": from, "to_actor": to, "permissions": perms, "expires_at": expires, "created_at": created})
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) decidePolicyTx(ctx context.Context, tx pgx.Tx, tenantID string, actor governance.Identity, permission, resource, risk string, dataClasses []string, env string) (governance.Decision, error) {
	rules, err := s.listPolicyRulesTx(ctx, tx, tenantID)
	if err != nil {
		return governance.Decision{}, err
	}
	var trust int
	if err := tx.QueryRow(ctx, `SELECT score FROM eoi_core.trust_score WHERE tenant_id=$1 AND actor_id=$2`, tenantID, actor.ID).Scan(&trust); err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return governance.Decision{}, err
		}
		trust = 50
	}
	d := governance.NewPolicyEngine(rules...).Decide(actor, governance.PolicyInput{Permission: permission, Risk: risk, Resource: resource, DataClasses: dataClasses, Environment: env, Trust: trust})
	if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.policy_decision
		(tenant_id, seq, actor_id, permission, resource, risk, allowed, reason, policy_id)
		VALUES ($1, (SELECT COALESCE(MAX(seq),0)+1 FROM eoi_core.policy_decision WHERE tenant_id=$1), $2,$3,$4,$5,$6,$7,$8)`,
		tenantID, actor.ID, permission, resource, risk, d.Allowed, d.Reason, d.Policy); err != nil {
		return governance.Decision{}, err
	}
	return d, nil
}

func (s *Service) listPolicyRulesTx(ctx context.Context, tx pgx.Tx, tenantID string) ([]governance.PolicyRule, error) {
	rows, err := tx.Query(ctx, `SELECT policy_id, name, effect, roles, permissions, risk, data_classes, min_trust, environments
		FROM eoi_core.policy_rule WHERE tenant_id=$1 AND enabled ORDER BY policy_id`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []governance.PolicyRule{}
	for rows.Next() {
		var p governance.PolicyRule
		var roles, perms, classes, envs []byte
		if err := rows.Scan(&p.ID, &p.Name, &p.Effect, &roles, &perms, &p.Risk, &classes, &p.MinTrust, &envs); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(roles, &p.Roles)
		_ = json.Unmarshal(perms, &p.Permissions)
		_ = json.Unmarshal(classes, &p.DataClasses)
		_ = json.Unmarshal(envs, &p.Environments)
		out = append(out, p)
	}
	return out, rows.Err()
}
