package pg

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestApprovalQueueLifecycle(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()
	pool, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	svc := New(pool)
	tenant := fmt.Sprintf("approval_%d", time.Now().UnixNano())
	if err := svc.EnsureTenant(ctx, tenant, "approval test"); err != nil {
		t.Fatal(err)
	}
	if err := svc.PutApproval(ctx, tenant, "a1", "SalesOrder/SO-1", "sales_order.confirm", "pending-approver", false); err != nil {
		t.Fatal(err)
	}
	rows, err := svc.ListApprovals(ctx, tenant)
	if err != nil || len(rows) != 1 || rows[0]["status"] != "pending" {
		t.Fatalf("pending rows = %+v, %v", rows, err)
	}
	decision, err := svc.DecideApproval(ctx, tenant, "a1", "approver-1", true)
	if err != nil || decision["status"] != "approved" {
		t.Fatalf("approve decision = %+v, %v", decision, err)
	}
	rows, _ = svc.ListApprovals(ctx, tenant)
	if len(rows) != 1 || rows[0]["status"] != "approved" || rows[0]["approver_id"] != "approver-1" {
		t.Fatalf("approved rows = %+v", rows)
	}

	if err := svc.PutApproval(ctx, tenant, "a2", "SalesOrder/SO-2", "sales_order.confirm", "pending-approver", false); err != nil {
		t.Fatal(err)
	}
	decision, err = svc.DecideApproval(ctx, tenant, "a2", "approver-2", false)
	if err != nil || decision["status"] != "rejected" {
		t.Fatalf("reject decision = %+v, %v", decision, err)
	}
	rows, _ = svc.ListApprovals(ctx, tenant)
	if len(rows) != 2 {
		t.Fatalf("rows = %+v", rows)
	}
	var rejected bool
	for _, row := range rows {
		if row["id"] == "a2" && row["status"] == "rejected" {
			rejected = true
		}
	}
	if !rejected {
		t.Fatalf("rejected row missing: %+v", rows)
	}
}
