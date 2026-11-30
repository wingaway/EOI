package pg

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"eoi/internal/billing"
	"eoi/internal/capability"
	"eoi/internal/governance"
	"eoi/internal/kms"
	"eoi/internal/provider"
	"eoi/internal/runtime"
)

type PublicProvider struct {
	TenantID     string    `json:"tenant_id"`
	ProviderID   string    `json:"provider_id"`
	Kind         string    `json:"kind"`
	Endpoint     string    `json:"endpoint"`
	Capabilities []string  `json:"capabilities"`
	Enabled      bool      `json:"enabled"`
	HasAuth      bool      `json:"has_auth"`
	HasHMAC      bool      `json:"has_hmac"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type ProviderJob struct {
	TenantID       string          `json:"tenant_id"`
	JobID          string          `json:"job_id"`
	RequestID      string          `json:"request_id"`
	ProviderID     string          `json:"provider_id"`
	Capability     string          `json:"capability"`
	Payload        json.RawMessage `json:"payload"`
	Status         string          `json:"status"`
	Attempts       int             `json:"attempts"`
	MaxAttempts    int             `json:"max_attempts"`
	NextAttemptAt  time.Time       `json:"next_attempt_at"`
	LastError      string          `json:"last_error"`
	ResponseStatus *int            `json:"response_status,omitempty"`
	ResponseBody   string          `json:"response_body,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
	FinishedAt     *time.Time      `json:"finished_at,omitempty"`
}

func (s *Service) SetKMS(kp kms.Provider) { s.kms = kp }

// KMSConfigured reports whether encrypted connector credentials can be stored.
func (s *Service) KMSConfigured() bool { return s.kms != nil }

func (s *Service) CreateProvider(ctx context.Context, tenantID, providerID, kind, endpoint string, capabilities []string, auth, hmacSecret string) (*PublicProvider, string, error) {
	if tenantID == "" || providerID == "" {
		return nil, "", fmt.Errorf("tenant and provider id are required")
	}
	if len(capabilities) == 0 {
		return nil, "", fmt.Errorf("at least one capability is required")
	}
	if kind == "" {
		kind = "http"
	}
	if kind != "http" {
		return nil, "", fmt.Errorf("unsupported provider kind %q", kind)
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, "", fmt.Errorf("invalid provider endpoint")
	}
	if u.Scheme != "https" && !loopbackHost(u.Hostname()) {
		return nil, "", fmt.Errorf("provider endpoint must use https outside loopback")
	}
	if err := s.EnsureTenant(ctx, tenantID, ""); err != nil {
		return nil, "", err
	}
	if s.kms == nil {
		return nil, "", fmt.Errorf("KMS is not configured")
	}
	authCipher, authKey := "", ""
	if strings.TrimSpace(auth) != "" {
		authCipher, authKey, err = s.kms.Encrypt(ctx, []byte(auth), providerAAD(tenantID, providerID, "auth"))
		if err != nil {
			return nil, "", err
		}
	}
	if hmacSecret == "" {
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			return nil, "", err
		}
		hmacSecret = base64.RawURLEncoding.EncodeToString(b)
	}
	hmacCipher, hmacKey, err := s.kms.Encrypt(ctx, []byte(hmacSecret), providerAAD(tenantID, providerID, "hmac"))
	if err != nil {
		return nil, "", err
	}
	capJSON, _ := json.Marshal(capabilities)
	now := time.Now().UTC()
	public := &PublicProvider{
		TenantID: tenantID, ProviderID: providerID, Kind: kind, Endpoint: endpoint,
		Capabilities: capabilities, Enabled: true, HasAuth: auth != "", HasHMAC: true,
		CreatedAt: now, UpdatedAt: now,
	}
	err = TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.provider_connection
			(tenant_id, provider_id, kind, endpoint, capabilities, auth_ciphertext, auth_key_id, hmac_ciphertext, hmac_key_id)
			VALUES ($1,$2,$3,$4,$5::jsonb,$6,$7,$8,$9)
			ON CONFLICT (tenant_id, provider_id) DO UPDATE SET kind=EXCLUDED.kind, endpoint=EXCLUDED.endpoint,
			capabilities=EXCLUDED.capabilities, auth_ciphertext=EXCLUDED.auth_ciphertext, auth_key_id=EXCLUDED.auth_key_id,
			hmac_ciphertext=EXCLUDED.hmac_ciphertext, hmac_key_id=EXCLUDED.hmac_key_id, updated_at=now()`,
			tenantID, providerID, kind, endpoint, capJSON, authCipher, authKey, hmacCipher, hmacKey)
		if err != nil {
			return err
		}
		// provider_connection is the single transport source of truth. The
		// planner reads capability_provider, so every connection also owns a
		// catalog offer. Fields such as quality and cost stay operator-editable.
		if err := syncProviderOfferTx(ctx, tx, tenantID, providerID); err != nil {
			return err
		}
		return appendAuditTx(ctx, tx, governance.AuditEntry{TenantID: tenantID, ActorID: "operator", Action: "provider", Subject: providerID, Result: "upserted"})
	})
	if err != nil {
		return nil, "", err
	}
	return public, hmacSecret, nil
}

// syncProviderOfferTx projects an execution connection into the capability
// catalog. The connection remains authoritative for endpoint and enabled
// state; the catalog keeps planning metadata (quality, cost, risk) and adds
// non-transport suppliers such as people and agents.
func syncProviderOfferTx(ctx context.Context, tx pgx.Tx, tenantID, providerID string) error {
	var caps []byte
	var enabled bool
	if err := tx.QueryRow(ctx, `SELECT capabilities, enabled FROM eoi_core.provider_connection
		WHERE tenant_id=$1 AND provider_id=$2`, tenantID, providerID).Scan(&caps, &enabled); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO eoi_core.capability_provider
		(tenant_id, provider_id, name, kind, capabilities, environments, risk, quality, cost_per_call, utilization, enabled)
		VALUES ($1,$2,$2,'software',$3::jsonb,'[]'::jsonb,'',80,0,0,$4)
		ON CONFLICT (tenant_id, provider_id) DO UPDATE SET
		kind=EXCLUDED.kind, capabilities=EXCLUDED.capabilities, enabled=EXCLUDED.enabled, updated_at=now()`,
		tenantID, providerID, caps, enabled)
	return err
}

