package billing

import (
	"testing"
	"time"
)

func TestTaxCalculationExclusiveAndInclusive(t *testing.T) {
	tax, total := CalculateTax(10000, TaxRule{Country: "CN", RateBPS: 600})
	if tax != 600 || total != 10600 {
		t.Fatalf("exclusive tax=%d total=%d", tax, total)
	}
	tax, total = CalculateTax(10600, TaxRule{Country: "CN", RateBPS: 600, Inclusive: true})
	if tax != 600 || total != 10600 {
		t.Fatalf("inclusive tax=%d total=%d", tax, total)
	}
	if tax, total := CalculateTax(-5, TaxRule{RateBPS: 600}); tax != 0 || total != 0 {
		t.Fatalf("negative tax=%d total=%d", tax, total)
	}
}

func TestRefundPolicyAndDunning(t *testing.T) {
	approved, fee, err := QuoteRefund(10000, 0, 5000, RefundPolicy{MaxPercentBPS: 8000, RestockingBPS: 500})
	if err != nil || approved != 4750 || fee != 250 {
		t.Fatalf("refund approved=%d fee=%d err=%v", approved, fee, err)
	}
	if _, _, err := QuoteRefund(10000, 9000, 2000, RefundPolicy{MaxPercentBPS: 8000}); err == nil {
		t.Fatal("over-refund must fail")
	}
	if _, _, err := QuoteRefund(10000, 0, 100, RefundPolicy{MaxPercentBPS: 8000, MinAmountCents: 500}); err == nil {
		t.Fatal("below-minimum refund must fail")
	}
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	policy := DunningPolicy{GraceDays: 3, Steps: []DunningStep{{AfterDays: 7, Action: "email"}, {AfterDays: 14, Action: "collections"}}}
	stage, action, days := DunningState(now.AddDate(0, 0, -1), now, policy)
	if stage != "grace" || action != "remind" || days != 1 {
		t.Fatalf("grace state=%s action=%s days=%d", stage, action, days)
	}
	stage, action, days = DunningState(now.AddDate(0, 0, -20), now, policy)
	if stage != "dunning" || action != "collections" || days != 20 {
		t.Fatalf("dunning state=%s action=%s days=%d", stage, action, days)
	}
}

func TestTenantRegistrationValidation(t *testing.T) {
	r := Registration{TenantID: "t1", Name: "Clinic", Email: "ops@clinic.test", Country: "CN", TrialPlan: "team", TrialDays: 14}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	r.TrialDays = 0
	if err := r.Validate(); err == nil {
		t.Fatal("missing trial days must fail")
	}
}
