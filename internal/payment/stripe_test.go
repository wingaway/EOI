package payment

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestStripeCreateCheckout(t *testing.T) {
	var gotForm map[string][]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/checkout/sessions" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer sk_test_123" {
			t.Fatalf("authorization = %q", got)
		}
		if got := r.Header.Get("Idempotency-Key"); got != "eoi-invoice-inv-1" {
			t.Fatalf("idempotency key = %q", got)
		}
		if err := r.ParseForm(); err != nil {
			t.Fatalf("parse form: %v", err)
		}
		gotForm = r.PostForm
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"cs_test_1","url":"https://checkout.stripe.com/c/pay/cs_test_1"}`))
	}))
	defer server.Close()

	stripe, err := NewStripe("sk_test_123", "whsec_test", server.URL, "https://eoi.example.com/ui/?checkout=success", "https://eoi.example.com/ui/?checkout=cancel")
	if err != nil {
		t.Fatalf("new stripe: %v", err)
	}
	session, err := stripe.CreateCheckout(context.Background(), CheckoutRequest{
		TenantID: "demo", InvoiceID: "inv-1", AmountCents: 29900, Currency: "USD", Description: "Team plan",
	})
	if err != nil {
		t.Fatalf("create checkout: %v", err)
	}
	if session.ID != "cs_test_1" || session.URL == "" {
		t.Fatalf("session = %+v", session)
	}
	if got := formValue(gotForm, "line_items[0][price_data][unit_amount]"); got != "29900" {
		t.Fatalf("unit_amount = %q", got)
	}
	if got := formValue(gotForm, "line_items[0][price_data][currency]"); got != "usd" {
		t.Fatalf("currency = %q", got)
	}
	if got := formValue(gotForm, "metadata[tenant_id]"); got != "demo" {
		t.Fatalf("tenant metadata = %q", got)
	}
	if got := formValue(gotForm, "metadata[invoice_id]"); got != "inv-1" {
		t.Fatalf("invoice metadata = %q", got)
	}
}

func formValue(form map[string][]string, key string) string {
	values := form[key]
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func TestStripeCreateCheckoutRejectsZeroAmount(t *testing.T) {
	stripe, err := NewStripe("sk_test_123", "whsec_test", "http://127.0.0.1:1", "https://example.com/s", "https://example.com/c")
	if err != nil {
		t.Fatalf("new stripe: %v", err)
	}
	if _, err := stripe.CreateCheckout(context.Background(), CheckoutRequest{TenantID: "demo", InvoiceID: "inv-1"}); err != ErrInvalidAmount {
		t.Fatalf("err = %v, want ErrInvalidAmount", err)
	}
}

func TestStripeWebhookSignatureAndPaidEvent(t *testing.T) {
	stripe, err := NewStripe("sk_test_123", "whsec_test", "http://127.0.0.1:1", "https://example.com/s", "https://example.com/c")
	if err != nil {
		t.Fatalf("new stripe: %v", err)
	}
	now := time.Unix(1700000000, 0).UTC()
	payload := []byte(`{"id":"evt_1","type":"checkout.session.completed","data":{"object":{"id":"cs_1","amount_total":29900,"currency":"usd","payment_status":"paid","metadata":{"tenant_id":"demo","invoice_id":"inv-1"}}}}`)
	header := "t=" + strconv.FormatInt(now.Unix(), 10) + ",v1=" + sign(now.Unix(), payload, "whsec_test")
	event, err := stripe.ParseWebhook(payload, header, now)
	if err != nil {
		t.Fatalf("parse webhook: %v", err)
	}
	if !event.Paid || event.TenantID != "demo" || event.InvoiceID != "inv-1" || event.SessionID != "cs_1" {
		t.Fatalf("event = %+v", event)
	}
}

func TestStripeWebhookRejectsBadSignatureAndOldEvent(t *testing.T) {
	stripe, err := NewStripe("sk_test_123", "whsec_test", "http://127.0.0.1:1", "https://example.com/s", "https://example.com/c")
	if err != nil {
		t.Fatalf("new stripe: %v", err)
	}
	now := time.Unix(1700000000, 0).UTC()
	payload := []byte(`{"id":"evt_1","type":"checkout.session.completed","data":{"object":{"payment_status":"paid","metadata":{"tenant_id":"demo","invoice_id":"inv-1"}}}}`)
	if _, err := stripe.ParseWebhook(payload, "t="+strconv.FormatInt(now.Unix(), 10)+",v1=deadbeef", now); err != ErrBadSignature {
		t.Fatalf("bad signature err = %v", err)
	}
	header := "t=" + strconv.FormatInt(now.Add(-10*time.Minute).Unix(), 10) + ",v1=" + sign(now.Add(-10*time.Minute).Unix(), payload, "whsec_test")
	if _, err := stripe.ParseWebhook(payload, header, now); err != ErrExpiredEvent {
		t.Fatalf("old event err = %v", err)
	}
}

func TestStripeWebhookUsesClientReferenceFallback(t *testing.T) {
	stripe, err := NewStripe("sk_test_123", "whsec_test", "http://127.0.0.1:1", "https://example.com/s", "https://example.com/c")
	if err != nil {
		t.Fatalf("new stripe: %v", err)
	}
	now := time.Unix(1700000000, 0).UTC()
	payload := []byte(`{"id":"evt_1","type":"checkout.session.async_payment_succeeded","data":{"object":{"id":"cs_1","client_reference_id":"demo:inv-1","amount_total":1000,"currency":"usd","metadata":{}}}}`)
	header := "t=" + strconv.FormatInt(now.Unix(), 10) + ",v1=" + sign(now.Unix(), payload, "whsec_test")
	event, err := stripe.ParseWebhook(payload, header, now)
	if err != nil {
		t.Fatalf("parse webhook: %v", err)
	}
	if !event.Paid || event.TenantID != "demo" || event.InvoiceID != "inv-1" {
		t.Fatalf("event = %+v", event)
	}
}

func sign(timestamp int64, payload []byte, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(strconv.FormatInt(timestamp, 10)))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}

func TestNewStripeRequiresConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  string
		wh   string
		s    string
		c    string
	}{
		{"missing key", "", "whsec", "https://example.com/s", "https://example.com/c"},
		{"missing webhook", "sk", "", "https://example.com/s", "https://example.com/c"},
		{"missing urls", "sk", "whsec", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewStripe(tc.key, tc.wh, "http://127.0.0.1:1", tc.s, tc.c); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestStripeErrorIncludesUpstreamMessage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"No such price"}}`))
	}))
	defer server.Close()
	stripe, err := NewStripe("sk_test_123", "whsec_test", server.URL, "https://example.com/s", "https://example.com/c")
	if err != nil {
		t.Fatalf("new stripe: %v", err)
	}
	_, err = stripe.CreateCheckout(context.Background(), CheckoutRequest{TenantID: "demo", InvoiceID: "inv-1", AmountCents: 100})
	if err == nil || !strings.Contains(err.Error(), "No such price") {
		t.Fatalf("err = %v", err)
	}
}
