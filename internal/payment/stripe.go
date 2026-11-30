// Package payment contains the payment-gateway boundary used by the commercial
// control plane. Stripe is the reference adapter; tests use a local fake API.
package payment

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var (
	ErrNotConfigured = errors.New("payment gateway is not configured")
	ErrInvalidAmount = errors.New("invoice amount must be greater than zero")
	ErrInvalidEvent  = errors.New("invalid payment event")
	ErrBadSignature  = errors.New("invalid payment webhook signature")
	ErrExpiredEvent  = errors.New("payment webhook timestamp outside tolerance")
)

type CheckoutRequest struct {
	TenantID     string
	InvoiceID    string
	AmountCents  int64
	Currency     string
	Description  string
	CustomerMail string
}

type CheckoutSession struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

type Event struct {
	ID          string
	Type        string
	TenantID    string
	InvoiceID   string
	SessionID   string
	AmountCents int64
	Currency    string
	Paid        bool
}

type Provider interface {
	Name() string
	CreateCheckout(ctx context.Context, req CheckoutRequest) (*CheckoutSession, error)
	ParseWebhook(payload []byte, signature string, now time.Time) (*Event, error)
}

type Stripe struct {
	SecretKey     string
	WebhookSecret string
	BaseURL       string
	SuccessURL    string
	CancelURL     string
	HTTPClient    *http.Client
	Now           func() time.Time
}

func NewStripe(secretKey, webhookSecret, baseURL, successURL, cancelURL string) (*Stripe, error) {
	if strings.TrimSpace(secretKey) == "" {
		return nil, fmt.Errorf("%w: stripe secret key is required", ErrNotConfigured)
	}
	if strings.TrimSpace(webhookSecret) == "" {
		return nil, fmt.Errorf("%w: stripe webhook secret is required", ErrNotConfigured)
	}
	if strings.TrimSpace(baseURL) == "" {
		baseURL = "https://api.stripe.com"
	}
	if strings.TrimSpace(successURL) == "" || strings.TrimSpace(cancelURL) == "" {
		return nil, fmt.Errorf("%w: success and cancel URLs are required", ErrNotConfigured)
	}
	return &Stripe{
		SecretKey: strings.TrimSpace(secretKey), WebhookSecret: strings.TrimSpace(webhookSecret),
		BaseURL: strings.TrimRight(baseURL, "/"), SuccessURL: successURL, CancelURL: cancelURL,
		HTTPClient: &http.Client{Timeout: 15 * time.Second},
		Now:        func() time.Time { return time.Now().UTC() },
	}, nil
}

func (s *Stripe) Name() string { return "stripe" }

func (s *Stripe) CreateCheckout(ctx context.Context, req CheckoutRequest) (*CheckoutSession, error) {
	if req.AmountCents <= 0 {
		return nil, ErrInvalidAmount
	}
	if req.TenantID == "" || req.InvoiceID == "" {
		return nil, fmt.Errorf("tenant and invoice are required")
	}
	currency := strings.ToLower(strings.TrimSpace(req.Currency))
	if currency == "" {
		currency = "usd"
	}
	description := strings.TrimSpace(req.Description)
	if description == "" {
		description = "EOI Core invoice " + req.InvoiceID
	}
	values := url.Values{}
	values.Set("mode", "payment")
	values.Set("success_url", s.SuccessURL)
	values.Set("cancel_url", s.CancelURL)
	values.Set("client_reference_id", req.TenantID+":"+req.InvoiceID)
	values.Set("metadata[tenant_id]", req.TenantID)
	values.Set("metadata[invoice_id]", req.InvoiceID)
	values.Set("line_items[0][quantity]", "1")
	values.Set("line_items[0][price_data][currency]", currency)
	values.Set("line_items[0][price_data][unit_amount]", strconv.FormatInt(req.AmountCents, 10))
	values.Set("line_items[0][price_data][product_data][name]", description)
	values.Set("payment_method_types[0]", "card")
	if strings.TrimSpace(req.CustomerMail) != "" {
		values.Set("customer_email", strings.TrimSpace(req.CustomerMail))
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, s.BaseURL+"/v1/checkout/sessions", strings.NewReader(values.Encode()))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+s.SecretKey)
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	httpReq.Header.Set("Idempotency-Key", "eoi-invoice-"+req.InvoiceID)
	client := s.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("stripe checkout: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, stripeError("create checkout", resp.StatusCode, body)
	}
	var session CheckoutSession
	if err := json.Unmarshal(body, &session); err != nil {
		return nil, fmt.Errorf("decode stripe checkout: %w", err)
	}
	if session.ID == "" || session.URL == "" {
		return nil, fmt.Errorf("stripe checkout returned an incomplete session")
	}
	return &session, nil
}

