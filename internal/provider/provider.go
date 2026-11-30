// Package provider executes side effects through registered outbound
// connections. Jobs are claimed from PostgreSQL with SKIP LOCKED and retried
// with bounded exponential backoff; the external receiver must honor the
// idempotency key.
package provider

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Connection struct {
	TenantID       string
	ProviderID     string
	Kind           string
	Endpoint       string
	Capabilities   []string
	AuthCiphertext string
	AuthKeyID      string
	HMACCiphertext string
	HMACKeyID      string
	Enabled        bool
}

type Job struct {
	TenantID    string
	JobID       string
	RequestID   string
	SessionID   string
	ExecutionID string
	ProviderID  string
	Capability  string
	Payload     json.RawMessage
	Attempts    int
	MaxAttempts int
	// LeaseOwner and FencingToken identify the worker instance that owns the
	// job. A completion from a stale worker (lease expired, job re-claimed) is
	// rejected instead of overwriting the current owner's result.
	LeaseOwner   string
	FencingToken int64
}

type Store interface {
	ClaimJobs(ctx context.Context, tenantID string, limit int) ([]Job, error)
	// ClaimJobsFor leases jobs to one worker. The returned jobs carry the lease
	// owner and a monotonically increasing fencing token.
	ClaimJobsFor(ctx context.Context, tenantID string, limit int, owner string, lease time.Duration) ([]Job, error)
	Connection(ctx context.Context, tenantID, providerID string) (*Connection, error)
	CompleteJob(ctx context.Context, job Job, status string, responseStatus int, responseBody, lastError string, nextAttempt time.Time) error
}

type Decrypter interface {
	Decrypt(ctx context.Context, ciphertext, keyID, aad string) ([]byte, error)
}

// UnknownSink records a terminally failed provider job as an open execution
// unknown. It is not a retry queue: the job is already failed or dead-lettered.
type UnknownSink interface {
	RecordUnknownResult(ctx context.Context, tenantID, sessionID, requestID, payload string) error
}

// MetricSink records provider SLO observations. It is optional so existing
// embedded workers keep their current behaviour.
type MetricSink interface {
	RecordProviderMetric(ctx context.Context, tenantID, providerID, capability string, success bool, latency time.Duration) error
}

type Worker struct {
	Store       Store
	KMS         Decrypter
	UnknownSink UnknownSink
	MetricSink  MetricSink
	HTTPClient  *http.Client
	Batch       int
	TenantID    string
	Owner       string
	Lease       time.Duration
	Now         func() time.Time
}

func (w *Worker) RunOnce(ctx context.Context) (int, error) {
	if w.Store == nil {
		return 0, fmt.Errorf("provider store is required")
	}
	batch := w.Batch
	if batch <= 0 {
		batch = 10
	}
	jobs, err := w.Store.ClaimJobsFor(ctx, w.TenantID, batch, w.Owner, w.Lease)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, job := range jobs {
		if err := w.deliver(ctx, job); err != nil {
			log.Printf("provider job %s failed: %v", job.JobID, err)
		}
		count++
	}
	return count, nil
}

func (w *Worker) Run(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 5 * time.Second
	}
	if _, err := w.RunOnce(ctx); err != nil {
		log.Printf("provider worker: %v", err)
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if _, err := w.RunOnce(ctx); err != nil {
				log.Printf("provider worker: %v", err)
			}
		}
	}
}

