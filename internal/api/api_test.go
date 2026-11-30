package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"eoi/internal/authn"
	"eoi/internal/eep"
	"eoi/internal/governance"
	"eoi/internal/model"
	"eoi/internal/runtime"
)

type fakeBackend struct {
	active       *model.Compiled
	auditEntries []governance.AuditEntry
}

func (f *fakeBackend) Get(context.Context, string, string, string) (*runtime.Instance, error) {
	return &runtime.Instance{State: "draft"}, nil
}
func (f *fakeBackend) Create(context.Context, string, string, string, map[string]any) (*runtime.Instance, error) {
	return &runtime.Instance{State: "draft"}, nil
}
func (f *fakeBackend) Execute(context.Context, eep.Request) (*eep.Result, error) {
	return &eep.Result{State: "confirmed"}, nil
}
func (f *fakeBackend) IssueGrant(context.Context, governance.Identity, eep.Grant) (*eep.Grant, error) {
	return &eep.Grant{ID: "g1"}, nil
}
func (f *fakeBackend) Audit(context.Context, string, int) ([]governance.AuditEntry, error) {
	return f.auditEntries, nil
}
func (f *fakeBackend) Allowed(context.Context, string, []string, string) (bool, error) {
	return true, nil
}
func (f *fakeBackend) ActiveModel(string) (*model.Compiled, bool) {
	if f.active == nil {
		return nil, false
	}
	return f.active, true
}
func (f *fakeBackend) Ready(context.Context) error { return nil }

func testAPI(t *testing.T, perms []string, rate, burst int) *httptest.Server {
	return testAPIWithStatus(t, perms, rate, burst, "")
}

type fakeTenantStatus struct {
	status string
}

func (f fakeTenantStatus) TenantStatus(context.Context, string) (string, error) {
	return f.status, nil
}

func testAPIWithStatus(t *testing.T, perms []string, rate, burst int, status string) *httptest.Server {
	t.Helper()
	c, err := model.Load("../../domainpacks/sales_order.json")
	if err != nil {
		t.Fatal(err)
	}
	return testAPIWithBackend(t, &fakeBackend{active: c}, perms, rate, burst, status)
}

func testAPIWithBackend(t *testing.T, fb *fakeBackend, perms []string, rate, burst int, status string) *httptest.Server {
	t.Helper()
	auth := authn.StaticAuthenticator{Token: "token-123456789012345678901", TenantID: "t1", ActorType: "human", ActorID: "u1", Roles: []string{"sales"}, Permissions: perms}
	cfg := Config{Backend: fb, Authenticator: auth, RatePerSecond: rate, RateBurst: burst}
	if status != "" {
		cfg.TenantStatus = fakeTenantStatus{status: status}
	}
	srv, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return httptest.NewServer(srv.Handler())
}

func TestAPIRejectsCrossTenantAndAnonymous(t *testing.T) {
	ts := testAPI(t, []string{"model.read"}, 100, 200)
	defer ts.Close()
	req, _ := http.NewRequest("GET", ts.URL+"/v1/tenants/t2/model", nil)
	req.Header.Set("Authorization", "Bearer token-123456789012345678901")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-tenant status = %d, want 403", resp.StatusCode)
	}
	resp.Body.Close()

	resp, err = http.Get(ts.URL + "/v1/tenants/t1/model")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous status = %d, want 401", resp.StatusCode)
	}
	resp.Body.Close()
}

func TestAPISuspendedTenantIsBlocked(t *testing.T) {
	ts := testAPIWithStatus(t, []string{"model.read"}, 100, 200, "suspended")
	defer ts.Close()
	req, _ := http.NewRequest("GET", ts.URL+"/v1/tenants/t1/model", nil)
	req.Header.Set("Authorization", "Bearer token-123456789012345678901")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("suspended tenant status = %d, want 403", resp.StatusCode)
	}
}

