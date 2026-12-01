package pg

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"eoi/internal/eep"
	"eoi/internal/governance"
)

func eepSessionID(tenantID, requestID string) string {
	return "session:" + tenantID + ":" + requestID
}

func recordEEPSessionTx(ctx context.Context, tx pgx.Tx, req eep.Request, res *eep.Result) error {
	sessionID := eepSessionID(req.TenantID, req.ID)
	res.SessionID = sessionID
	now := time.Now().UTC()
	kind := req.Actor.Kind
	if kind == "" {
		kind = "software"
	}
	rawResult, err := json.Marshal(res)
	if err != nil {
		return err
	}
	rawRequest, _ := json.Marshal(req)
	var previous, previousVerification, previousResult string
	existing := false
	if err := tx.QueryRow(ctx, `SELECT status, verification_status, business_result FROM eoi_core.eep_session
		WHERE tenant_id=$1 AND session_id=$2 FOR UPDATE`, req.TenantID, sessionID).Scan(&previous, &previousVerification, &previousResult); err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
	} else {
		existing = true
	}
	sess := &eep.Session{
		ID: sessionID, TenantID: req.TenantID, RequestID: req.ID, GrantID: res.Accountability.GrantID,
		RequesterID: res.Accountability.RequesterID, ActorID: req.Actor.ID,
		AuthorizerID: res.Accountability.AuthorizerID, OwnerID: res.Accountability.OwnerID,
		AdapterKind: kind, Capability: req.Capability, EntityType: req.EntityType, EntityID: req.EntityID,
		Command: req.Command, ModelVersion: res.Accountability.ModelVersion, Status: eep.SessionRequested, State: res.State, CreatedAt: now, UpdatedAt: now,
	}
	sess.BusinessResult = "unverified"
	sess.VerificationStatus = "unverified"
	if existing && previousVerification == "verified" {
		sess.BusinessResult = previousResult
		sess.VerificationStatus = previousVerification
	}
	events := []eep.Event{}
	if !existing {
		sess.Events = []eep.Event{{Seq: 1, Type: eep.SessionRequested, Detail: req.ID, At: now}}
		_ = sess.Transition(eep.SessionAuthorized, res.Accountability.AuthorizerID, res.Accountability.GrantID, now.Add(time.Millisecond))
		_ = sess.Transition(eep.SessionRunning, req.Actor.ID, kind, now.Add(2*time.Millisecond))
		_ = sess.Transition(eep.SessionSucceeded, req.Actor.ID, res.State, now)
		events = sess.Events
	} else {
		if previous == eep.SessionRequested {
			_ = sess.Transition(eep.SessionAuthorized, res.Accountability.AuthorizerID, res.Accountability.GrantID, now)
		}
		sess.Status = previous
		if previous == eep.SessionRequested {
			sess.Status = eep.SessionAuthorized
		}
		if previous != eep.SessionRunning && previous != eep.SessionSucceeded {
			_ = sess.Transition(eep.SessionRunning, req.Actor.ID, kind, now.Add(time.Millisecond))
		}
		if previous != eep.SessionSucceeded {
			_ = sess.Transition(eep.SessionSucceeded, req.Actor.ID, res.State, now)
		}
		events = sess.Events
	}
	if existing {
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.eep_session SET
			grant_id=$3, requester_id=$4, actor_id=$5, authorizer_id=$6, owner_id=$7, adapter_kind=$8,
			capability=$9, entity_type=$10, entity_id=$11, command=$12, status=$13, state=$14,
			execution_status='success', business_result=$15, verification_status=$16, confidence=$17,
			error_code='', result_json=$18::jsonb, request_payload=$20::jsonb, wait_reason='', lease_until=NULL, updated_at=$19,
			model_version=$21
			WHERE tenant_id=$1 AND session_id=$2`,
			req.TenantID, sessionID, res.Accountability.GrantID, res.Accountability.RequesterID,
			req.Actor.ID, res.Accountability.AuthorizerID, res.Accountability.OwnerID, kind,
			req.Capability, req.EntityType, req.EntityID, req.Command, sess.Status, res.State,
			sess.BusinessResult, sess.VerificationStatus, sess.Confidence, rawResult, now, rawRequest, sess.ModelVersion); err != nil {
			return err
		}
	} else if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.eep_session
		(tenant_id, session_id, request_id, grant_id, requester_id, actor_id, authorizer_id, owner_id, adapter_kind,
		 capability, entity_type, entity_id, command, model_version, status, state, execution_status, business_result,
		 verification_status, confidence, error_code, result_json, request_payload)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22::jsonb,$23::jsonb)`,
		req.TenantID, sessionID, req.ID, res.Accountability.GrantID, res.Accountability.RequesterID,
		req.Actor.ID, res.Accountability.AuthorizerID, res.Accountability.OwnerID, kind,
		req.Capability, req.EntityType, req.EntityID, req.Command, sess.ModelVersion, sess.Status, res.State,
		sess.ExecutionStatus, sess.BusinessResult, sess.VerificationStatus, sess.Confidence, sess.ErrorCode, rawResult, rawRequest); err != nil {
		return err
	}
	eventJSON, _ := json.Marshal(res.Event)
	sum := sha256.Sum256(eventJSON)
	var nextSeq int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(seq),0) FROM eoi_core.eep_event
		WHERE tenant_id=$1 AND session_id=$2`, req.TenantID, sessionID).Scan(&nextSeq); err != nil {
		return err
	}
	for _, ev := range events {
		nextSeq++
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.eep_event (tenant_id, session_id, seq, type, detail, at)
			VALUES ($1,$2,$3,$4,$5,$6)`, req.TenantID, sessionID, nextSeq, ev.Type, ev.Detail, ev.At); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.eep_evidence
		(tenant_id, evidence_id, session_id, kind, sha256, detail, at)
		VALUES ($1,$2,$3,'runtime_event',$4,$5::jsonb,$6)
		ON CONFLICT DO NOTHING`,
		req.TenantID, "evidence:"+sessionID+":event", sessionID, hex.EncodeToString(sum[:]), string(eventJSON), now); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE eoi_core.eep_failure_audit SET recovered=true
		WHERE tenant_id=$1 AND session_id=$2 AND recovered=false`, req.TenantID, sessionID)
	return err
}

