package api

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"eoi/internal/authn"
	"eoi/internal/payment"
	"eoi/internal/pg"
)

func TestCheckoutAndStripeWebhookEndToEnd(t *testing.T) {
	dsn := apiTestDSN(t)
	ctx := context.Background()
	pool, err := pg.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tenant := fmt.Sprintf("checkout_%d", time.Now().UnixNano())
	svc := pg.New(pool)
	if err := svc.ProvisionTenant(ctx, tenant, "Checkout test", "team"); err != nil {
		t.Fatal(err)
	}
	inv, err := svc.CreateInvoice(ctx, tenant, time.Now().UTC(), time.Now().UTC().AddDate(0, 1, 0), 29900, "USD", "Team plan")
	if err != nil {
		t.Fatal(err)
	}
	stripeServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/checkout/sessions" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"cs_test_e2e","url":"https://checkout.stripe.example/c/pay/cs_test_e2e"}`))
	}))
	defer stripeServer.Close()
	gateway, err := payment.NewStripe("sk_test_e2e", "whsec_e2e", stripeServer.URL, "https://eoi.example/ui/?checkout=success", "https://eoi.example/ui/?checkout=cancel")
	if err != nil {
		t.Fatal(err)
	}
	auth := authn.StaticAuthenticator{Token: "checkout-token-0123456789", TenantID: tenant, ActorType: "human", ActorID: "admin", Roles: []string{"admin"}, Permissions: []string{"billing.read", "billing.manage", "platform.admin"}}
	server, err := New(Config{Backend: &fakeBackend{}, Control: svc, Authenticator: auth, Payments: gateway})
	if err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer(server.Handler())
	defer httpServer.Close()

	checkoutBody := bytes.NewBufferString(`{"invoice_id":"` + inv.InvoiceID + `"}`)
	req, _ := http.NewRequest(http.MethodPost, httpServer.URL+"/v1/tenants/"+tenant+"/billing/checkout", checkoutBody)
	req.Header.Set("Authorization", "Bearer checkout-token-0123456789")
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("checkout status=%d body=%s", resp.StatusCode, body)
	}
	var checkout struct {
		URL string `json:"checkout_url"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&checkout)
	if checkout.URL == "" {
		t.Fatal("checkout URL missing")
	}
	got, err := svc.Invoice(ctx, tenant, inv.InvoiceID)
	if err != nil || got.StripeSession != "cs_test_e2e" {
		t.Fatalf("stored session invoice=%+v err=%v", got, err)
	}

	eventPayload := []byte(`{"id":"evt_e2e","type":"checkout.session.completed","data":{"object":{"id":"cs_test_e2e","amount_total":29900,"currency":"usd","payment_status":"paid","metadata":{"tenant_id":"` + tenant + `","invoice_id":"` + inv.InvoiceID + `"}}}}`)
	timestamp := time.Now().Unix()
	header := "t=" + strconv.FormatInt(timestamp, 10) + ",v1=" + webhookSign(timestamp, eventPayload, "whsec_e2e")
	hookReq, _ := http.NewRequest(http.MethodPost, httpServer.URL+"/billing/stripe/webhook", bytes.NewReader(eventPayload))
	hookReq.Header.Set("Stripe-Signature", header)
	hookResp, err := http.DefaultClient.Do(hookReq)
	if err != nil {
		t.Fatal(err)
	}
	defer hookResp.Body.Close()
	if hookResp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(hookResp.Body)
		t.Fatalf("webhook status=%d body=%s", hookResp.StatusCode, body)
	}
	paid, err := svc.Invoice(ctx, tenant, inv.InvoiceID)
	if err != nil || paid.Status != "paid" || paid.PaidAt == nil {
		t.Fatalf("paid invoice=%+v err=%v", paid, err)
	}
}

func webhookSign(timestamp int64, payload []byte, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(strconv.FormatInt(timestamp, 10)))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}
