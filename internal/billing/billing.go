// Package billing defines the commercial control-plane records shared by the
// PostgreSQL service, HTTP API, and operator console. It contains no payment
// processor logic; Stripe integration lives in a separate adapter.
package billing

import (
	"errors"
	"fmt"
	"time"
)

var (
	ErrPlanNotFound      = errors.New("plan not found")
	ErrQuotaExceeded     = errors.New("execution quota exceeded")
	ErrSeatQuotaExceeded = errors.New("seat quota exceeded")
	ErrFeatureNotAllowed = errors.New("plan feature not enabled")
	ErrInvoiceNotFound   = errors.New("invoice not found")
	ErrInvoiceNotOpen    = errors.New("invoice is not open")
)

type Plan struct {
	Code              string         `json:"plan_code"`
	Name              string         `json:"name"`
	MonthlyPriceCents int64          `json:"monthly_price_cents"`
	ExecutionQuota    int64          `json:"execution_quota"`
	SeatQuota         int            `json:"seat_quota"`
	RateLimit         int            `json:"rate_limit"`
	RateBurst         int            `json:"rate_burst"`
	Features          map[string]any `json:"features"`
	Active            bool           `json:"active"`
}

type Subscription struct {
	TenantID       string    `json:"tenant_id"`
	PlanCode       string    `json:"plan_code"`
	PlanName       string    `json:"plan_name"`
	Status         string    `json:"status"`
	ExecutionQuota int64     `json:"execution_quota"`
	SeatQuota      int       `json:"seat_quota"`
	SeatsUsed      int       `json:"seats_used"`
	RateLimit      int       `json:"rate_limit"`
	RateBurst      int       `json:"rate_burst"`
	PeriodStart    time.Time `json:"period_start"`
	PeriodEnd      time.Time `json:"period_end"`
	MonthlyPrice   int64     `json:"monthly_price_cents"`
}

type Usage struct {
	TenantID      string    `json:"tenant_id"`
	PeriodStart   time.Time `json:"period_start"`
	Executions    int64     `json:"executions"`
	Grants        int64     `json:"grants"`
	ProviderCalls int64     `json:"provider_calls"`
	APIRequests   int64     `json:"api_requests"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type Invoice struct {
	TenantID      string     `json:"tenant_id"`
	InvoiceID     string     `json:"invoice_id"`
	PeriodStart   time.Time  `json:"period_start"`
	PeriodEnd     time.Time  `json:"period_end"`
	AmountCents   int64      `json:"amount_cents"`
	Currency      string     `json:"currency"`
	Status        string     `json:"status"`
	DueAt         *time.Time `json:"due_at,omitempty"`
	PaidAt        *time.Time `json:"paid_at,omitempty"`
	Description   string     `json:"description"`
	StripeSession string     `json:"stripe_session_id,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

type TenantSummary struct {
	TenantID  string    `json:"tenant_id"`
	Name      string    `json:"name"`
	Status    string    `json:"status"`
	PlanCode  string    `json:"plan_code"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Overview struct {
	Tenants             int   `json:"tenants"`
	ActiveTenants       int   `json:"active_tenants"`
	MRRCents            int64 `json:"mrr_cents"`
	ExecutionsThisMonth int64 `json:"executions_this_month"`
	ProviderJobsPending int64 `json:"provider_jobs_pending"`
	ProviderJobsFailed  int64 `json:"provider_jobs_failed"`
}

func (p Plan) Unlimited() bool { return p.ExecutionQuota < 0 }

func (p Plan) QuotaLabel() string {
	if p.Unlimited() {
		return "unlimited"
	}
	return fmt.Sprintf("%d", p.ExecutionQuota)
}
