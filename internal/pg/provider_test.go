package pg

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"eoi/internal/eep"
	"eoi/internal/governance"
	"eoi/internal/kms"
	"eoi/internal/model"
	"eoi/internal/provider"
)

func TestProviderOutboxWorkerEndToEnd(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()
	pool, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tenant := fmt.Sprintf("provider_%d", time.Now().UnixNano())
	svc := New(pool)
	kp, err := kms.LoadLocal(filepath.Join(t.TempDir(), "kms.json"), true)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetKMS(kp)
	c, err := model.Load("../../domainpacks/sales_order.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.ProvisionTenant(ctx, tenant, "", "free"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Load(ctx, tenant, c); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetRolePermission(ctx, tenant, "operator", "sales_order.confirm"); err != nil {
		t.Fatal(err)
	}
	secret := "provider-hmac-secret"
	var received []byte
	var signature string
	providerServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received, _ = io.ReadAll(r.Body)
		signature = r.Header.Get("X-EOI-Signature")
		if r.Header.Get("Authorization") != "Bearer provider-token" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		if r.Header.Get("Idempotency-Key") == "" {
			t.Errorf("missing idempotency key")
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer providerServer.Close()
	if _, _, err := svc.CreateProvider(ctx, tenant, "wms", "http", providerServer.URL, []string{"sales.confirm"}, "Bearer provider-token", secret); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, tenant, "SalesOrder", "o1", map[string]any{"customer_id": "c1", "amount": 10}); err != nil {
		t.Fatal(err)
	}
	actor := governance.Identity{TenantID: tenant, ID: "human-1", Kind: "human", Roles: []string{"operator"}}
	g, err := svc.IssueGrant(ctx, actor, eep.Grant{
		ID: "g1", TenantID: tenant, OwnerID: "owner-1", OwnerKind: "human", ActorID: actor.ID,
		Capability: "sales.confirm", EntityType: "SalesOrder", EntityID: "o1",
		Permission: "sales_order.confirm", MaxCalls: 2, ExpiresAt: time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	req := eep.Request{ID: "r1", TenantID: tenant, Actor: actor, GrantID: g.ID, Capability: "sales.confirm", EntityType: "SalesOrder", EntityID: "o1", Command: "ConfirmOrder"}
	result, err := svc.Execute(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.ProviderJobs) == 0 {
		t.Fatalf("execution produced no provider jobs: %+v", result)
	}
	worker := &provider.Worker{Store: svc, KMS: kp, TenantID: tenant}
	if count, err := worker.RunOnce(ctx); err != nil || count < 1 {
		t.Fatalf("worker count=%d err=%v", count, err)
	}
	jobs, err := svc.ProviderJobs(ctx, tenant, "", 10)
	if err != nil || len(jobs) != 1 || jobs[0].Status != "succeeded" {
		t.Fatalf("jobs = %+v err=%v", jobs, err)
	}
	if !json.Valid(received) {
		t.Fatalf("received body is not json: %s", received)
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(received)
	if signature != "sha256="+hex.EncodeToString(mac.Sum(nil)) {
		t.Fatalf("signature = %q body=%s", signature, received)
	}
	usage, err := svc.Usage(ctx, tenant)
	if err != nil || usage.ProviderCalls != 1 {
		t.Fatalf("provider usage = %+v err=%v", usage, err)
	}
	// Idempotent execution replay does not create a second outbox job.
	if _, err := svc.Execute(ctx, req); err != nil {
		t.Fatal(err)
	}
	jobs, err = svc.ProviderJobs(ctx, tenant, "", 10)
	if err != nil || len(jobs) != 1 {
		t.Fatalf("replay jobs = %+v err=%v", jobs, err)
	}
}
