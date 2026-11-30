package pg

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"eoi/internal/eep"
)

// AsyncJob is the durable queue record for an EEP request that is executed
// outside the HTTP request that submitted it.
type AsyncJob struct {
	TenantID   string     `json:"tenant_id"`
	ID         string     `json:"job_id"`
	RequestID  string     `json:"request_id"`
	GrantID    string     `json:"grant_id"`
	Status     string     `json:"status"`
	Attempts   int        `json:"attempts"`
	LastError  string     `json:"last_error,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
	LeaseUntil *time.Time `json:"lease_until,omitempty"`
	// FencingToken increases on every claim; a completion that carries an old
	// token must not change the job (its lease belonged to a previous owner).
	FencingToken int64        `json:"fencing_token,omitempty"`
	Request      *eep.Request `json:"request,omitempty"`
}

func asyncJobID(requestID string) string { return "job:" + requestID }

// SubmitAsyncExecution queues a request and immediately materializes a waiting
// session, so callers can observe that the work is accepted but not finished.
func (s *Service) SubmitAsyncExecution(ctx context.Context, req eep.Request) (*AsyncJob, error) {
	if req.TenantID == "" {
		req.TenantID = req.Actor.TenantID
	}
	if req.ID == "" || req.TenantID == "" || req.Actor.TenantID != req.TenantID ||
		req.Capability == "" || req.EntityType == "" || req.EntityID == "" || req.Command == "" {
		return nil, fmt.Errorf("%w: incomplete request", eep.ErrPolicy)
	}
	if err := s.EnsureTenant(ctx, req.TenantID, ""); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	job := &AsyncJob{
		TenantID: req.TenantID, ID: asyncJobID(req.ID), RequestID: req.ID,
		GrantID: req.GrantID, Status: "queued", CreatedAt: time.Now().UTC(),
	}
	err = TenantTx(ctx, s.pool, req.TenantID, func(tx pgx.Tx) error {
		now := time.Now().UTC()
		if err := checkOrganizationPolicyTx(ctx, tx, req, "", "", req.AmountCents); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.eep_async_job
			(tenant_id, job_id, request_id, grant_id, request_payload, status, created_at, updated_at)
			VALUES ($1,$2,$3,$4,$5::jsonb,'queued',$6,$6)
			ON CONFLICT (tenant_id, job_id) DO NOTHING`,
			req.TenantID, job.ID, req.ID, req.GrantID, string(raw), now); err != nil {
			return err
		}
		sessionID := eepSessionID(req.TenantID, req.ID)
		status := eep.SessionRequested
		var existing string
		err := tx.QueryRow(ctx, `SELECT status FROM eoi_core.eep_session
			WHERE tenant_id=$1 AND session_id=$2`, req.TenantID, sessionID).Scan(&existing)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if existing != "" {
			if existing == eep.SessionWaiting || existing == eep.SessionRequested {
				return nil
			}
			return fmt.Errorf("session %s is already %s", sessionID, existing)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.eep_session
			(tenant_id, session_id, request_id, grant_id, requester_id, actor_id, authorizer_id, owner_id, adapter_kind,
			 capability, entity_type, entity_id, command, status, state, execution_status, business_result,
			 verification_status, confidence, error_code, result_json, request_payload, wait_reason)
			VALUES ($1,$2,$3,$4,$5,$6,'','','software',$7,$8,$9,$10,$11,'','pending','','unverified',0,'','{}'::jsonb,$12::jsonb,'queued')`,
			req.TenantID, sessionID, req.ID, req.GrantID, firstNonEmpty(req.RequesterID, req.Actor.ID),
			req.Actor.ID, req.Capability, req.EntityType, req.EntityID, req.Command, status, string(raw)); err != nil {
			return err
		}
		for seq, event := range []struct {
			typ    string
			detail string
		}{
			{eep.SessionRequested, req.ID},
		} {
			if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.eep_event
				(tenant_id, session_id, seq, type, detail, at) VALUES ($1,$2,$3,$4,$5,$6)`,
				req.TenantID, sessionID, seq+1, event.typ, event.detail, now); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.AsyncJob(ctx, req.TenantID, job.ID)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

