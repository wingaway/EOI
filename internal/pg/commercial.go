package pg

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"eoi/internal/billing"
	"eoi/internal/governance"
)

func (s *Service) Plans(ctx context.Context) ([]billing.Plan, error) {
	rows, err := s.pool.Query(ctx, `SELECT plan_code, name, monthly_price_cents, execution_quota, seat_quota, rate_limit, rate_burst, features, active
		FROM eoi_core.plan_catalog ORDER BY monthly_price_cents, plan_code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []billing.Plan
	for rows.Next() {
		var p billing.Plan
		var features []byte
		if err := rows.Scan(&p.Code, &p.Name, &p.MonthlyPriceCents, &p.ExecutionQuota, &p.SeatQuota, &p.RateLimit, &p.RateBurst, &features, &p.Active); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(features, &p.Features)
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Service) Billing(ctx context.Context, tenantID string) (*billing.Subscription, error) {
	var sub billing.Subscription
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT tp.tenant_id, tp.plan_code, pc.name, tp.status, tp.execution_quota,
			tp.seat_quota, tp.rate_limit, tp.rate_burst, tp.period_start, tp.period_end, pc.monthly_price_cents,
			(SELECT count(*) FROM eoi_core.organization_member m WHERE m.tenant_id=tp.tenant_id AND m.active)
			FROM eoi_core.tenant_plan tp
			JOIN eoi_core.plan_catalog pc ON pc.plan_code = tp.plan_code
			WHERE tp.tenant_id=$1`, tenantID).
			Scan(&sub.TenantID, &sub.PlanCode, &sub.PlanName, &sub.Status, &sub.ExecutionQuota,
				&sub.SeatQuota, &sub.RateLimit, &sub.RateBurst, &sub.PeriodStart, &sub.PeriodEnd, &sub.MonthlyPrice,
				&sub.SeatsUsed)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, billing.ErrPlanNotFound
	}
	return &sub, err
}

func (s *Service) ProvisionTenant(ctx context.Context, tenantID, name, planCode string) error {
	if strings.TrimSpace(planCode) == "" {
		planCode = "free"
	}
	if err := s.EnsureTenant(ctx, tenantID, name); err != nil {
		return err
	}
	if _, err := s.SetPlan(ctx, tenantID, planCode); err != nil {
		return err
	}
	for _, permission := range []string{"model.read", "entity.read", "entity.write", "grant.issue", "execution.request", "execution.verify", "audit.read", "billing.read", "billing.manage", "apikey.manage", "provider.read", "provider.manage"} {
		if err := s.SetRolePermission(ctx, tenantID, "admin", permission); err != nil {
			return err
		}
	}
	for _, permission := range []string{"model.read", "entity.read", "audit.read", "billing.read"} {
		if err := s.SetRolePermission(ctx, tenantID, "viewer", permission); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) SetPlan(ctx context.Context, tenantID, planCode string) (*billing.Subscription, error) {
	var plan billing.Plan
	var features []byte
	err := s.pool.QueryRow(ctx, `SELECT plan_code, name, monthly_price_cents, execution_quota, seat_quota, rate_limit, rate_burst, features, active
		FROM eoi_core.plan_catalog WHERE plan_code=$1 AND active`, planCode).
		Scan(&plan.Code, &plan.Name, &plan.MonthlyPriceCents, &plan.ExecutionQuota, &plan.SeatQuota, &plan.RateLimit, &plan.RateBurst, &features, &plan.Active)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, billing.ErrPlanNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := s.EnsureTenant(ctx, tenantID, ""); err != nil {
		return nil, err
	}
	periodStart := time.Now().UTC()
	periodStart = time.Date(periodStart.Year(), periodStart.Month(), 1, 0, 0, 0, 0, time.UTC)
	periodEnd := periodStart.AddDate(0, 1, 0)
	err = TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.tenant_plan SET plan_code=$1, execution_quota=$2, seat_quota=$3,
			rate_limit=$4, rate_burst=$5, period_start=$6, period_end=$7, updated_at=now()
			WHERE tenant_id=$8`, plan.Code, plan.ExecutionQuota, plan.SeatQuota, plan.RateLimit, plan.RateBurst, periodStart, periodEnd, tenantID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.platform_directory SET plan_code=$1, updated_at=now() WHERE tenant_id=$2`, plan.Code, tenantID); err != nil {
			return err
		}
		return appendAuditTx(ctx, tx, governance.AuditEntry{TenantID: tenantID, ActorID: "platform", Action: "plan", Subject: plan.Code, Result: "changed"})
	})
	if err != nil {
		return nil, err
	}
	return s.Billing(ctx, tenantID)
}