func (s *Service) Providers(ctx context.Context, tenantID string) ([]PublicProvider, error) {
	var out []PublicProvider
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT tenant_id, provider_id, kind, endpoint, capabilities, enabled,
			auth_ciphertext <> '', hmac_ciphertext <> '', created_at, updated_at
			FROM eoi_core.provider_connection WHERE tenant_id=$1 ORDER BY provider_id`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var p PublicProvider
			var capJSON []byte
			if err := rows.Scan(&p.TenantID, &p.ProviderID, &p.Kind, &p.Endpoint, &capJSON, &p.Enabled, &p.HasAuth, &p.HasHMAC, &p.CreatedAt, &p.UpdatedAt); err != nil {
				return err
			}
			_ = json.Unmarshal(capJSON, &p.Capabilities)
			out = append(out, p)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) SetProviderEnabled(ctx context.Context, tenantID, providerID string, enabled bool) error {
	return TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE eoi_core.provider_connection SET enabled=$1, updated_at=now() WHERE tenant_id=$2 AND provider_id=$3`, enabled, tenantID, providerID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("provider not found")
		}
		if err := syncProviderOfferTx(ctx, tx, tenantID, providerID); err != nil {
			return err
		}
		return appendAuditTx(ctx, tx, governance.AuditEntry{TenantID: tenantID, ActorID: "operator", Action: "provider", Subject: providerID, Result: fmt.Sprintf("enabled=%t", enabled)})
	})
}

func (s *Service) Connection(ctx context.Context, tenantID, providerID string) (*provider.Connection, error) {
	var out provider.Connection
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var caps []byte
		err := tx.QueryRow(ctx, `SELECT tenant_id, provider_id, kind, endpoint, capabilities, auth_ciphertext, auth_key_id,
			hmac_ciphertext, hmac_key_id, enabled FROM eoi_core.provider_connection WHERE tenant_id=$1 AND provider_id=$2`, tenantID, providerID).
			Scan(&out.TenantID, &out.ProviderID, &out.Kind, &out.Endpoint, &caps, &out.AuthCiphertext, &out.AuthKeyID,
				&out.HMACCiphertext, &out.HMACKeyID, &out.Enabled)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("provider %s not found", providerID)
		}
		if err != nil {
			return err
		}
		_ = json.Unmarshal(caps, &out.Capabilities)
		return nil
	})
	return &out, err
}

