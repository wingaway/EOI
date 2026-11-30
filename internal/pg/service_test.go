package pg

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"eoi/internal/eep"
	"eoi/internal/governance"
	"eoi/internal/model"
	"eoi/internal/runtime"
)

func testDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("EOI_TEST_DSN")
	if dsn == "" {
		dsn = os.Getenv("EOI_PG_DSN")
	}
	if dsn == "" {
		t.Skip("EOI_TEST_DSN/EOI_PG_DSN not set; skipping PostgreSQL integration test")
	}
	// Tests create and reset tenants. Pointing them at the pilot database
	// pollutes real operating views (the P10 audit found 272 test tenants in
	// the pilot DB), so refuse that unless the operator explicitly opts in.
	if !strings.Contains(dsn, "eoi_core_test") && os.Getenv("EOI_ALLOW_PILOT_TESTS") != "1" {
		t.Fatalf("refusing to run PostgreSQL tests against %q: set EOI_TEST_DSN to an isolated test database (or EOI_ALLOW_PILOT_TESTS=1)", dsn)
	}
	return dsn
}

func TestPostgresServiceEndToEnd(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()
	pool, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if appDSN := strings.TrimSpace(os.Getenv("EOI_PG_APP_DSN")); appDSN != "" {
		appPool, err := Open(ctx, appDSN)
		if err != nil {
			t.Fatal(err)
		}
		defer appPool.Close()
		if err := VerifyTenantRLS(ctx, appPool, "rls_probe_"+time.Now().Format("150405")); err != nil {
			t.Fatal(err)
		}
	}

	tenant := fmt.Sprintf("pgtest_%d", time.Now().UnixNano())
	svc := New(pool)
	c, err := model.Load("../../domainpacks/sales_order.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Load(ctx, tenant, c); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetRolePermission(ctx, tenant, "operator", "sales_order.confirm"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, tenant, "SalesOrder", "o1", map[string]any{"customer_id": "c1", "amount": 10}); err != nil {
		t.Fatal(err)
	}
	actor := governance.Identity{TenantID: tenant, ID: "human-1", Kind: "human", Roles: []string{"operator"}}
	g, err := svc.IssueGrant(ctx, actor, eep.Grant{
		ID: "g1", TenantID: tenant, OwnerID: "owner-1", OwnerKind: "human", ActorID: actor.ID,
		Capability: "sales.confirm", EntityType: "SalesOrder", EntityID: "o1",
		Permission: "sales_order.confirm", MaxCalls: 1, ExpiresAt: time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	req := eep.Request{ID: "r1", TenantID: tenant, Actor: actor, GrantID: g.ID, Capability: "sales.confirm", EntityType: "SalesOrder", EntityID: "o1", Command: "ConfirmOrder"}
	res, err := svc.Execute(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if res.State != "confirmed" {
		t.Fatalf("state = %s", res.State)
	}
	sess, err := svc.EEPSession(ctx, tenant, res.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	if sess.Status != "succeeded" || len(sess.Events) != 4 || len(sess.Evidence) == 0 {
		t.Fatalf("session = %+v", sess)
	}
	if err := svc.RecordUnknownResult(ctx, tenant, res.SessionID, "mystery-1", `{"reason":"provider timeout"}`); err != nil {
		t.Fatal(err)
	}
	unknown, err := svc.UnknownResults(ctx, tenant)
	if err != nil || len(unknown) != 1 {
		t.Fatalf("unknown = %+v, %v", unknown, err)
	}
	if err := svc.ResolveUnknownResult(ctx, tenant, unknown[0].ID, actor.ID, "resolved"); err != nil {
		t.Fatal(err)
	}
	if res2, err := svc.Execute(ctx, req); err != nil || res2.RequestID != "r1" {
		t.Fatalf("idempotent replay = %+v, %v", res2, err)
	}

	restarted := New(pool)
	if err := restarted.LoadActive(ctx, tenant); err != nil {
		t.Fatal(err)
	}
	inst, err := restarted.Get(ctx, tenant, "SalesOrder", "o1")
	if err != nil {
		t.Fatal(err)
	}
	if inst.State != "confirmed" {
		t.Fatalf("restart state = %s", inst.State)
	}
	if _, ok := restarted.ActiveModel(tenant); !ok {
		t.Fatal("active model not loaded")
	}
	audit, err := restarted.Audit(ctx, tenant, 10)
	if err != nil || len(audit) == 0 {
		t.Fatalf("audit = %v, %v", audit, err)
	}

	other := tenant + "_b"
	if err := restarted.EnsureTenant(ctx, other, "B"); err != nil {
		t.Fatal(err)
	}
	if _, err := restarted.Get(ctx, other, "SalesOrder", "o1"); !errors.Is(err, runtime.ErrNotFound) {
		t.Fatalf("cross-tenant read error = %v", err)
	}
}
