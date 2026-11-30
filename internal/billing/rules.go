package billing

import (
	"fmt"
	"time"
)

// TaxRule is a deterministic VAT/GST calculation. Rates are basis points so
// invoices never depend on floating-point rounding.
type TaxRule struct {
	Country   string `json:"country"`
	RateBPS   int64  `json:"rate_bps"`
	Inclusive bool   `json:"inclusive"`
	Label     string `json:"label"`
}

func CalculateTax(amountCents int64, rule TaxRule) (taxCents, totalCents int64) {
	if amountCents < 0 || rule.RateBPS < 0 {
		return 0, 0
	}
	if rule.Inclusive {
		tax := amountCents * rule.RateBPS / (10000 + rule.RateBPS)
		return tax, amountCents
	}
	taxCents = amountCents * rule.RateBPS / 10000
	return taxCents, amountCents + taxCents
}

type RefundPolicy struct {
	MaxPercentBPS  int64 `json:"max_percent_bps"`
	RestockingBPS  int64 `json:"restocking_bps"`
	MinAmountCents int64 `json:"min_amount_cents"`
}

// QuoteRefund computes the refundable amount and restocking fee. It never
// returns more than the remaining unpaid amount, and it rejects over-refunds
// instead of silently clamping them.
func QuoteRefund(invoiceCents, alreadyRefundedCents, requestedCents int64, policy RefundPolicy) (approvedCents, feeCents int64, err error) {
	if invoiceCents <= 0 || requestedCents <= 0 || alreadyRefundedCents < 0 {
		return 0, 0, fmt.Errorf("invoice, requested and already-refunded amounts are invalid")
	}
	if policy.MaxPercentBPS <= 0 || policy.MaxPercentBPS > 10000 {
		return 0, 0, fmt.Errorf("refund max_percent_bps must be 1..10000")
	}
	if policy.RestockingBPS < 0 || policy.RestockingBPS > 10000 {
		return 0, 0, fmt.Errorf("restocking_bps must be 0..10000")
	}
	remaining := invoiceCents - alreadyRefundedCents
	if remaining <= 0 {
		return 0, 0, fmt.Errorf("invoice is already fully refunded")
	}
	maxRefund := invoiceCents * policy.MaxPercentBPS / 10000
	if maxRefund > remaining {
		maxRefund = remaining
	}
	if requestedCents > maxRefund {
		return 0, 0, fmt.Errorf("requested refund exceeds policy maximum %d", maxRefund)
	}
	if policy.MinAmountCents > 0 && requestedCents < policy.MinAmountCents {
		return 0, 0, fmt.Errorf("requested refund is below minimum %d", policy.MinAmountCents)
	}
	fee := requestedCents * policy.RestockingBPS / 10000
	approved := requestedCents - fee
	if approved < 0 {
		approved = 0
	}
	return approved, fee, nil
}

type DunningStep struct {
	AfterDays int    `json:"after_days"`
	Action    string `json:"action"`
}

type DunningPolicy struct {
	GraceDays int           `json:"grace_days"`
	Steps     []DunningStep `json:"steps"`
}

// DunningState returns the current stage and next action for an overdue
// invoice. Stages are deterministic so collections teams and customers see the
// same answer.
func DunningState(dueAt, now time.Time, policy DunningPolicy) (stage, action string, daysPastDue int) {
	if dueAt.IsZero() || now.Before(dueAt) {
		return "not_due", "none", 0
	}
	daysPastDue = int(now.Sub(dueAt).Hours() / 24)
	stage = "grace"
	action = "remind"
	if daysPastDue > policy.GraceDays {
		stage = "collections"
		action = "escalate"
	}
	for i := len(policy.Steps) - 1; i >= 0; i-- {
		if daysPastDue >= policy.Steps[i].AfterDays {
			return "dunning", policy.Steps[i].Action, daysPastDue
		}
	}
	if daysPastDue > policy.GraceDays {
		return stage, action, daysPastDue
	}
	return stage, action, daysPastDue
}

type Registration struct {
	TenantID  string `json:"tenant_id"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	Country   string `json:"country"`
	TrialPlan string `json:"trial_plan"`
	TrialDays int    `json:"trial_days"`
}

func (r Registration) Validate() error {
	if r.TenantID == "" || r.Name == "" || r.Email == "" || r.Country == "" {
		return fmt.Errorf("tenant, name, email and country are required")
	}
	if r.TrialPlan == "" || r.TrialDays <= 0 || r.TrialDays > 90 {
		return fmt.Errorf("trial_plan and trial_days 1..90 are required")
	}
	return nil
}
