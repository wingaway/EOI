package api

import (
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"eoi/internal/billing"
	"eoi/internal/payment"
)

func (s *Server) billing(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.authn(w, r, tenant, "billing.read"); !ok {
		return
	}
	if !s.controlReady(w) {
		return
	}
	sub, err := s.control.Billing(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	usage, err := s.control.Usage(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"subscription": sub, "usage": usage})
}

func (s *Server) usage(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.authn(w, r, tenant, "billing.read"); !ok {
		return
	}
	if !s.controlReady(w) {
		return
	}
	usage, err := s.control.Usage(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, usage)
}

func (s *Server) invoices(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.authn(w, r, tenant, "billing.read"); !ok {
		return
	}
	if !s.controlReady(w) {
		return
	}
	limit := queryLimit(r, 100, 500)
	items, err := s.control.Invoices(r.Context(), tenant, limit)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "invoices": items})
}

func (s *Server) createCheckout(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.authn(w, r, tenant, "billing.manage"); !ok {
		return
	}
	if !s.controlReady(w) {
		return
	}
	if s.payments == nil {
		writeError(w, http.StatusServiceUnavailable, "payment gateway is not configured")
		return
	}
	var body struct {
		InvoiceID string `json:"invoice_id"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.InvoiceID) == "" {
		writeError(w, http.StatusBadRequest, "invoice_id is required")
		return
	}
	inv, err := s.control.Invoice(r.Context(), tenant, body.InvoiceID)
	if err != nil {
		writeAppError(w, err)
		return
	}
	if inv.Status != "open" {
		writeError(w, http.StatusConflict, "invoice is not open")
		return
	}
	if inv.AmountCents <= 0 {
		writeError(w, http.StatusBadRequest, "invoice amount must be greater than zero")
		return
	}
	session, err := s.payments.CreateCheckout(r.Context(), payment.CheckoutRequest{
		TenantID: tenant, InvoiceID: inv.InvoiceID, AmountCents: inv.AmountCents,
		Currency: inv.Currency, Description: inv.Description,
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, "payment gateway error: "+err.Error())
		return
	}
	if err := s.control.SetInvoiceSession(r.Context(), tenant, inv.InvoiceID, session.ID); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"invoice_id": inv.InvoiceID, "checkout_url": session.URL, "session_id": session.ID,
	})
}

func (s *Server) stripeWebhook(w http.ResponseWriter, r *http.Request) {
	if s.payments == nil || s.control == nil {
		writeError(w, http.StatusServiceUnavailable, "payment gateway is not configured")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes+1))
	if err != nil || len(body) > maxBodyBytes {
		writeError(w, http.StatusBadRequest, "invalid webhook body")
		return
	}
	event, err := s.payments.ParseWebhook(body, r.Header.Get("Stripe-Signature"), time.Now().UTC())
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid webhook: "+err.Error())
		return
	}
	if event.Type != "checkout.session.completed" && event.Type != "checkout.session.async_payment_succeeded" && event.Type != "checkout.session.async_payment_failed" {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ignored"})
		return
	}
	if !event.Paid {
		writeJSON(w, http.StatusOK, map[string]string{"status": "not_paid"})
		return
	}
	inv, err := s.control.Invoice(r.Context(), event.TenantID, event.InvoiceID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invoice not found for payment event")
		return
	}
	if event.AmountCents > 0 && event.AmountCents != inv.AmountCents {
		writeError(w, http.StatusBadRequest, "payment amount does not match invoice")
		return
	}
	if event.Currency != "" && !strings.EqualFold(event.Currency, inv.Currency) {
		writeError(w, http.StatusBadRequest, "payment currency does not match invoice")
		return
	}
	if _, err := s.control.MarkInvoicePaid(r.Context(), event.TenantID, event.InvoiceID, event.SessionID); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "paid"})
}

func (s *Server) apiKeys(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.authn(w, r, tenant, "apikey.manage"); !ok {
		return
	}
	if !s.controlReady(w) {
		return
	}
	keys, err := s.control.ListAPIKeys(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "keys": keys})
}

func (s *Server) createAPIKey(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	p, ok := s.authn(w, r, tenant, "apikey.manage")
	if !ok {
		return
	}
	if !s.controlReady(w) {
		return
	}
	var body struct {
		Name        string   `json:"name"`
		ActorID     string   `json:"actor_id"`
		Roles       []string `json:"roles"`
		Permissions []string `json:"permissions"`
		ExpiresAt   string   `json:"expires_at"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.ActorID == "" {
		body.ActorID = p.ActorID
	}
	if len(body.Roles) == 0 {
		body.Roles = append([]string(nil), p.Roles...)
	}
	if len(body.Permissions) == 0 {
		body.Permissions = append([]string(nil), p.Permissions...)
	}
	for _, permission := range body.Permissions {
		if !p.Allows(permission) {
			writeError(w, http.StatusForbidden, "api key permission exceeds caller permissions")
			return
		}
	}
	expires := time.Now().UTC().Add(365 * 24 * time.Hour)
	if body.ExpiresAt != "" {
		parsed, err := time.Parse(time.RFC3339, body.ExpiresAt)
		if err != nil {
			writeError(w, http.StatusBadRequest, "expires_at must be RFC3339")
			return
		}
		expires = parsed
	}
	raw, record, err := s.control.CreateAPIKey(r.Context(), tenant, body.ActorID, body.Name, body.Roles, body.Permissions, &expires)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"api_key": raw, "key": record})
}

