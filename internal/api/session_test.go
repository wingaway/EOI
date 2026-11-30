package api

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"eoi/internal/authn"
	"eoi/internal/model"
)

type fakeOpaqueStore struct {
	session *authn.Principal
	key     *authn.Principal
}

func (f *fakeOpaqueStore) LookupSession(context.Context, string) (*authn.Principal, error) {
	if f.session == nil {
		return nil, authn.ErrUnauthenticated
	}
	return f.session, nil
}
func (f *fakeOpaqueStore) LookupAPIKey(context.Context, string) (*authn.Principal, error) {
	if f.key == nil {
		return nil, authn.ErrUnauthenticated
	}
	return f.key, nil
}

func TestSessionCSRFAndAPIKey(t *testing.T) {
	c, err := model.Load("../../domainpacks/sales_order.json")
	if err != nil {
		t.Fatal(err)
	}
	fb := &fakeBackend{active: c}
	store := &fakeOpaqueStore{
		session: &authn.Principal{TenantID: "t1", ActorID: "alice", ActorType: "human", Method: authn.SessionMethod,
			Roles: []string{"admin"}, Permissions: []string{"model.read", "entity.write"}, CSRF: "csrf-1"},
		key: &authn.Principal{TenantID: "t1", ActorID: "bot", ActorType: "software", Method: authn.APIKeyMethod,
			Roles: []string{"viewer"}, Permissions: []string{"model.read", "entity.write"}},
	}
	auth := &authn.CompositeAuthenticator{Primary: authn.StaticAuthenticator{Token: "token-123456789012345678901", TenantID: "t1", Permissions: []string{"model.read"}}, Store: store}
	srv, err := New(Config{Backend: fb, Authenticator: auth, RatePerSecond: 100, RateBurst: 200})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// A session may read without CSRF.
	req, _ := http.NewRequest("GET", ts.URL+"/v1/tenants/t1/model", nil)
	req.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "raw-session"})
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("session GET = %d", resp.StatusCode)
	}
	resp.Body.Close()

	// A session write without CSRF fails.
	body := []byte(`{"entity_type":"SalesOrder","id":"o1","attributes":{}}`)
	req, _ = http.NewRequest("POST", ts.URL+"/v1/tenants/t1/entities", bytes.NewReader(body))
	req.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "raw-session"})
	req.Header.Set("Content-Type", "application/json")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("missing CSRF = %d", resp.StatusCode)
	}
	resp.Body.Close()

	// With the CSRF token the same write succeeds.
	req, _ = http.NewRequest("POST", ts.URL+"/v1/tenants/t1/entities", bytes.NewReader(body))
	req.AddCookie(&http.Cookie{Name: authn.SessionCookieName, Value: "raw-session"})
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", "csrf-1")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("with CSRF = %d", resp.StatusCode)
	}
	resp.Body.Close()

	// API keys are bearer credentials and do not need CSRF.
	req, _ = http.NewRequest("POST", ts.URL+"/v1/tenants/t1/entities", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer eoi_sk_test")
	req.Header.Set("Content-Type", "application/json")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("api key = %d", resp.StatusCode)
	}
	resp.Body.Close()
}