func (s *Service) EnqueueProviderJobs(ctx context.Context, tenantID, requestID, capability string, payload any) ([]string, error) {
	var ids []string
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var innerErr error
		ids, innerErr = s.enqueueProviderJobsTx(ctx, tx, tenantID, requestID, requestID, "", capability, payload)
		return innerErr
	})
	return ids, err
}

func (s *Service) enqueueProviderJobsTx(ctx context.Context, tx pgx.Tx, tenantID, requestID, sessionID, executionID, capability string, payload any) ([]string, error) {
	ids, _, err := s.enqueueProviderJobsSelectedTx(ctx, tx, tenantID, requestID, sessionID, executionID, capability, payload)
	return ids, err
}

// enqueueProviderJobsSelectedTx validates the request against the capability
// contract, chooses exactly one provider with the same rule the worker uses,
// and returns the chosen provider so the caller can record the same decision
// on its execution row instead of guessing a different one.
func (s *Service) enqueueProviderJobsSelectedTx(ctx context.Context, tx pgx.Tx, tenantID, requestID, sessionID, executionID, capability string, payload any) ([]string, string, error) {
	contract, err := s.capabilityContractTx(ctx, tx, tenantID, capability)
	if err != nil {
		return nil, "", err
	}
	if contract != nil {
		if err := contract.ValidateInput(payload); err != nil {
			return nil, "", fmt.Errorf("capability %s: %w", capability, err)
		}
	}
	chosen, err := s.selectProviderTx(ctx, tx, tenantID, capability)
	if err != nil {
		return nil, "", err
	}
	if chosen == "" {
		return nil, "", nil
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, "", err
	}
	id := "job-" + randomID()
	if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.provider_job
		(tenant_id, job_id, request_id, session_id, execution_id, provider_id, capability, payload)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8::jsonb)`, tenantID, id, requestID, sessionID, executionID, chosen, capability, raw); err != nil {
		if uniqueViolation(err) {
			return nil, "", nil
		}
		return nil, "", err
	}
	return []string{id}, chosen, nil
}

// selectProviderTx is the single provider-selection rule: prefer the current
// capability binding while its recent SLO is acceptable, otherwise fall back to
// the healthiest registered provider. It is shared by enqueue and dispatch so
// the execution fact and the job cannot point at different providers.
func (s *Service) selectProviderTx(ctx context.Context, tx pgx.Tx, tenantID, capability string) (string, error) {
	var selectedProvider string
	_ = tx.QueryRow(ctx, `SELECT COALESCE(selected->>'id','') FROM eoi_core.capability_binding
		WHERE tenant_id=$1 AND capability_id=$2 AND (expires_at IS NULL OR expires_at > now())`,
		tenantID, capability).Scan(&selectedProvider)
	rows, err := tx.Query(ctx, `SELECT provider_id FROM eoi_core.provider_connection
		WHERE tenant_id=$1 AND enabled AND capabilities ? $2 ORDER BY provider_id`, tenantID, capability)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	providerIDs := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return "", err
		}
		providerIDs = append(providerIDs, id)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	rows.Close()
	if len(providerIDs) == 0 {
		return "", nil
	}
	chosen, best := selectedProvider, ""
	bestScore := -1.0
	for _, id := range providerIDs {
		score := s.providerHealthTx(ctx, tx, tenantID, id, capability)
		if id == selectedProvider && score >= 0.5 {
			chosen = id
		}
		if score > bestScore {
			bestScore, best = score, id
		}
	}
	if chosen == "" || (best != "" && best != chosen && bestScore >= 0.5) {
		chosen = best
	}
	return chosen, nil
}

// capabilityContractTx returns the declared contract of a capability, or nil
// when the capability is declared without one. A capability without a contract
// is a legacy declaration and is not blocked by the gate.
func (s *Service) capabilityContractTx(ctx context.Context, tx pgx.Tx, tenantID, capabilityID string) (*capability.Contract, error) {
	var raw []byte
	err := tx.QueryRow(ctx, `SELECT contract FROM eoi_core.capability_definition
		WHERE tenant_id=$1 AND capability_id=$2`, tenantID, capabilityID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var contract capability.Contract
	if json.Unmarshal(raw, &contract) != nil || contract.ID == "" {
		return nil, nil
	}
	return &contract, nil
}

func (s *Service) providerHealthTx(ctx context.Context, tx pgx.Tx, tenantID, providerID, capability string) float64 {
	var total, successes int
	var avgLatency float64
	if err := tx.QueryRow(ctx, `SELECT COUNT(*), COUNT(*) FILTER (WHERE success), COALESCE(AVG(latency_ms),0)
		FROM (SELECT success, latency_ms FROM eoi_core.provider_metric
			WHERE tenant_id=$1 AND provider_id=$2 AND capability=$3
			ORDER BY observed_at DESC LIMIT 10) recent`,
		tenantID, providerID, capability).Scan(&total, &successes, &avgLatency); err != nil {
		return 0.5
	}
	if total < 3 {
		return 0.5
	}
	score := float64(successes) / float64(total)
	if avgLatency > 5000 {
		score -= 0.2
	}
	return score
}

func (s *Service) RecordProviderMetric(ctx context.Context, tenantID, providerID, capability string, success bool, latency time.Duration) error {
	return TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.provider_metric
			(tenant_id, provider_id, capability, success, latency_ms, observed_at)
			VALUES ($1,$2,$3,$4,$5,now())`,
			tenantID, providerID, capability, success, latency.Milliseconds())
		return err
	})
}