// ClaimAsyncJobs leases queued or expired jobs for one tenant. The worker then
// executes them with the same Execute path as synchronous HTTP requests.
func (s *Service) ClaimAsyncJobs(ctx context.Context, tenantID string, limit int, lease time.Duration) ([]AsyncJob, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	if lease <= 0 {
		lease = time.Minute
	}
	out := []AsyncJob{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		now := time.Now().UTC()
		rows, err := tx.Query(ctx, `SELECT job_id, request_id, grant_id, status, attempts, last_error, created_at, updated_at, lease_until, fencing_token, request_payload
			FROM eoi_core.eep_async_job
			WHERE tenant_id=$1 AND (status='queued' OR (status='running' AND lease_until < $2))
			ORDER BY created_at LIMIT $3 FOR UPDATE SKIP LOCKED`, tenantID, now, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var job AsyncJob
			var payload []byte
			if err := rows.Scan(&job.ID, &job.RequestID, &job.GrantID, &job.Status, &job.Attempts,
				&job.LastError, &job.CreatedAt, &job.UpdatedAt, &job.LeaseUntil, &job.FencingToken, &payload); err != nil {
				return err
			}
			job.TenantID = tenantID
			var req eep.Request
			if err := json.Unmarshal(payload, &req); err != nil {
				return err
			}
			job.Request = &req
			out = append(out, job)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		for i := range out {
			var token int64
			if err := tx.QueryRow(ctx, `UPDATE eoi_core.eep_async_job
				SET status='running', attempts=attempts+1, lease_until=$3, fencing_token=fencing_token+1, updated_at=$4
				WHERE tenant_id=$1 AND job_id=$2
				RETURNING fencing_token`, tenantID, out[i].ID, now.Add(lease), now).Scan(&token); err != nil {
				return err
			}
			out[i].FencingToken = token
			out[i].Status = "running"
			out[i].Attempts++
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) AsyncJob(ctx context.Context, tenantID, jobID string) (*AsyncJob, error) {
	var job *AsyncJob
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var item AsyncJob
		var payload []byte
		err := tx.QueryRow(ctx, `SELECT job_id, request_id, grant_id, status, attempts, last_error,
			created_at, updated_at, lease_until, fencing_token, request_payload FROM eoi_core.eep_async_job
			WHERE tenant_id=$1 AND job_id=$2`, tenantID, jobID).
			Scan(&item.ID, &item.RequestID, &item.GrantID, &item.Status, &item.Attempts, &item.LastError,
				&item.CreatedAt, &item.UpdatedAt, &item.LeaseUntil, &item.FencingToken, &payload)
		if err != nil {
			return err
		}
		item.TenantID = tenantID
		var req eep.Request
		_ = json.Unmarshal(payload, &req)
		item.Request = &req
		job = &item
		return nil
	})
	if err != nil {
		return nil, err
	}
	return job, nil
}

// RunAsyncJob executes one leased job and records its terminal queue state.
// Execute itself owns the business transaction; this method only owns the
// queue/lease state and failure audit transition.
func (s *Service) RunAsyncJob(ctx context.Context, job AsyncJob) error {
	if job.Request == nil {
		return fmt.Errorf("async job %s has no request", job.ID)
	}
	result, err := s.Execute(ctx, *job.Request)
	if err != nil {
		cause := truncate(err.Error(), 500)
		code := "execution_failed"
		if errors.Is(err, eep.ErrNoGrant) || errors.Is(err, eep.ErrGrantScope) ||
			errors.Is(err, eep.ErrGrantExpired) || errors.Is(err, eep.ErrGrantExhausted) ||
			errors.Is(err, eep.ErrPolicy) || errors.Is(err, eep.ErrApproval) ||
			errors.Is(err, eep.ErrRisk) || errors.Is(err, eep.ErrSignature) || errors.Is(err, eep.ErrSemantic) {
			code = "authorization_denied"
		}
		leaseErr := TenantTx(ctx, s.pool, job.TenantID, func(tx pgx.Tx) error {
			attempts := job.Attempts
			status := "queued"
			lease := time.Now().UTC().Add(time.Duration(attempts) * 30 * time.Second)
			if attempts >= 3 {
				status, lease = "failed", time.Now().UTC()
			}
			tag, err := tx.Exec(ctx, `UPDATE eoi_core.eep_async_job
				SET status=$3, last_error=$4, lease_until=$5, updated_at=now()
				WHERE tenant_id=$1 AND job_id=$2 AND ($6=0 OR fencing_token=$6)`, job.TenantID, job.ID, status, cause, lease, job.FencingToken)
			if err == nil && tag.RowsAffected() == 0 {
				return fmt.Errorf("%w: async job %s was re-claimed by another worker", ErrStaleLease, job.ID)
			}
			if err == nil && status == "failed" {
				_, err = tx.Exec(ctx, `INSERT INTO eoi_core.eep_failure_audit
					(tenant_id, audit_id, session_id, request_id, grant_id, actor_id, status, error_code, cause, payload)
					VALUES ($1,$2,$3,$4,$5,$6,'failed',$7,$8,$9::jsonb)
					ON CONFLICT (tenant_id, audit_id) DO NOTHING`,
					job.TenantID, "job-failure:"+job.ID, eepSessionID(job.TenantID, job.RequestID),
					job.RequestID, job.GrantID, job.Request.Actor.ID, code, cause, "{}")
			}
			return err
		})
		if errors.Is(leaseErr, ErrStaleLease) {
			// The job now belongs to another worker; report the lost lease
			// instead of masking it behind this attempt's execution error.
			return leaseErr
		}
		return fmt.Errorf("async job %s attempt %d: %w", job.ID, job.Attempts, err)
	}
	return TenantTx(ctx, s.pool, job.TenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE eoi_core.eep_async_job
			SET status='succeeded', last_error='', lease_until=NULL, updated_at=now()
			WHERE tenant_id=$1 AND job_id=$2 AND ($3=0 OR fencing_token=$3)`, job.TenantID, job.ID, job.FencingToken)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("%w: async job %s was re-claimed by another worker", ErrStaleLease, job.ID)
		}
		_, err = tx.Exec(ctx, `UPDATE eoi_core.eep_failure_audit SET recovered=true
			WHERE tenant_id=$1 AND session_id=$2 AND recovered=false`,
			job.TenantID, result.SessionID)
		return err
	})
}

func truncate(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return value[:max]
}

// AsyncJobs is the operator-facing queue listing.
func (s *Service) AsyncJobs(ctx context.Context, tenantID string, limit int) ([]AsyncJob, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	out := []AsyncJob{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT job_id, request_id, grant_id, status, attempts, last_error,
			created_at, updated_at, lease_until FROM eoi_core.eep_async_job
			WHERE tenant_id=$1 ORDER BY created_at DESC LIMIT $2`, tenantID, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var job AsyncJob
			if err := rows.Scan(&job.ID, &job.RequestID, &job.GrantID, &job.Status, &job.Attempts, &job.LastError,
				&job.CreatedAt, &job.UpdatedAt, &job.LeaseUntil); err != nil {
				return err
			}
			job.TenantID = tenantID
			out = append(out, job)
		}
		return rows.Err()
	})
	return out, err
}
