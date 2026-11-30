package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"eoi/internal/authn"
	"eoi/internal/model"
	"eoi/internal/pg"
)

func TestAPIEndToEndWithPostgres(t *testing.T) {
	dsn := apiTestDSN(t)
	ctx := context.Background()
	pool, err := pg.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	svc := pg.New(pool)
	tenant := fmt.Sprintf("api_test_%d", time.Now().UnixNano())
	c, err := model.Load("../../domainpacks/sales_order.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Load(ctx, tenant, c); err != nil {
		t.Fatal(err)
	}
	for _, perm := range []string{"sales_order.confirm", "sales_order.fulfill", "entity.read", "entity.write", "grant.issue", "execution.request", "model.read", "audit.read"} {
		if err := svc.SetRolePermission(ctx, tenant, "sales", perm); err != nil {
			t.Fatal(err)
		}
	}
	auth := authn.StaticAuthenticator{Token: "test-token", ActorType: "human", ActorID: "human-1", Roles: []string{"sales"}, Permissions: []string{"*"}}
	srv, err := New(Config{Backend: svc, Authenticator: auth})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	do := func(method, path string, body any) *http.Response {
		t.Helper()
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req, err := http.NewRequest(method, ts.URL+path, &buf)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer test-token")
		req.Header.Set("X-Tenant-ID", tenant)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	// Unauthenticated request must fail closed.
	resp, err := http.Post(ts.URL+"/v1/tenants/"+tenant+"/execute", "application/json", bytes.NewReader([]byte(`{}`)))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = do("GET", "/v1/tenants/"+tenant+"/model", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("model status = %d", resp.StatusCode)
	}
	var modelView struct {
		Workspaces []struct {
			ID   string `json:"id"`
			Kind string `json:"kind"`
		} `json:"workspaces"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&modelView); err != nil {
		t.Fatalf("decode model: %v", err)
	}
	resp.Body.Close()
	foundKind := false
	for _, ws := range modelView.Workspaces {
		if ws.ID == "sales_workspace" && ws.Kind == "employee" {
			foundKind = true
		}
	}
	if !foundKind {
		t.Fatalf("workspace kind not preserved: %+v", modelView.Workspaces)
	}

	resp = do("POST", "/v1/tenants/"+tenant+"/entities", map[string]any{"entity_type": "SalesOrder", "id": "o1", "attributes": map[string]any{"customer_id": "c1", "amount": 10}})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = do("POST", "/v1/tenants/"+tenant+"/grants", map[string]any{
		"grant_id": "g1", "owner_id": "owner-1", "owner_kind": "human", "capability": "sales.confirm",
		"entity_type": "SalesOrder", "entity_id": "o1", "permission": "sales_order.confirm", "max_calls": 1,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("grant status = %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = do("POST", "/v1/tenants/"+tenant+"/execute", map[string]any{
		"request_id": "r1", "grant_id": "g1", "capability": "sales.confirm",
		"entity_type": "SalesOrder", "entity_id": "o1", "command": "ConfirmOrder",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("execute status = %d", resp.StatusCode)
	}
	var result map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&result)
	resp.Body.Close()
	if result["State"] != "confirmed" && result["state"] != "confirmed" {
		t.Fatalf("execute result = %+v", result)
	}

	resp = do("GET", "/v1/tenants/"+tenant+"/entities/SalesOrder/o1", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get status = %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = do("GET", "/v1/tenants/"+tenant+"/workspaces/sales_workspace?entity_id=o1", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("workspace status = %d", resp.StatusCode)
	}
	var view struct {
		Actions []struct {
			Name string `json:"name"`
		} `json:"actions"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&view)
	resp.Body.Close()
	for _, action := range view.Actions {
		if action.Name == "ConfirmOrder" {
			t.Fatalf("confirmed entity must not offer ConfirmOrder: %+v", view.Actions)
		}
	}
	if len(view.Actions) != 1 || view.Actions[0].Name != "FulfillOrder" {
		t.Fatalf("confirmed entity actions = %+v, want FulfillOrder", view.Actions)
	}

	resp = do("GET", "/v1/tenants/"+tenant+"/audit?limit=10", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("audit status = %d", resp.StatusCode)
	}
	resp.Body.Close()
}