func (s *Service) recordFailureEEPSession(ctx context.Context, req eep.Request, cause error) {
	if err := s.writeFailureEEPSession(ctx, req, cause); err != nil {
		logFailureAuditFallback(req, cause, err)
		s.spoolFailure(req, cause, err)
	}
}

func (s *Service) writeFailureEEPSession(ctx context.Context, req eep.Request, cause error) error {
	status := eep.SessionFailed
	code := "execution_failed"
	switch {
	case errors.Is(cause, eep.ErrNoGrant), errors.Is(cause, eep.ErrGrantScope), errors.Is(cause, eep.ErrGrantExpired),
		errors.Is(cause, eep.ErrGrantExhausted), errors.Is(cause, eep.ErrPolicy), errors.Is(cause, eep.ErrApproval),
		errors.Is(cause, eep.ErrRisk), errors.Is(cause, eep.ErrSignature), errors.Is(cause, eep.ErrSemantic):
		status = eep.SessionRejected
		code = "authorization_denied"
	}
	requester := req.RequesterID
	if requester == "" {
		requester = req.Actor.ID
	}
	kind := req.Actor.Kind
	if kind == "" {
		kind = "software"
	}
	now := time.Now().UTC()
	sessionID := eepSessionID(req.TenantID, req.ID)
	return TenantTx(ctx, s.pool, req.TenantID, func(tx pgx.Tx) error {
		var ownerID, authorizerID string
		if err := tx.QueryRow(ctx, `SELECT owner_id, COALESCE(authorizer_id,'') FROM eoi_core.grant_record
			WHERE tenant_id=$1 AND grant_id=$2`, req.TenantID, req.GrantID).Scan(&ownerID, &authorizerID); err != nil {
			ownerID, authorizerID = "", ""
		}
		var previous string
		err := tx.QueryRow(ctx, `SELECT status FROM eoi_core.eep_session
			WHERE tenant_id=$1 AND session_id=$2 FOR UPDATE`, req.TenantID, sessionID).Scan(&previous)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if errors.Is(err, pgx.ErrNoRows) {
			execStatus := "failure"
			if status == eep.SessionRejected {
				execStatus = "denied"
			}
			rawRequest, _ := json.Marshal(req)
			if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.eep_session
				(tenant_id, session_id, request_id, grant_id, requester_id, actor_id, authorizer_id, owner_id, adapter_kind,
				 capability, entity_type, entity_id, command, status, state, execution_status, business_result,
				 verification_status, confidence, error_code, result_json, request_payload, model_version)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,'',$15,'not_applicable','unverified',0,$16,'{}'::jsonb,$17::jsonb,$18)`,
				req.TenantID, sessionID, req.ID, req.GrantID, requester, req.Actor.ID,
				authorizerID, ownerID, kind, req.Capability, req.EntityType, req.EntityID, req.Command,
				status, execStatus, code, rawRequest, req.ModelVersion); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.eep_event (tenant_id, session_id, seq, type, detail, at)
				VALUES ($1,$2,1,'requested',$3,$4)`, req.TenantID, sessionID, req.ID, now); err != nil {
				return err
			}
			detail := cause.Error()
			if len(detail) > 500 {
				detail = detail[:500]
			}
			if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.eep_event (tenant_id, session_id, seq, type, detail, at)
				VALUES ($1,$2,2,$3,$4,$5)`, req.TenantID, sessionID, status, detail, now); err != nil {
				return err
			}
		} else {
			if !eep.CanTransitionSession(previous, status) {
				if previous != status {
					return fmt.Errorf("%w: %s -> %s", eep.ErrSessionState, previous, status)
				}
				previous = ""
			}
			if previous != "" {
				execStatus := "failure"
				if status == eep.SessionRejected {
					execStatus = "denied"
				}
				if _, err := tx.Exec(ctx, `UPDATE eoi_core.eep_session SET status=$1, execution_status=$2,
					error_code=$3, updated_at=$4 WHERE tenant_id=$5 AND session_id=$6`,
					status, execStatus, code, now, req.TenantID, sessionID); err != nil {
					return err
				}
				var nextSeq int
				if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(seq),0)+1 FROM eoi_core.eep_event
					WHERE tenant_id=$1 AND session_id=$2`, req.TenantID, sessionID).Scan(&nextSeq); err != nil {
					return err
				}
				detail := cause.Error()
				if len(detail) > 500 {
					detail = detail[:500]
				}
				if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.eep_event (tenant_id, session_id, seq, type, detail, at)
					VALUES ($1,$2,$3,$4,$5,$6)`, req.TenantID, sessionID, nextSeq, status, detail, now); err != nil {
					return err
				}
			}
		}
		detail := cause.Error()
		if len(detail) > 500 {
			detail = detail[:500]
		}
		_, err = tx.Exec(ctx, `INSERT INTO eoi_core.eep_failure_audit
			(tenant_id, audit_id, session_id, request_id, grant_id, actor_id, status, error_code, cause, payload)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,'{}'::jsonb)
			ON CONFLICT (tenant_id, audit_id) DO UPDATE SET
				status=EXCLUDED.status, error_code=EXCLUDED.error_code,
				cause=EXCLUDED.cause, recovered=false, created_at=now()`,
			req.TenantID, "failure:"+sessionID, sessionID, req.ID, req.GrantID, req.Actor.ID, status, code, detail)
		return err
	})
}

func (s *Service) TransitionEEPSession(ctx context.Context, tenantID, sessionID, action, actorID, reason string) (*eep.Session, error) {
	target := map[string]string{
		"wait": eep.SessionWaiting, "suspend": eep.SessionSuspended, "resume": eep.SessionRunning,
		"cancel": eep.SessionCancelled, "fail": eep.SessionFailed, "complete": eep.SessionSucceeded,
	}[action]
	if target == "" {
		return nil, fmt.Errorf("%w: unknown action %q", eep.ErrSessionState, action)
	}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var current, sessionActor, requester, owner string
		if err := tx.QueryRow(ctx, `SELECT status, actor_id, requester_id, owner_id FROM eoi_core.eep_session
			WHERE tenant_id=$1 AND session_id=$2 FOR UPDATE`, tenantID, sessionID).
			Scan(&current, &sessionActor, &requester, &owner); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("session %s not found", sessionID)
			}
			return err
		}
		if actorID != "" && actorID != sessionActor && actorID != requester && actorID != owner {
			return fmt.Errorf("%w: actor is not accountable for session %s", eep.ErrGrantScope, sessionID)
		}
		if !eep.CanTransitionSession(current, target) {
			return fmt.Errorf("%w: %s -> %s", eep.ErrSessionState, current, target)
		}
		execStatus := "pending"
		switch target {
		case eep.SessionSucceeded:
			execStatus = "success"
		case eep.SessionFailed:
			execStatus = "failure"
		case eep.SessionRejected:
			execStatus = "denied"
		case eep.SessionCancelled:
			execStatus = "cancelled"
		}
		now := time.Now().UTC()
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.eep_session SET status=$1, execution_status=$2,
			updated_at=$3 WHERE tenant_id=$4 AND session_id=$5`, target, execStatus, now, tenantID, sessionID); err != nil {
			return err
		}
		var nextSeq int
		if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(seq),0)+1 FROM eoi_core.eep_event
			WHERE tenant_id=$1 AND session_id=$2`, tenantID, sessionID).Scan(&nextSeq); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.eep_event (tenant_id, session_id, seq, type, detail, at)
			VALUES ($1,$2,$3,$4,$5,$6)`,
			tenantID, sessionID, nextSeq, target, strings.TrimSpace(actorID+": "+reason), now)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.EEPSession(ctx, tenantID, sessionID)
}