func (s *Service) Usage(ctx context.Context, tenantID string) (*billing.Usage, error) {
	var usage billing.Usage
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT tenant_id, period_start, executions, grants, provider_calls, api_requests, updated_at
			FROM eoi_core.tenant_usage WHERE tenant_id=$1 AND period_start=date_trunc('month', now())::date`, tenantID).
			Scan(&usage.TenantID, &usage.PeriodStart, &usage.Executions, &usage.Grants, &usage.ProviderCalls, &usage.APIRequests, &usage.UpdatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			now := time.Now().UTC()
			usage = billing.Usage{TenantID: tenantID, PeriodStart: time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)}
			return nil
		}
		return err
	})
	return &usage, err
}

func (s *Service) Invoices(ctx context.Context, tenantID string, limit int) ([]billing.Invoice, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	var out []billing.Invoice
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT tenant_id, invoice_id, period_start, period_end, amount_cents, currency,
			status, due_at, paid_at, description, COALESCE(stripe_session_id,''), created_at
			FROM eoi_core.invoice WHERE tenant_id=$1 ORDER BY period_start DESC, created_at DESC LIMIT $2`, tenantID, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var inv billing.Invoice
			var due, paid *time.Time
			if err := rows.Scan(&inv.TenantID, &inv.InvoiceID, &inv.PeriodStart, &inv.PeriodEnd, &inv.AmountCents,
				&inv.Currency, &inv.Status, &due, &paid, &inv.Description, &inv.StripeSession, &inv.CreatedAt); err != nil {
				return err
			}
			inv.DueAt, inv.PaidAt = due, paid
			out = append(out, inv)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) Invoice(ctx context.Context, tenantID, invoiceID string) (*billing.Invoice, error) {
	var inv billing.Invoice
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var due, paid *time.Time
		err := tx.QueryRow(ctx, `SELECT tenant_id, invoice_id, period_start, period_end, amount_cents, currency,
			status, due_at, paid_at, description, COALESCE(stripe_session_id,''), created_at
			FROM eoi_core.invoice WHERE tenant_id=$1 AND invoice_id=$2`, tenantID, invoiceID).
			Scan(&inv.TenantID, &inv.InvoiceID, &inv.PeriodStart, &inv.PeriodEnd, &inv.AmountCents,
				&inv.Currency, &inv.Status, &due, &paid, &inv.Description, &inv.StripeSession, &inv.CreatedAt)
		inv.DueAt, inv.PaidAt = due, paid
		if errors.Is(err, pgx.ErrNoRows) {
			return billing.ErrInvoiceNotFound
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return &inv, nil
}

func (s *Service) SetInvoiceSession(ctx context.Context, tenantID, invoiceID, sessionID string) error {
	if strings.TrimSpace(sessionID) == "" {
		return fmt.Errorf("checkout session is required")
	}
	return TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE eoi_core.invoice SET stripe_session_id=$1
			WHERE tenant_id=$2 AND invoice_id=$3 AND status='open'`, sessionID, tenantID, invoiceID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			var status string
			err := tx.QueryRow(ctx, `SELECT status FROM eoi_core.invoice WHERE tenant_id=$1 AND invoice_id=$2`, tenantID, invoiceID).Scan(&status)
			if errors.Is(err, pgx.ErrNoRows) {
				return billing.ErrInvoiceNotFound
			}
			if err != nil {
				return err
			}
			return billing.ErrInvoiceNotOpen
		}
		return appendAuditTx(ctx, tx, governance.AuditEntry{TenantID: tenantID, ActorID: "operator", Action: "invoice", Subject: invoiceID, Result: "checkout-created"})
	})
}

// GenerateSubscriptionInvoices turns each paying tenant's plan price into one
// invoice per period. Before this, invoices existed only when an operator typed
// them by hand, so recurring revenue was not actually billed by the system.
// It is idempotent: an existing subscription invoice for the same period is
// reused instead of duplicated.
func (s *Service) GenerateSubscriptionInvoices(ctx context.Context, periodStart time.Time) ([]billing.Invoice, error) {
	if periodStart.IsZero() {
		return nil, fmt.Errorf("period start is required")
	}
	periodStart = time.Date(periodStart.Year(), periodStart.Month(), 1, 0, 0, 0, 0, time.UTC)
	periodEnd := periodStart.AddDate(0, 1, 0)
	rows, err := s.pool.Query(ctx, `SELECT tp.tenant_id, pc.monthly_price_cents
		FROM eoi_core.tenant_plan tp
		JOIN eoi_core.plan_catalog pc ON pc.plan_code=tp.plan_code
		WHERE tp.status='active' AND pc.monthly_price_cents > 0
		ORDER BY tp.tenant_id`)
	if err != nil {
		return nil, err
	}
	type due struct {
		tenant string
		amount int64
	}
	var pending []due
	for rows.Next() {
		var d due
		if err := rows.Scan(&d.tenant, &d.amount); err != nil {
			rows.Close()
			return nil, err
		}
		pending = append(pending, d)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	out := []billing.Invoice{}
	for _, d := range pending {
		var exists bool
		if err := TenantTx(ctx, s.pool, d.tenant, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM eoi_core.invoice
				WHERE tenant_id=$1 AND period_start=$2 AND description LIKE 'Subscription %')`,
				d.tenant, periodStart).Scan(&exists)
		}); err != nil {
			return out, err
		}
		if exists {
			continue
		}
		inv, err := s.CreateInvoice(ctx, d.tenant, periodStart, periodEnd, d.amount, "USD", "Subscription "+periodStart.Format("2006-01"))
		if err != nil {
			return out, err
		}
		out = append(out, *inv)
	}
	return out, nil
}