func TestAPIAuditExportCSV(t *testing.T) {
	c, err := model.Load("../../domainpacks/sales_order.json")
	if err != nil {
		t.Fatal(err)
	}
	fb := &fakeBackend{active: c, auditEntries: []governance.AuditEntry{{
		Seq: 1, TenantID: "t1", ActorID: "u1", Action: "execute", Subject: "req-1",
		Result: "success", PrevHash: "genesis", Hash: "hash-1", At: time.Date(2026, 11, 29, 15, 0, 0, 0, time.UTC),
	}}}
	ts := testAPIWithBackend(t, fb, []string{"audit.read"}, 100, 200, "")
	defer ts.Close()
	req, _ := http.NewRequest("GET", ts.URL+"/v1/tenants/t1/audit/export?format=csv&limit=10", nil)
	req.Header.Set("Authorization", "Bearer token-123456789012345678901")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("audit export status = %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/csv; charset=utf-8" {
		t.Fatalf("content type = %q", ct)
	}
	if count := resp.Header.Get("X-EOI-Audit-Count"); count != "1" {
		t.Fatalf("audit count = %q", count)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(body, []byte("seq,tenant_id,actor_id,action,subject,result,prev_hash,hash,at")) {
		t.Fatalf("missing CSV header: %s", body)
	}
	if !bytes.Contains(body, []byte("1,t1,u1,execute,req-1,success,genesis,hash-1,2026-11-29T15:00:00Z")) {
		t.Fatalf("missing CSV row: %s", body)
	}
}

func TestAPIAuditExportJobIsAsyncAndWORM(t *testing.T) {
	fb := &fakeBackend{auditEntries: []governance.AuditEntry{{
		Seq: 1, TenantID: "t1", ActorID: "u1", Action: "execute", Subject: "req-1", Result: "success", Hash: "h1", At: time.Now().UTC(),
	}}}
	ts := testAPIWithBackend(t, fb, []string{"audit.read"}, 100, 200, "")
	defer ts.Close()
	req, _ := http.NewRequest("POST", ts.URL+"/v1/tenants/t1/audit/exports", bytes.NewReader([]byte(`{"format":"csv"}`)))
	req.Header.Set("Authorization", "Bearer token-123456789012345678901")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("enqueue status = %d", resp.StatusCode)
	}
	var job struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&job)
	resp.Body.Close()
	if job.ID == "" {
		t.Fatal("missing audit export job id")
	}
	var done struct {
		Status   string `json:"status"`
		Artifact struct {
			SHA256     string `json:"sha256"`
			WORMLocked bool   `json:"worm_locked"`
		} `json:"artifact"`
	}
	for i := 0; i < 20; i++ {
		req, _ := http.NewRequest("GET", ts.URL+"/v1/tenants/t1/audit/exports/"+job.ID, nil)
		req.Header.Set("Authorization", "Bearer token-123456789012345678901")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = json.NewDecoder(resp.Body).Decode(&done)
		resp.Body.Close()
		if done.Status == "succeeded" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if done.Status != "succeeded" || done.Artifact.SHA256 == "" || !done.Artifact.WORMLocked {
		t.Fatalf("audit export job = %+v", done)
	}
}

func TestAPIPermissionDenied(t *testing.T) {
	ts := testAPI(t, []string{"model.read"}, 100, 200)
	defer ts.Close()
	req, _ := http.NewRequest("POST", ts.URL+"/v1/tenants/t1/execute", bytes.NewReader([]byte(`{}`)))
	req.Header.Set("Authorization", "Bearer token-123456789012345678901")
	req.Header.Set("X-Tenant-ID", "t1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("permission status = %d, want 403", resp.StatusCode)
	}
	resp.Body.Close()
}

func TestAPIMalformedJSON(t *testing.T) {
	ts := testAPI(t, []string{"execution.request"}, 100, 200)
	defer ts.Close()
	req, _ := http.NewRequest("POST", ts.URL+"/v1/tenants/t1/execute", bytes.NewReader([]byte(`{"unknown":true}`)))
	req.Header.Set("Authorization", "Bearer token-123456789012345678901")
	req.Header.Set("X-Tenant-ID", "t1")
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("malformed status = %d, want 400", resp.StatusCode)
	}
	resp.Body.Close()
}

func TestAPIModelShape(t *testing.T) {
	ts := testAPI(t, []string{"model.read"}, 100, 200)
	defer ts.Close()
	req, _ := http.NewRequest("GET", ts.URL+"/v1/tenants/t1/model", nil)
	req.Header.Set("Authorization", "Bearer token-123456789012345678901")
	req.Header.Set("X-Tenant-ID", "t1")
	req.Header.Set("X-Request-ID", "client-request-123")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("model status = %d", resp.StatusCode)
	}
	if resp.Header.Get("X-Request-ID") != "client-request-123" {
		t.Fatalf("request id not echoed: %q", resp.Header.Get("X-Request-ID"))
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["id"] != "sales_order" {
		t.Fatalf("model id = %v", body["id"])
	}
	if _, ok := body["commands"]; !ok {
		t.Fatalf("model response has no commands: %+v", body)
	}
}

func TestAPIRateLimit(t *testing.T) {
	ts := testAPI(t, []string{"model.read"}, 1, 1)
	defer ts.Close()
	do := func() int {
		req, _ := http.NewRequest("GET", ts.URL+"/v1/tenants/t1/model", nil)
		req.Header.Set("Authorization", "Bearer token-123456789012345678901")
		req.Header.Set("X-Tenant-ID", "t1")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}
	if got := do(); got != http.StatusOK {
		t.Fatalf("first status = %d", got)
	}
	if got := do(); got != http.StatusTooManyRequests {
		t.Fatalf("second status = %d, want 429", got)
	}
}