func (s *Service) VerifyEEPSession(ctx context.Context, tenantID, sessionID, verifierID, businessResult, note string) (*eep.Session, error) {
	verifierID = strings.TrimSpace(verifierID)
	if verifierID == "" {
		return nil, fmt.Errorf("%w: verifier is required", eep.ErrPolicy)
	}
	if businessResult != "met" && businessResult != "not_met" {
		return nil, fmt.Errorf("%w: business result must be met or not_met", eep.ErrPolicy)
	}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var status, actorID, requesterID, verification string
		if err := tx.QueryRow(ctx, `SELECT status, actor_id, requester_id, verification_status
			FROM eoi_core.eep_session WHERE tenant_id=$1 AND session_id=$2 FOR UPDATE`, tenantID, sessionID).
			Scan(&status, &actorID, &requesterID, &verification); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("session %s not found", sessionID)
			}
			return err
		}
		if status != eep.SessionSucceeded {
			return fmt.Errorf("%w: only succeeded sessions can be verified", eep.ErrSessionState)
		}
		if verification == "verified" {
			return fmt.Errorf("%w: session %s is already verified", eep.ErrSessionState, sessionID)
		}
		if verifierID == actorID || verifierID == requesterID {
			return fmt.Errorf("%w: verifier must be independent from executor and requester", eep.ErrGrantScope)
		}
		now := time.Now().UTC()
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.eep_session
			SET business_result=$1, verification_status='verified', verified_by=$2, verified_at=$3,
			    verification_note=$4, updated_at=$3
			WHERE tenant_id=$5 AND session_id=$6`,
			businessResult, verifierID, now, strings.TrimSpace(note), tenantID, sessionID); err != nil {
			return err
		}
		var nextSeq int
		if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(seq),0)+1 FROM eoi_core.eep_event
			WHERE tenant_id=$1 AND session_id=$2`, tenantID, sessionID).Scan(&nextSeq); err != nil {
			return err
		}
		detail := verifierID + ": " + businessResult
		if strings.TrimSpace(note) != "" {
			detail += " " + strings.TrimSpace(note)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.eep_event (tenant_id, session_id, seq, type, detail, at)
			VALUES ($1,$2,$3,'verified',$4,$5)`, tenantID, sessionID, nextSeq, detail, now); err != nil {
			return err
		}
		return appendAuditTx(ctx, tx, governance.AuditEntry{TenantID: tenantID, ActorID: verifierID,
			Action: "execution.verify", Subject: sessionID, Result: businessResult})
	})
	if err != nil {
		return nil, err
	}
	return s.EEPSession(ctx, tenantID, sessionID)
}

func (s *Service) EEPSessions(ctx context.Context, tenantID, entityType, entityID string, limit int) ([]eep.Session, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	out := []eep.Session{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT session_id, request_id, grant_id, requester_id, actor_id, authorizer_id,
			owner_id, adapter_kind, capability, entity_type, entity_id, command, model_version, status, state,
			execution_status, business_result, verification_status, verified_by,
			COALESCE(verified_at, '0001-01-01 00:00:00+00'::timestamptz), verification_note,
			confidence, error_code, result_json, created_at, updated_at
			FROM eoi_core.eep_session
			WHERE tenant_id=$1 AND ($2='' OR entity_type=$2) AND ($3='' OR entity_id=$3)
			ORDER BY created_at DESC LIMIT $4`, tenantID, entityType, entityID, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var sess eep.Session
			var raw []byte
			var verifiedAt time.Time
			if err := rows.Scan(&sess.ID, &sess.RequestID, &sess.GrantID, &sess.RequesterID, &sess.ActorID, &sess.AuthorizerID,
				&sess.OwnerID, &sess.AdapterKind, &sess.Capability, &sess.EntityType, &sess.EntityID, &sess.Command,
				&sess.ModelVersion, &sess.Status, &sess.State, &sess.ExecutionStatus, &sess.BusinessResult,
				&sess.VerificationStatus, &sess.VerifiedBy, &verifiedAt, &sess.VerificationNote,
				&sess.Confidence, &sess.ErrorCode, &raw, &sess.CreatedAt, &sess.UpdatedAt); err != nil {
				return err
			}
			if !verifiedAt.IsZero() {
				sess.VerifiedAt = &verifiedAt
			}
			sess.TenantID = tenantID
			_ = json.Unmarshal(raw, &sess.Result)
			out = append(out, sess)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) EEPSession(ctx context.Context, tenantID, sessionID string) (*eep.Session, error) {
	var sess *eep.Session
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var item eep.Session
		var raw []byte
		var verifiedAt time.Time
		err := tx.QueryRow(ctx, `SELECT session_id, request_id, grant_id, requester_id, actor_id, authorizer_id,
			owner_id, adapter_kind, capability, entity_type, entity_id, command, model_version, status, state,
			execution_status, business_result, verification_status, verified_by,
			COALESCE(verified_at, '0001-01-01 00:00:00+00'::timestamptz), verification_note,
			confidence, error_code, result_json, created_at, updated_at
			FROM eoi_core.eep_session WHERE tenant_id=$1 AND session_id=$2`, tenantID, sessionID).
			Scan(&item.ID, &item.RequestID, &item.GrantID, &item.RequesterID, &item.ActorID, &item.AuthorizerID,
				&item.OwnerID, &item.AdapterKind, &item.Capability, &item.EntityType, &item.EntityID, &item.Command,
				&item.ModelVersion, &item.Status, &item.State, &item.ExecutionStatus, &item.BusinessResult,
				&item.VerificationStatus, &item.VerifiedBy, &verifiedAt, &item.VerificationNote,
				&item.Confidence, &item.ErrorCode, &raw, &item.CreatedAt, &item.UpdatedAt)
		if err != nil {
			return err
		}
		if !verifiedAt.IsZero() {
			item.VerifiedAt = &verifiedAt
		}
		item.TenantID = tenantID
		_ = json.Unmarshal(raw, &item.Result)
		rows, err := tx.Query(ctx, `SELECT seq, type, detail, at FROM eoi_core.eep_event
			WHERE tenant_id=$1 AND session_id=$2 ORDER BY seq`, tenantID, sessionID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var ev eep.Event
			if err := rows.Scan(&ev.Seq, &ev.Type, &ev.Detail, &ev.At); err != nil {
				return err
			}
			item.Events = append(item.Events, ev)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		rows.Close()
		evRows, err := tx.Query(ctx, `SELECT evidence_id, kind, uri, sha256, detail, at FROM eoi_core.eep_evidence
			WHERE tenant_id=$1 AND session_id=$2 ORDER BY at`, tenantID, sessionID)
		if err != nil {
			return err
		}
		defer evRows.Close()
		for evRows.Next() {
			var evidence eep.Evidence
			var detail []byte
			if err := evRows.Scan(&evidence.ID, &evidence.Kind, &evidence.URI, &evidence.SHA256, &detail, &evidence.At); err != nil {
				return err
			}
			evidence.Detail = string(detail)
			item.Evidence = append(item.Evidence, evidence)
		}
		if err := evRows.Err(); err != nil {
			return err
		}
		sess = &item
		return nil
	})
	if err != nil {
		return nil, err
	}
	return sess, nil
}