func (s *Service) ClaimJobs(ctx context.Context, tenantID string, limit int) ([]provider.Job, error) {
	return s.ClaimJobsFor(ctx, tenantID, limit, "worker-default", 2*time.Minute)
}

// ClaimJobsFor leases up to limit jobs to one worker instance. Expired leases
// are returned to the queue first, so a crashed worker cannot strand a job in
// "running" forever, and every claim increments the fencing token so a late
// completion from the previous owner is rejected by CompleteJob.
func (s *Service) ClaimJobsFor(ctx context.Context, tenantID string, limit int, owner string, lease time.Duration) ([]provider.Job, error) {
	if limit <= 0 || limit > 100 {
		limit = 10
	}
	if strings.TrimSpace(owner) == "" {
		owner = "worker-default"
	}
	if lease <= 0 {
		lease = 2 * time.Minute
	}
	tenants, err := s.Tenants(ctx)
	if err != nil {
		return nil, err
	}
	active := make([]billing.TenantSummary, 0, len(tenants))
	for _, tenant := range tenants {
		if tenant.Status != "active" {
			continue
		}
		if tenantID != "" && tenant.TenantID != tenantID {
			continue
		}
		active = append(active, tenant)
	}
	if len(active) == 0 {
		return nil, nil
	}
	start := 0
	if len(active) > 1 {
		start = int(s.claimCursor.Add(1)-1) % len(active)
	}
	// Give every active tenant a fair share before rotating the starting point
	// on the next poll. A single noisy tenant cannot consume the whole batch.
	quota := limit / len(active)
	if quota < 1 {
		quota = 1
	}
	out := make([]provider.Job, 0, limit)
	for offset := 0; offset < len(active) && len(out) < limit; offset++ {
		tenant := active[(start+offset)%len(active)]
		take := quota
		if remaining := limit - len(out); take > remaining {
			take = remaining
		}
		jobs, err := s.claimTenantJobs(ctx, tenant.TenantID, take, owner, lease)
		if err != nil {
			return nil, err
		}
		out = append(out, jobs...)
	}
	return out, nil
}