func (s *Service) CreateInvoice(ctx context.Context, tenantID string, periodStart, periodEnd time.Time, amountCents int64, currency, description string) (*billing.Invoice, error) {
	if tenantID == "" || amountCents < 0 {
		return nil, fmt.Errorf("invalid invoice")
	}
	if currency == "" {
		currency = "USD"
	}
	if periodEnd.IsZero() {
		periodEnd = periodStart.AddDate(0, 1, 0)
	}
	invoiceID := "inv-" + randomID()
	now := time.Now().UTC()
	due := now.AddDate(0, 0, 14)
	inv := &billing.Invoice{
		TenantID: tenantID, InvoiceID: invoiceID, PeriodStart: periodStart, PeriodEnd: periodEnd,
		AmountCents: amountCents, Currency: currency, Status: "open", DueAt: &due,
		Description: description, CreatedAt: now,
	}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.invoice
			(tenant_id, invoice_id, period_start, period_end, amount_cents, currency, status, due_at, description)
			VALUES ($1,$2,$3,$4,$5,$6,'open',$7,$8)`,
			tenantID, invoiceID, periodStart, periodEnd, amountCents, currency, due, description); err != nil {
			return err
		}
		return appendAuditTx(ctx, tx, governance.AuditEntry{TenantID: tenantID, ActorID: "platform", Action: "invoice", Subject: invoiceID, Result: "issued"})
	})
	if err != nil {
		return nil, err
	}
	return inv, nil
}

func (s *Service) MarkInvoicePaid(ctx context.Context, tenantID, invoiceID string, stripeSession string) (*billing.Invoice, error) {
	var inv billing.Invoice
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		now := time.Now().UTC()
		tag, err := tx.Exec(ctx, `UPDATE eoi_core.invoice SET status='paid', paid_at=$1, stripe_session_id=NULLIF($2,'')
			WHERE tenant_id=$3 AND invoice_id=$4 AND status <> 'void'`, now, stripeSession, tenantID, invoiceID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return billing.ErrInvoiceNotFound
		}
		return tx.QueryRow(ctx, `SELECT tenant_id, invoice_id, period_start, period_end, amount_cents, currency,
			status, due_at, paid_at, description, COALESCE(stripe_session_id,''), created_at
			FROM eoi_core.invoice WHERE tenant_id=$1 AND invoice_id=$2`, tenantID, invoiceID).
			Scan(&inv.TenantID, &inv.InvoiceID, &inv.PeriodStart, &inv.PeriodEnd, &inv.AmountCents,
				&inv.Currency, &inv.Status, &inv.DueAt, &inv.PaidAt, &inv.Description, &inv.StripeSession, &inv.CreatedAt)
	})
	if err != nil {
		return nil, err
	}
	_ = s.AppendAudit(ctx, governance.AuditEntry{TenantID: tenantID, ActorID: "platform", Action: "invoice", Subject: invoiceID, Result: "paid"})
	return &inv, nil
}

func (s *Service) VoidInvoice(ctx context.Context, tenantID, invoiceID string) error {
	return TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE eoi_core.invoice SET status='void' WHERE tenant_id=$1 AND invoice_id=$2 AND status <> 'paid'`, tenantID, invoiceID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return billing.ErrInvoiceNotFound
		}
		return appendAuditTx(ctx, tx, governance.AuditEntry{TenantID: tenantID, ActorID: "platform", Action: "invoice", Subject: invoiceID, Result: "void"})
	})
}

