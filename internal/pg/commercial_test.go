package pg

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"eoi/internal/billing"
)

func TestInvoiceCheckoutSessionLifecycle(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()
	pool, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tenant := fmt.Sprintf("billing_%d", time.Now().UnixNano())
	svc := New(pool)
	if err := svc.ProvisionTenant(ctx, tenant, "Billing test", "team"); err != nil {
		t.Fatal(err)
	}
	inv, err := svc.CreateInvoice(ctx, tenant, time.Now().UTC(), time.Now().UTC().AddDate(0, 1, 0), 29900, "USD", "Team plan")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetInvoiceSession(ctx, tenant, inv.InvoiceID, "cs_test_123"); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Invoice(ctx, tenant, inv.InvoiceID)
	if err != nil {
		t.Fatal(err)
	}
	if got.StripeSession != "cs_test_123" || got.Status != "open" {
		t.Fatalf("invoice = %+v", got)
	}
	paid, err := svc.MarkInvoicePaid(ctx, tenant, inv.InvoiceID, "cs_test_123")
	if err != nil {
		t.Fatal(err)
	}
	if paid.Status != "paid" || paid.PaidAt == nil {
		t.Fatalf("paid invoice = %+v", paid)
	}
	if err := svc.SetInvoiceSession(ctx, tenant, inv.InvoiceID, "cs_other"); !errors.Is(err, billing.ErrInvoiceNotOpen) {
		t.Fatalf("set session on paid invoice err = %v", err)
	}
	if _, err := svc.Invoice(ctx, tenant, "inv-missing"); !errors.Is(err, billing.ErrInvoiceNotFound) {
		t.Fatalf("missing invoice err = %v", err)
	}
}