func (s *Service) claimTenantJobs(ctx context.Context, tenantID string, limit int, owner string, lease time.Duration) ([]provider.Job, error) {
	var out []provider.Job
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		now := time.Now().UTC()
		// Return jobs whose lease expired to the queue. The fencing token is
		// left untouched: it only increases on claim.
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.provider_job
			SET status='pending', lease_owner='', lease_until=NULL, updated_at=now()
			WHERE status='running' AND lease_until IS NOT NULL AND lease_until < $1`, now); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT job_id, request_id, COALESCE(session_id,''), COALESCE(execution_id,''), provider_id, capability, payload, attempts, max_attempts
			FROM eoi_core.provider_job
			WHERE status IN ('pending','retry') AND next_attempt_at <= now()
			ORDER BY next_attempt_at, created_at
			FOR UPDATE SKIP LOCKED LIMIT $1`, limit)
		if err != nil {
			return err
		}
		var selected []provider.Job
		for rows.Next() {
			var j provider.Job
			j.TenantID = tenantID
			if err := rows.Scan(&j.JobID, &j.RequestID, &j.SessionID, &j.ExecutionID, &j.ProviderID, &j.Capability, &j.Payload, &j.Attempts, &j.MaxAttempts); err != nil {
				rows.Close()
				return err
			}
			j.Attempts++
			j.LeaseOwner = owner
			selected = append(selected, j)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		// Close the cursor before updating the same table: pgx cannot exec
		// on a connection while a rows cursor is still open.
		rows.Close()
		for i := range selected {
			var token int64
			if err := tx.QueryRow(ctx, `UPDATE eoi_core.provider_job
				SET status='running', attempts=attempts+1, lease_owner=$3, lease_until=$4,
					fencing_token=fencing_token+1, updated_at=now()
				WHERE tenant_id=$1 AND job_id=$2
				RETURNING fencing_token`, tenantID, selected[i].JobID, owner, now.Add(lease)).Scan(&token); err != nil {
				return err
			}
			selected[i].FencingToken = token
			out = append(out, selected[i])
		}
		return nil
	})
	return out, err
}

func (s *Service) CompleteJob(ctx context.Context, job provider.Job, status string, responseStatus int, responseBody, lastError string, nextAttempt time.Time) error {
	return TenantTx(ctx, s.pool, job.TenantID, func(tx pgx.Tx) error {
		// Fencing: a worker whose lease was re-claimed must not overwrite the
		// current owner's job. The check is inside the tx and locks the row.
		var currentStatus, leaseOwner string
		var currentToken int64
		err := tx.QueryRow(ctx, `SELECT status, lease_owner, fencing_token FROM eoi_core.provider_job
			WHERE tenant_id=$1 AND job_id=$2 FOR UPDATE`, job.TenantID, job.JobID).
			Scan(&currentStatus, &leaseOwner, &currentToken)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: provider job %s", runtime.ErrNotFound, job.JobID)
		}
		if err != nil {
			return err
		}
		if currentStatus != "running" {
			return fmt.Errorf("%w: job %s is %s, not running", ErrStaleLease, job.JobID, currentStatus)
		}
		if job.FencingToken != 0 && (currentToken != job.FencingToken || (job.LeaseOwner != "" && leaseOwner != job.LeaseOwner)) {
			return fmt.Errorf("%w: job %s token %d/%s, want %d/%s", ErrStaleLease, job.JobID,
				currentToken, leaseOwner, job.FencingToken, job.LeaseOwner)
		}
		// A 2xx response is not yet a compliant result: the output must satisfy
		// the capability contract before it can change any operating state.
		if status == "succeeded" {
			contract, cerr := s.capabilityContractTx(ctx, tx, job.TenantID, job.Capability)
			if cerr != nil {
				return cerr
			}
			if contract != nil {
				if verr := contract.ValidateOutput(responseBody); verr != nil {
					status = "contract_violation"
					lastError = verr.Error()
				}
			}
		}
		next := nextAttempt
		if next.IsZero() {
			next = time.Now().UTC()
		}
		var finished any
		if nextAttempt.IsZero() {
			finished = time.Now().UTC()
		}
		_, err = tx.Exec(ctx, `UPDATE eoi_core.provider_job SET status=$1, response_status=NULLIF($2,0), response_body=$3,
			last_error=$4, next_attempt_at=$5, updated_at=now(), finished_at=$6,
			lease_owner='', lease_until=NULL
			WHERE tenant_id=$7 AND job_id=$8`, status, responseStatus, responseBody, lastError, next, finished, job.TenantID, job.JobID)
		if err != nil {
			return err
		}
		if job.ExecutionID != "" {
			execStatus := "running"
			execFinished := any(nil)
			switch status {
			case "succeeded":
				execStatus = "completed"
				execFinished = time.Now().UTC()
			case "failed", "dead_letter", "contract_violation":
				execStatus = "failed"
				execFinished = time.Now().UTC()
			}
			outcome := responseBody
			if status != "succeeded" {
				outcome = lastError
			}
			if _, err := tx.Exec(ctx, `UPDATE eoi_core.operating_execution
				SET status=$1, outcome=$2, finished_at=$3
				WHERE tenant_id=$4 AND execution_id=$5`,
				execStatus, outcome, execFinished, job.TenantID, job.ExecutionID); err != nil {
				return err
			}
			if err := s.closeTaskFromExecutionTx(ctx, tx, job.TenantID, job.ExecutionID, status); err != nil {
				return err
			}
		}
		return appendAuditTx(ctx, tx, governance.AuditEntry{TenantID: job.TenantID, ActorID: "provider-worker", Action: "provider", Subject: job.JobID, Result: status})
	})
}