func (s *Stripe) ParseWebhook(payload []byte, signature string, now time.Time) (*Event, error) {
	if strings.TrimSpace(s.WebhookSecret) == "" {
		return nil, ErrNotConfigured
	}
	timestamp, signatures, err := parseSignatureHeader(signature)
	if err != nil {
		return nil, err
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	eventTime := time.Unix(timestamp, 0).UTC()
	if eventTime.After(now.Add(5*time.Minute)) || eventTime.Before(now.Add(-5*time.Minute)) {
		return nil, ErrExpiredEvent
	}
	mac := hmac.New(sha256.New, []byte(s.WebhookSecret))
	_, _ = mac.Write([]byte(strconv.FormatInt(timestamp, 10)))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write(payload)
	expected := mac.Sum(nil)
	valid := false
	for _, candidate := range signatures {
		raw, decodeErr := hex.DecodeString(candidate)
		if decodeErr == nil && hmac.Equal(expected, raw) {
			valid = true
			break
		}
	}
	if !valid {
		return nil, ErrBadSignature
	}
	var raw stripeEvent
	if err := json.Unmarshal(payload, &raw); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidEvent, err)
	}
	event := &Event{ID: raw.ID, Type: raw.Type, SessionID: raw.Data.Object.ID, AmountCents: raw.Data.Object.AmountTotal, Currency: raw.Data.Object.Currency}
	event.TenantID = raw.Data.Object.Metadata["tenant_id"]
	event.InvoiceID = raw.Data.Object.Metadata["invoice_id"]
	if event.TenantID == "" || event.InvoiceID == "" {
		if parts := strings.SplitN(raw.Data.Object.ClientReferenceID, ":", 2); len(parts) == 2 {
			event.TenantID, event.InvoiceID = parts[0], parts[1]
		}
	}
	switch raw.Type {
	case "checkout.session.completed":
		event.Paid = raw.Data.Object.PaymentStatus == "paid"
	case "checkout.session.async_payment_succeeded":
		event.Paid = true
	case "checkout.session.async_payment_failed":
		event.Paid = false
	default:
		return event, nil
	}
	if event.TenantID == "" || event.InvoiceID == "" {
		return nil, fmt.Errorf("%w: tenant_id and invoice_id metadata are required", ErrInvalidEvent)
	}
	return event, nil
}

type stripeEvent struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	Data struct {
		Object struct {
			ID                string            `json:"id"`
			ClientReferenceID string            `json:"client_reference_id"`
			AmountTotal       int64             `json:"amount_total"`
			Currency          string            `json:"currency"`
			PaymentStatus     string            `json:"payment_status"`
			Status            string            `json:"status"`
			Metadata          map[string]string `json:"metadata"`
		} `json:"object"`
	} `json:"data"`
}

func parseSignatureHeader(header string) (int64, []string, error) {
	var timestamp int64
	var signatures []string
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		switch key {
		case "t":
			parsed, err := strconv.ParseInt(value, 10, 64)
			if err != nil {
				return 0, nil, ErrBadSignature
			}
			timestamp = parsed
		case "v1":
			if value != "" {
				signatures = append(signatures, value)
			}
		}
	}
	if timestamp == 0 || len(signatures) == 0 {
		return 0, nil, ErrBadSignature
	}
	return timestamp, signatures, nil
}

func stripeError(action string, status int, body []byte) error {
	var envelope struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &envelope)
	message := strings.TrimSpace(envelope.Error.Message)
	if message == "" {
		message = strings.TrimSpace(string(bytes.TrimSpace(body)))
	}
	if len(message) > 300 {
		message = message[:300]
	}
	return fmt.Errorf("stripe %s: HTTP %d: %s", action, status, message)
}