func (s *Server) revokeAPIKey(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.authn(w, r, tenant, "apikey.manage"); !ok {
		return
	}
	if !s.controlReady(w) {
		return
	}
	if err := s.control.RevokeAPIKey(r.Context(), tenant, r.PathValue("prefix")); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "revoked"})
}

func (s *Server) providers(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.authn(w, r, tenant, "provider.read"); !ok {
		return
	}
	if !s.controlReady(w) {
		return
	}
	items, err := s.control.Providers(r.Context(), tenant)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "providers": items})
}

func (s *Server) createProvider(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.authn(w, r, tenant, "provider.manage"); !ok {
		return
	}
	if !s.controlReady(w) {
		return
	}
	var body struct {
		ProviderID   string   `json:"provider_id"`
		Kind         string   `json:"kind"`
		Endpoint     string   `json:"endpoint"`
		Capabilities []string `json:"capabilities"`
		Auth         string   `json:"auth"`
		HMACSecret   string   `json:"hmac_secret"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	public, secret, err := s.control.CreateProvider(r.Context(), tenant, body.ProviderID, body.Kind, body.Endpoint, body.Capabilities, body.Auth, body.HMACSecret)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"provider": public, "hmac_secret": secret})
}

func (s *Server) patchProvider(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.authn(w, r, tenant, "provider.manage"); !ok {
		return
	}
	if !s.controlReady(w) {
		return
	}
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.Enabled == nil {
		writeError(w, http.StatusBadRequest, "enabled is required")
		return
	}
	if err := s.control.SetProviderEnabled(r.Context(), tenant, r.PathValue("provider"), *body.Enabled); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) providerJobs(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.authn(w, r, tenant, "provider.read"); !ok {
		return
	}
	if !s.controlReady(w) {
		return
	}
	items, err := s.control.ProviderJobs(r.Context(), tenant, r.URL.Query().Get("status"), queryLimit(r, 100, 500))
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": tenant, "jobs": items})
}

func (s *Server) retryProviderJob(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("tenant")
	if _, ok := s.authn(w, r, tenant, "provider.manage"); !ok {
		return
	}
	if !s.controlReady(w) {
		return
	}
	if err := s.control.RetryProviderJob(r.Context(), tenant, r.PathValue("job")); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "retried"})
}

func (s *Server) platformOverview(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.platformAuth(w, r); !ok {
		return
	}
	if !s.controlReady(w) {
		return
	}
	overview, err := s.control.PlatformOverview(r.Context())
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, overview)
}

func (s *Server) platformPlans(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.platformAuth(w, r); !ok {
		return
	}
	if !s.controlReady(w) {
		return
	}
	plans, err := s.control.Plans(r.Context())
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"plans": plans})
}

func (s *Server) platformTenants(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.platformAuth(w, r); !ok {
		return
	}
	if !s.controlReady(w) {
		return
	}
	tenants, err := s.control.Tenants(r.Context())
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenants": tenants})
}

func (s *Server) createTenant(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.platformAuth(w, r); !ok {
		return
	}
	if !s.controlReady(w) {
		return
	}
	var body struct {
		TenantID string `json:"tenant_id"`
		Name     string `json:"name"`
		PlanCode string `json:"plan_code"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if !validTenantID(body.TenantID) {
		writeError(w, http.StatusBadRequest, "tenant_id must be 3..63 lowercase letters, digits, underscore or hyphen")
		return
	}
	if body.PlanCode == "" {
		body.PlanCode = "free"
	}
	if err := s.control.ProvisionTenant(r.Context(), body.TenantID, body.Name, body.PlanCode); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"tenant_id": body.TenantID, "status": "provisioned"})
}

func (s *Server) platformSetPlan(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.platformAuth(w, r); !ok {
		return
	}
	if !s.controlReady(w) {
		return
	}
	var body struct {
		PlanCode string `json:"plan_code"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	sub, err := s.control.SetPlan(r.Context(), r.PathValue("tenant"), body.PlanCode)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sub)
}

func (s *Server) platformSetStatus(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.platformAuth(w, r); !ok {
		return
	}
	if !s.controlReady(w) {
		return
	}
	var body struct {
		Status string `json:"status"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if err := s.control.SetTenantStatus(r.Context(), r.PathValue("tenant"), body.Status); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (s *Server) platformInvoices(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.platformAuth(w, r); !ok {
		return
	}
	if !s.controlReady(w) {
		return
	}
	tenant := strings.TrimSpace(r.URL.Query().Get("tenant"))
	limit := queryLimit(r, 100, 500)
	if tenant != "" {
		items, err := s.control.Invoices(r.Context(), tenant, limit)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"invoices": items})
		return
	}
	tenants, err := s.control.Tenants(r.Context())
	if err != nil {
		writeAppError(w, err)
		return
	}
	items := make([]billing.Invoice, 0)
	for _, t := range tenants {
		part, err := s.control.Invoices(r.Context(), t.TenantID, limit)
		if err != nil {
			continue
		}
		items = append(items, part...)
	}
	writeJSON(w, http.StatusOK, map[string]any{"invoices": items})
}

