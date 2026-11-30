package pg

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"eoi/internal/billing"
	"eoi/internal/enterprise"
	"eoi/internal/organization"
)

// TestPlanSeatAndFeatureGates proves plan fields are now enforced, not merely
// displayed: a fourth active member on the free plan is refused, and SCIM
// provisioning is denied when the plan's sso feature is false.
func TestPlanSeatAndFeatureGates(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, testDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	svc := New(pool)
	tenant := fmt.Sprintf("plangate_%d", time.Now().UnixNano())
	if err := svc.EnsureTenant(ctx, tenant, "plan gates"); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = svc.ResetTenant(context.Background(), tenant) }()
	if _, err := svc.AddOrganizationNode(ctx, tenant, organization.Node{
		ID: "clinic", TenantID: tenant, Name: "Clinic", Kind: "business_unit",
	}); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 3; i++ {
		if _, err := svc.AddOrganizationMember(ctx, tenant, organization.Member{
			MemberID: fmt.Sprintf("m-%d", i), NodeID: "clinic",
			UserID: fmt.Sprintf("oidc:user%d", i), Name: fmt.Sprintf("User %d", i), Role: "member", Active: true,
		}); err != nil {
			t.Fatalf("member %d: %v", i, err)
		}
	}
	if _, err := svc.AddOrganizationMember(ctx, tenant, organization.Member{
		MemberID: "m-4", NodeID: "clinic", UserID: "oidc:user4", Name: "User 4", Role: "member", Active: true,
	}); !errors.Is(err, billing.ErrSeatQuotaExceeded) {
		t.Fatalf("fourth seat should be refused, got %v", err)
	}
	sub, err := svc.Billing(ctx, tenant)
	if err != nil {
		t.Fatal(err)
	}
	if sub.SeatsUsed != 3 || sub.SeatQuota != 3 {
		t.Fatalf("billing seat usage not reported: used=%d quota=%d", sub.SeatsUsed, sub.SeatQuota)
	}
	// Free plan has sso=false.
	if _, err := svc.PutSCIMUser(ctx, tenant, enterprise.SCIMUser{
		UserName: "alice@example.com", Active: true,
	}); !errors.Is(err, billing.ErrFeatureNotAllowed) {
		t.Fatalf("SCIM on free plan should be denied, got %v", err)
	}
	if _, err := svc.SetPlan(ctx, tenant, "enterprise"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PutSCIMUser(ctx, tenant, enterprise.SCIMUser{
		UserName: "alice@example.com", Active: true,
	}); err != nil {
		t.Fatalf("SCIM on enterprise plan should pass: %v", err)
	}
}

// TestSubscriptionInvoicesAreGeneratedOnce proves recurring billing now runs in
// the system and is idempotent per period.
func TestSubscriptionInvoicesAreGeneratedOnce(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, testDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	svc := New(pool)
	tenant := fmt.Sprintf("autoinvoice_%d", time.Now().UnixNano())
	if err := svc.EnsureTenant(ctx, tenant, "auto invoice"); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = svc.ResetTenant(context.Background(), tenant) }()
	if _, err := svc.SetPlan(ctx, tenant, "team"); err != nil {
		t.Fatal(err)
	}
	period := time.Now().UTC()
	first, err := svc.GenerateSubscriptionInvoices(ctx, period)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, inv := range first {
		if inv.TenantID == tenant {
			found = true
			if inv.AmountCents != 29900 {
				t.Fatalf("invoice amount=%d, want plan price 29900", inv.AmountCents)
			}
		}
	}
	if !found {
		t.Fatalf("no invoice generated for %s (generated %d)", tenant, len(first))
	}
	second, err := svc.GenerateSubscriptionInvoices(ctx, period)
	if err != nil {
		t.Fatal(err)
	}
	for _, inv := range second {
		if inv.TenantID == tenant {
			t.Fatalf("duplicate subscription invoice created: %+v", inv)
		}
	}
}