func (s *Service) Tenants(ctx context.Context) ([]billing.TenantSummary, error) {
	rows, err := s.pool.Query(ctx, `SELECT tenant_id, name, status, plan_code, created_at, updated_at
		FROM eoi_core.platform_directory ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []billing.TenantSummary
	for rows.Next() {
		var t billing.TenantSummary
		if err := rows.Scan(&t.TenantID, &t.Name, &t.Status, &t.PlanCode, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Service) SetTenantStatus(ctx context.Context, tenantID, status string) error {
	if status != "active" && status != "suspended" {
		return fmt.Errorf("status must be active or suspended")
	}
	if err := s.EnsureTenant(ctx, tenantID, ""); err != nil {
		return err
	}
	return TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.tenant SET status=$1 WHERE tenant_id=$2`, status, tenantID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE eoi_core.platform_directory SET status=$1, updated_at=now() WHERE tenant_id=$2`, status, tenantID); err != nil {
			return err
		}
		// Notify all serving instances after commit. The status cache still has a
		// short TTL, so a missed notification degrades to bounded staleness rather
		// than an indefinite suspended/active state.
		if _, err := tx.Exec(ctx, `SELECT pg_notify('eoi_tenant_status', $1)`, tenantID); err != nil {
			return err
		}
		return appendAuditTx(ctx, tx, governance.AuditEntry{TenantID: tenantID, ActorID: "platform", Action: "tenant", Subject: status, Result: "changed"})
	})
}

func (s *Service) PlatformOverview(ctx context.Context) (*billing.Overview, error) {
	tenants, err := s.Tenants(ctx)
	if err != nil {
		return nil, err
	}
	out := &billing.Overview{Tenants: len(tenants)}
	for _, t := range tenants {
		if t.Status == "active" {
			out.ActiveTenants++
		}
		sub, err := s.Billing(ctx, t.TenantID)
		if err == nil && t.Status == "active" {
			out.MRRCents += sub.MonthlyPrice
		}
		usage, err := s.Usage(ctx, t.TenantID)
		if err == nil {
			out.ExecutionsThisMonth += usage.Executions
		}
		pending, failed, err := s.ProviderJobCounts(ctx, t.TenantID)
		if err == nil {
			out.ProviderJobsPending += pending
			out.ProviderJobsFailed += failed
		}
	}
	return out, nil
}