// closeTaskFromExecutionTx is the missing edge from execution back to plan.
// Before this existed an operating task stayed "assigned" forever after its
// provider job succeeded, so the outcome could only be advanced by hand.
func (s *Service) closeTaskFromExecutionTx(ctx context.Context, tx pgx.Tx, tenantID, executionID, jobStatus string) error {
	taskStatus := ""
	switch jobStatus {
	case "succeeded":
		taskStatus = "completed"
	case "failed", "dead_letter", "contract_violation":
		taskStatus = "failed"
	case "retry":
		// The job will run again; the task keeps its assigned state.
		return nil
	default:
		return nil
	}
	var taskID, activityID string
	err := tx.QueryRow(ctx, `SELECT task_id, activity_id FROM eoi_core.operating_execution
		WHERE tenant_id=$1 AND execution_id=$2`, tenantID, executionID).Scan(&taskID, &activityID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if taskID == "" {
		return nil
	}
	if _, err := tx.Exec(ctx, `UPDATE eoi_core.operating_task SET status=$1, updated_at=now()
		WHERE tenant_id=$2 AND task_id=$3 AND status NOT IN ('completed','cancelled')`,
		taskStatus, tenantID, taskID); err != nil {
		return err
	}
	if taskStatus == "completed" {
		if err := releaseDependentTasksTx(ctx, tx, tenantID, taskID); err != nil {
			return err
		}
	}
	if activityID == "" {
		return nil
	}
	_, err = s.recomputeOutcomeTx(ctx, tx, tenantID, activityID)
	return err
}

// releaseDependentTasksTx moves every blocked/pending task whose dependencies
// are now all terminal into "ready", so a completed task can actually unlock
// the next step of the plan without an operator PATCH.
func releaseDependentTasksTx(ctx context.Context, tx pgx.Tx, tenantID, completedTaskID string) error {
	_, err := tx.Exec(ctx, `UPDATE eoi_core.operating_task t
		SET status='ready', updated_at=now()
		WHERE t.tenant_id=$1
		  AND t.status IN ('pending','blocked')
		  AND t.depends_on @> to_jsonb($2::text)
		  AND NOT EXISTS (
			SELECT 1 FROM jsonb_array_elements_text(t.depends_on) AS dep(id)
			LEFT JOIN eoi_core.operating_task d
			  ON d.tenant_id=t.tenant_id AND d.task_id=dep.id
			WHERE d.task_id IS NULL OR d.status NOT IN ('completed','cancelled')
		  )`, tenantID, completedTaskID)
	return err
}

func (s *Service) ProviderJobs(ctx context.Context, tenantID, status string, limit int) ([]ProviderJob, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	var out []ProviderJob
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		query := `SELECT tenant_id, job_id, request_id, provider_id, capability, payload, status, attempts, max_attempts,
			next_attempt_at, last_error, response_status, response_body, created_at, updated_at, finished_at
			FROM eoi_core.provider_job WHERE tenant_id=$1`
		args := []any{tenantID}
		if status != "" {
			query += ` AND status=$2`
			args = append(args, status)
		}
		query += ` ORDER BY created_at DESC LIMIT $` + fmt.Sprintf("%d", len(args)+1)
		args = append(args, limit)
		rows, err := tx.Query(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var j ProviderJob
			var response *int
			var finished *time.Time
			if err := rows.Scan(&j.TenantID, &j.JobID, &j.RequestID, &j.ProviderID, &j.Capability, &j.Payload, &j.Status,
				&j.Attempts, &j.MaxAttempts, &j.NextAttemptAt, &j.LastError, &response, &j.ResponseBody,
				&j.CreatedAt, &j.UpdatedAt, &finished); err != nil {
				return err
			}
			j.ResponseStatus, j.FinishedAt = response, finished
			out = append(out, j)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) RetryProviderJob(ctx context.Context, tenantID, jobID string) error {
	return TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE eoi_core.provider_job SET status='pending', attempts=0, next_attempt_at=now(),
			last_error='', updated_at=now(), finished_at=NULL
			WHERE tenant_id=$1 AND job_id=$2 AND status IN ('failed','dead_letter')`, tenantID, jobID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("provider job is not retryable")
		}
		return appendAuditTx(ctx, tx, governance.AuditEntry{TenantID: tenantID, ActorID: "operator", Action: "provider", Subject: jobID, Result: "retry"})
	})
}

func (s *Service) ProviderJobCounts(ctx context.Context, tenantID string) (pending, failed int64, err error) {
	err = TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT
			count(*) FILTER (WHERE status IN ('pending','retry','running')),
			count(*) FILTER (WHERE status IN ('failed','dead_letter'))
			FROM eoi_core.provider_job WHERE tenant_id=$1`, tenantID).Scan(&pending, &failed)
	})
	return
}