func (s *Service) ReportUnknownResult(ctx context.Context, tenantID, sessionID, requestID, payload string) error {
	return s.RecordUnknownResult(ctx, tenantID, sessionID, requestID, payload)
}

func (s *Service) RecordUnknownResult(ctx context.Context, tenantID, sessionID, requestID, payload string) error {
	if sessionID == "" || requestID == "" {
		return fmt.Errorf("session and request are required")
	}
	return TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		raw := payload
		if raw == "" {
			raw = "{}"
		}
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.eep_unknown_result
			(tenant_id, unknown_id, session_id, request_id, status, payload)
			VALUES ($1,$2,$3,$4,'open',$5::jsonb)`,
			tenantID, "unknown:"+requestID, sessionID, requestID, raw)
		return err
	})
}

func (s *Service) UnknownResults(ctx context.Context, tenantID string) ([]eep.UnknownResult, error) {
	out := []eep.UnknownResult{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT unknown_id, session_id, request_id, status, payload, created_at, resolved_at, resolved_by
			FROM eoi_core.eep_unknown_result WHERE tenant_id=$1 AND status='open' ORDER BY created_at`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var item eep.UnknownResult
			var payload []byte
			if err := rows.Scan(&item.ID, &item.SessionID, &item.RequestID, &item.Status, &payload, &item.CreatedAt, &item.ResolvedAt, &item.ResolvedBy); err != nil {
				return err
			}
			item.TenantID = tenantID
			item.Payload = string(payload)
			out = append(out, item)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) ResolveUnknownResult(ctx context.Context, tenantID, id, resolvedBy, status string) error {
	if status != "resolved" && status != "compensated" && status != "rejected" {
		return fmt.Errorf("invalid unknown result resolution %q", status)
	}
	return TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		ct, err := tx.Exec(ctx, `UPDATE eoi_core.eep_unknown_result
			SET status=$1, resolved_at=now(), resolved_by=$2
			WHERE tenant_id=$3 AND unknown_id=$4 AND status='open'`, status, resolvedBy, tenantID, id)
		if err != nil {
			return err
		}
		if ct.RowsAffected() == 0 {
			return fmt.Errorf("unknown result %s not found or already resolved", id)
		}
		return nil
	})
}
