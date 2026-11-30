package provider

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fakeStore struct {
	jobs      []Job
	conn      *Connection
	completed []string
	status    []string
	next      []time.Time
}

func (f *fakeStore) ClaimJobs(context.Context, string, int) ([]Job, error) { return f.jobs, nil }
func (f *fakeStore) ClaimJobsFor(ctx context.Context, tenantID string, limit int, owner string, lease time.Duration) ([]Job, error) {
	for i := range f.jobs {
		f.jobs[i].LeaseOwner = owner
		f.jobs[i].FencingToken++
	}
	return f.jobs, nil
}
func (f *fakeStore) Connection(context.Context, string, string) (*Connection, error) {
	return f.conn, nil
}
func (f *fakeStore) CompleteJob(_ context.Context, job Job, status string, _ int, _, _ string, next time.Time) error {
	f.completed = append(f.completed, job.JobID)
	f.status = append(f.status, status)
	f.next = append(f.next, next)
	return nil
}

type fakeKMS struct{ data map[string][]byte }

func (f fakeKMS) Decrypt(_ context.Context, _, keyID, _ string) ([]byte, error) {
	return f.data[keyID], nil
}

type fakeUnknownSink struct {
	tenantID, sessionID, requestID, payload string
}

func (f *fakeUnknownSink) RecordUnknownResult(_ context.Context, tenantID, sessionID, requestID, payload string) error {
	f.tenantID, f.sessionID, f.requestID, f.payload = tenantID, sessionID, requestID, payload
	return nil
}

func TestWorkerDeliversSignedRequest(t *testing.T) {
	var gotSig, gotAuth string
	var body []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		gotSig = r.Header.Get("X-EOI-Signature")
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	store := &fakeStore{
		jobs: []Job{{TenantID: "t1", JobID: "j1", RequestID: "r1", ProviderID: "wms", Payload: json.RawMessage(`{"order":"1"}`), MaxAttempts: 3}},
		conn: &Connection{TenantID: "t1", ProviderID: "wms", Kind: "http", Endpoint: server.URL, Enabled: true,
			AuthCiphertext: "x", AuthKeyID: "auth", HMACCiphertext: "y", HMACKeyID: "hmac"},
	}
	secret := []byte("signing-secret")
	w := &Worker{Store: store, KMS: fakeKMS{data: map[string][]byte{"auth": []byte("Bearer token"), "hmac": secret}}}
	count, err := w.RunOnce(t.Context())
	if err != nil || count != 1 {
		t.Fatalf("count=%d err=%v", count, err)
	}
	if len(store.status) != 1 || store.status[0] != "succeeded" {
		t.Fatalf("status = %+v", store.status)
	}
	if gotAuth != "Bearer token" {
		t.Fatalf("auth header = %q", gotAuth)
	}
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write(body)
	if gotSig != "sha256="+hex.EncodeToString(mac.Sum(nil)) {
		t.Fatalf("signature = %q body=%s", gotSig, body)
	}
}

func TestWorkerRetriesTransientAndFailsPermanent(t *testing.T) {
	cases := []struct {
		name       string
		statusCode int
		wantStatus string
		wantNext   bool
	}{
		{"retry", http.StatusInternalServerError, "retry", true},
		{"permanent", http.StatusBadRequest, "failed", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.statusCode)
			}))
			defer server.Close()
			now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			store := &fakeStore{
				jobs: []Job{{TenantID: "t1", JobID: "j1", RequestID: "r1", ProviderID: "wms", Payload: json.RawMessage(`{}`), Attempts: 1, MaxAttempts: 4}},
				conn: &Connection{TenantID: "t1", ProviderID: "wms", Endpoint: server.URL, Enabled: true},
			}
			w := &Worker{Store: store, Now: func() time.Time { return now }}
			_, _ = w.RunOnce(t.Context())
			if len(store.status) != 1 || store.status[0] != tc.wantStatus {
				t.Fatalf("status = %+v want %s", store.status, tc.wantStatus)
			}
			if tc.wantNext && store.next[0].IsZero() {
				t.Fatalf("expected next attempt")
			}
			if !tc.wantNext && !store.next[0].IsZero() {
				t.Fatalf("unexpected next attempt")
			}
		})
	}
}

func TestWorkerMarksExhaustedRetryAsDeadLetter(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	store := &fakeStore{
		jobs: []Job{{TenantID: "t1", JobID: "j1", RequestID: "r1", ProviderID: "wms", Payload: json.RawMessage(`{}`), Attempts: 3, MaxAttempts: 4}},
		conn: &Connection{TenantID: "t1", ProviderID: "wms", Endpoint: server.URL, Enabled: true},
	}
	w := &Worker{Store: store}
	_, _ = w.RunOnce(t.Context())
	if len(store.status) != 1 || store.status[0] != "dead_letter" {
		t.Fatalf("status = %+v want dead_letter", store.status)
	}
	if !store.next[0].IsZero() {
		t.Fatalf("dead letter must not schedule another attempt")
	}
}

func TestWorkerRecordsTerminalFailureAsUnknown(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()
	store := &fakeStore{
		jobs: []Job{{TenantID: "t1", JobID: "j1", RequestID: "r1", SessionID: "s1", ExecutionID: "e1", ProviderID: "wms", Payload: json.RawMessage(`{}`)}},
		conn: &Connection{TenantID: "t1", ProviderID: "wms", Endpoint: server.URL, Enabled: true},
	}
	sink := &fakeUnknownSink{}
	w := &Worker{Store: store, UnknownSink: sink}
	_, _ = w.RunOnce(t.Context())
	if len(store.status) != 1 || store.status[0] != "failed" {
		t.Fatalf("status = %+v", store.status)
	}
	if sink.sessionID != "s1" || sink.requestID != "r1" || sink.tenantID != "t1" || sink.payload == "" {
		t.Fatalf("unknown sink = %+v", sink)
	}
}

func TestWorkerRejectsUnsafeEndpoint(t *testing.T) {
	store := &fakeStore{
		jobs: []Job{{TenantID: "t1", JobID: "j1", ProviderID: "wms", Payload: json.RawMessage(`{}`)}},
		conn: &Connection{Endpoint: "http://provider.example.com", Enabled: true},
	}
	w := &Worker{Store: store}
	_, _ = w.RunOnce(t.Context())
	if len(store.status) != 1 || store.status[0] != "failed" {
		t.Fatalf("status = %+v", store.status)
	}
	if !strings.Contains(store.status[0], "failed") {
		t.Fatalf("unexpected status")
	}
}