func (w *Worker) deliver(ctx context.Context, job Job) error {
	conn, err := w.Store.Connection(ctx, job.TenantID, job.ProviderID)
	if err != nil {
		return w.fail(ctx, job, 0, "", fmt.Errorf("load provider: %w", err), false)
	}
	if !conn.Enabled {
		return w.fail(ctx, job, 0, "", fmt.Errorf("provider is disabled"), false)
	}
	if conn.Kind != "" && conn.Kind != "http" {
		return w.fail(ctx, job, 0, "", fmt.Errorf("unsupported provider kind %q", conn.Kind), false)
	}
	endpoint, err := url.Parse(conn.Endpoint)
	if err != nil || endpoint.Scheme == "" || endpoint.Host == "" {
		return w.fail(ctx, job, 0, "", fmt.Errorf("invalid provider endpoint"), false)
	}
	if endpoint.Scheme != "https" && !loopback(endpoint.Hostname()) {
		return w.fail(ctx, job, 0, "", fmt.Errorf("provider endpoint must use https outside loopback"), false)
	}
	if endpoint.User != nil {
		return w.fail(ctx, job, 0, "", fmt.Errorf("provider endpoint must not contain userinfo"), false)
	}
	body, err := json.Marshal(job.Payload)
	if err != nil {
		return w.fail(ctx, job, 0, "", err, false)
	}
	var auth string
	if conn.AuthCiphertext != "" && w.KMS != nil {
		raw, err := w.KMS.Decrypt(ctx, conn.AuthCiphertext, conn.AuthKeyID, aad(job.TenantID, job.ProviderID, "auth"))
		if err != nil {
			return w.fail(ctx, job, 0, "", fmt.Errorf("decrypt provider auth: %w", err), false)
		}
		auth = string(raw)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.String(), bytes.NewReader(body))
	if err != nil {
		return w.fail(ctx, job, 0, "", err, false)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Idempotency-Key", job.RequestID+":"+job.ProviderID)
	req.Header.Set("X-EOI-Request-ID", job.RequestID)
	req.Header.Set("X-EOI-Job-ID", job.JobID)
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	if conn.HMACCiphertext != "" && w.KMS != nil {
		secret, err := w.KMS.Decrypt(ctx, conn.HMACCiphertext, conn.HMACKeyID, aad(job.TenantID, job.ProviderID, "hmac"))
		if err != nil {
			return w.fail(ctx, job, 0, "", fmt.Errorf("decrypt provider hmac: %w", err), false)
		}
		mac := hmac.New(sha256.New, secret)
		_, _ = mac.Write(body)
		req.Header.Set("X-EOI-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	}
	client := w.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	started := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		w.recordMetric(ctx, job, false, time.Since(started))
		return w.fail(ctx, job, 0, "", err, true)
	}
	defer resp.Body.Close()
	latency := time.Since(started)
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		w.recordMetric(ctx, job, true, latency)
		return w.Store.CompleteJob(ctx, job, "succeeded", resp.StatusCode, string(respBody), "", time.Time{})
	}
	w.recordMetric(ctx, job, false, latency)
	retry := resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusRequestTimeout
	errMsg := fmt.Sprintf("provider returned status %d", resp.StatusCode)
	return w.fail(ctx, job, resp.StatusCode, string(respBody), fmt.Errorf("%s", errMsg), retry)
}

func (w *Worker) recordMetric(ctx context.Context, job Job, success bool, latency time.Duration) {
	if w.MetricSink == nil {
		return
	}
	if err := w.MetricSink.RecordProviderMetric(ctx, job.TenantID, job.ProviderID, job.Capability, success, latency); err != nil {
		log.Printf("provider job %s: record metric failed: %v", job.JobID, err)
	}
}

func (w *Worker) fail(ctx context.Context, job Job, status int, body string, cause error, retry bool) error {
	attempts := job.Attempts + 1
	maxAttempts := job.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = 5
	}
	next := time.Time{}
	if retry && attempts < maxAttempts {
		delay := time.Duration(1<<min(attempts, 8)) * time.Minute
		if w.Now != nil {
			next = w.Now().Add(delay)
		} else {
			next = time.Now().UTC().Add(delay)
		}
	}
	statusText := "failed"
	if retry {
		if next.IsZero() {
			statusText = "dead_letter"
		} else {
			statusText = "retry"
		}
	}
	lastError := ""
	if cause != nil {
		lastError = cause.Error()
	}
	if err := w.Store.CompleteJob(ctx, job, statusText, status, body, lastError, next); err != nil {
		return fmt.Errorf("%v; record job: %w", cause, err)
	}
	if statusText == "failed" || statusText == "dead_letter" {
		w.recordUnknown(ctx, job, statusText, status, lastError)
	}
	return cause
}

func (w *Worker) recordUnknown(ctx context.Context, job Job, status string, responseStatus int, lastError string) {
	if w.UnknownSink == nil || job.SessionID == "" {
		return
	}
	payload, _ := json.Marshal(map[string]any{
		"job_id": job.JobID, "provider_id": job.ProviderID, "capability": job.Capability,
		"execution_id": job.ExecutionID, "status": status, "response_status": responseStatus,
		"last_error": lastError,
	})
	if err := w.UnknownSink.RecordUnknownResult(ctx, job.TenantID, job.SessionID, job.RequestID, string(payload)); err != nil {
		log.Printf("provider job %s: record unknown failed: %v", job.JobID, err)
	}
}

func aad(tenantID, providerID, kind string) string {
	return strings.Join([]string{tenantID, providerID, kind}, "|")
}

func loopback(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	return host == "localhost" || host == "127.0.0.1" || host == "::1" || strings.HasPrefix(host, "127.")
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