func (s *Server) createInvoice(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.platformAuth(w, r); !ok {
		return
	}
	if !s.controlReady(w) {
		return
	}
	var body struct {
		TenantID    string `json:"tenant_id"`
		PeriodStart string `json:"period_start"`
		PeriodEnd   string `json:"period_end"`
		AmountCents int64  `json:"amount_cents"`
		Currency    string `json:"currency"`
		Description string `json:"description"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.TenantID == "" {
		writeError(w, http.StatusBadRequest, "tenant_id is required")
		return
	}
	start, err := parseDate(body.PeriodStart)
	if err != nil {
		writeError(w, http.StatusBadRequest, "period_start must be YYYY-MM-DD")
		return
	}
	end, err := parseDate(body.PeriodEnd)
	if err != nil {
		writeError(w, http.StatusBadRequest, "period_end must be YYYY-MM-DD")
		return
	}
	inv, err := s.control.CreateInvoice(r.Context(), body.TenantID, start, end, body.AmountCents, body.Currency, body.Description)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, inv)
}

// generateInvoices is the recurring-billing entry point: one invoice per paying
// tenant per period, idempotent on rerun.
func (s *Server) generateInvoices(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.platformAuth(w, r); !ok {
		return
	}
	if !s.controlReady(w) {
		return
	}
	var body struct {
		PeriodStart string `json:"period_start"`
	}
	if r.ContentLength > 0 && !decodeJSON(w, r, &body) {
		return
	}
	start := time.Now().UTC()
	if body.PeriodStart != "" {
		parsed, err := parseDate(body.PeriodStart)
		if err != nil {
			writeError(w, http.StatusBadRequest, "period_start must be YYYY-MM-DD")
			return
		}
		start = parsed
	}
	invoices, err := s.control.GenerateSubscriptionInvoices(r.Context(), start)
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"generated": len(invoices), "invoices": invoices})
}

func (s *Server) platformPayInvoice(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.platformAuth(w, r); !ok {
		return
	}
	if !s.controlReady(w) {
		return
	}
	tenant := strings.TrimSpace(r.URL.Query().Get("tenant"))
	if tenant == "" {
		writeError(w, http.StatusBadRequest, "tenant query parameter is required")
		return
	}
	inv, err := s.control.MarkInvoicePaid(r.Context(), tenant, r.PathValue("invoice"), "manual")
	if err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, inv)
}

func (s *Server) platformVoidInvoice(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.platformAuth(w, r); !ok {
		return
	}
	if !s.controlReady(w) {
		return
	}
	tenant := strings.TrimSpace(r.URL.Query().Get("tenant"))
	if tenant == "" {
		writeError(w, http.StatusBadRequest, "tenant query parameter is required")
		return
	}
	if err := s.control.VoidInvoice(r.Context(), tenant, r.PathValue("invoice")); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "void"})
}

func (s *Server) platformProviderJobs(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.platformAuth(w, r); !ok {
		return
	}
	if !s.controlReady(w) {
		return
	}
	tenant := strings.TrimSpace(r.URL.Query().Get("tenant"))
	status := r.URL.Query().Get("status")
	limit := queryLimit(r, 100, 500)
	if tenant != "" {
		items, err := s.control.ProviderJobs(r.Context(), tenant, status, limit)
		if err != nil {
			writeAppError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"jobs": items})
		return
	}
	tenants, err := s.control.Tenants(r.Context())
	if err != nil {
		writeAppError(w, err)
		return
	}
	var all []any
	for _, t := range tenants {
		items, err := s.control.ProviderJobs(r.Context(), t.TenantID, status, limit)
		if err != nil {
			continue
		}
		for _, item := range items {
			all = append(all, item)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"jobs": all})
}

func (s *Server) platformRetryProviderJob(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.platformAuth(w, r); !ok {
		return
	}
	if !s.controlReady(w) {
		return
	}
	var body struct {
		TenantID string `json:"tenant_id"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.TenantID == "" {
		writeError(w, http.StatusBadRequest, "tenant_id is required")
		return
	}
	if err := s.control.RetryProviderJob(r.Context(), body.TenantID, r.PathValue("job")); err != nil {
		writeAppError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "retried"})
}

func queryLimit(r *http.Request, def, max int) int {
	limit := def
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err == nil && n > 0 && n <= max {
			limit = n
		}
	}
	return limit
}

func parseDate(value string) (time.Time, error) {
	if strings.TrimSpace(value) == "" {
		return time.Now().UTC(), nil
	}
	return time.Parse("2006-01-02", value)
}

func validTenantID(value string) bool {
	if len(value) < 3 || len(value) > 63 {
		return false
	}
	for _, ch := range value {
		if (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '_' || ch == '-' {
			continue
		}
		return false
	}
	return true
}