// ProviderSLORow is the persisted, queryable health view used both by the
// selection fallback and by operators inspecting provider quality.
type ProviderSLORow struct {
	TenantID     string     `json:"tenant_id"`
	ProviderID   string     `json:"provider_id"`
	Capability   string     `json:"capability"`
	Calls        int64      `json:"calls"`
	Successes    int64      `json:"successes"`
	SuccessRate  float64    `json:"success_rate"`
	AvgLatencyMS float64    `json:"avg_latency_ms"`
	Health       float64    `json:"health"`
	LastObserved *time.Time `json:"last_observed_at,omitempty"`
}

// ProviderSLO returns one row per provider/capability over the same last-10
// window used by providerHealthTx, so the operator view and the routing
// decision cannot disagree.
func (s *Service) ProviderSLO(ctx context.Context, tenantID string) ([]ProviderSLORow, error) {
	out := []ProviderSLORow{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `WITH recent AS (
				SELECT provider_id, capability, success, latency_ms, observed_at,
				       row_number() OVER (PARTITION BY provider_id, capability ORDER BY observed_at DESC) AS rn
				FROM eoi_core.provider_metric WHERE tenant_id=$1
			)
			SELECT provider_id, capability, count(*), count(*) FILTER (WHERE success),
			       COALESCE(avg(latency_ms),0), max(observed_at)
			FROM recent WHERE rn <= 10
			GROUP BY provider_id, capability ORDER BY provider_id, capability`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r ProviderSLORow
			var last pgtype.Timestamptz
			if err := rows.Scan(&r.ProviderID, &r.Capability, &r.Calls, &r.Successes, &r.AvgLatencyMS, &last); err != nil {
				return err
			}
			r.TenantID = tenantID
			if r.Calls > 0 {
				r.SuccessRate = float64(r.Successes) / float64(r.Calls)
			}
			r.Health = r.SuccessRate
			if r.Calls < 3 {
				r.Health = 0.5
			} else if r.AvgLatencyMS > 5000 {
				r.Health -= 0.2
			}
			if last.Valid {
				t := last.Time
				r.LastObserved = &t
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

func providerAAD(tenantID, providerID, kind string) string {
	return tenantID + "|" + providerID + "|" + kind
}

func loopbackHost(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	return host == "localhost" || host == "127.0.0.1" || host == "::1" || strings.HasPrefix(host, "127.")
}
