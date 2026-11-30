package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"eoi/internal/authn"
	"eoi/internal/model"
)

func p5TestServer(t *testing.T, tenant string, p5 *P5Runtime) *httptest.Server {
	t.Helper()
	c, err := model.Load("../../domainpacks/sales_order.json")
	if err != nil {
		t.Fatal(err)
	}
	auth := authn.StaticAuthenticator{
		Token: "p5-token-0123456789abcdef", TenantID: tenant, ActorType: "human", ActorID: "human:" + tenant,
		Roles: []string{"admin"}, Permissions: []string{"intelligence.manage", "intelligence.read", "intelligence.analyze", "organization.read", "organization.manage", "device.read", "device.manage", "capability.network.read", "capability.network.manage"},
	}
	srv, err := New(Config{Backend: &fakeBackend{active: c}, Authenticator: auth, P5: p5, RatePerSecond: 100, RateBurst: 200})
	if err != nil {
		t.Fatal(err)
	}
	return httptest.NewServer(srv.Handler())
}

func p5Call(t *testing.T, ts *httptest.Server, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, ts.URL+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer p5-token-0123456789abcdef")
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out := map[string]any{}
	raw, _ := io.ReadAll(resp.Body)
	_ = json.Unmarshal(raw, &out)
	if resp.StatusCode >= 300 {
		t.Logf("%s %s -> %d %s", method, path, resp.StatusCode, string(raw))
	}
	return resp.StatusCode, out
}

func TestP5HTTPIntelligenceDraftAnalysis(t *testing.T) {
	p5 := NewP5Runtime()
	ts := p5TestServer(t, "t1", p5)
	defer ts.Close()

	status, u := p5Call(t, ts, http.MethodPost, "/v1/tenants/t1/intelligence/understand", map[string]any{
		"subject": "Clinic growth",
		"sources": []map[string]any{{"id": "doc-1", "title": "strategy memo"}},
		"facts": []map[string]any{
			{"domain": "strategy_model", "statement": "grow recurring revenue", "source_ids": []string{"doc-1"}, "confidence": 70},
			{"domain": "market_customer_model", "statement": "serve small clinics", "source_ids": []string{"doc-1"}, "confidence": 70},
		},
	})
	if status != http.StatusCreated {
		t.Fatalf("understand status=%d body=%+v", status, u)
	}
	uid, _ := u["id"].(string)
	if uid == "" || len(u["gaps"].([]any)) == 0 {
		t.Fatalf("expected understanding with gaps: %+v", u)
	}
	status, d := p5Call(t, ts, http.MethodPost, "/v1/tenants/t1/intelligence/drafts", map[string]any{
		"understanding_id": uid, "accountable_owner": "human:owner", "id": "draft-http-1",
	})
	if status != http.StatusCreated {
		t.Fatalf("draft status=%d body=%+v", status, d)
	}
	if d["status"] != "proposed" || d["digest"] == "" {
		t.Fatalf("draft must remain proposed: %+v", d)
	}
	status, a := p5Call(t, ts, http.MethodPost, "/v1/tenants/t1/intelligence/analyze", map[string]any{
		"objective": map[string]any{"id": "obj-1", "name": "Grow", "owner": "human:owner", "metric": "revenue", "target": 100, "direction": "increase"},
		"actual":    80,
		"activity":  map[string]any{"id": "act-1", "tasks": []map[string]any{{"id": "task-1", "status": "completed"}}},
	})
	if status != http.StatusCreated || a["goal_met"] != false {
		t.Fatalf("analysis status=%d body=%+v", status, a)
	}
	status, e := p5Call(t, ts, http.MethodGet, "/v1/tenants/t1/intelligence/evaluations", nil)
	if status != http.StatusOK {
		t.Fatalf("evaluation status=%d body=%+v", status, e)
	}
	report := e["report"].(map[string]any)
	if report["failed"].(float64) != 0 {
		t.Fatalf("evaluation failures: %+v", report)
	}
}

func TestP5HTTPOrganizationAndDeviceOffline(t *testing.T) {
	p5 := NewP5Runtime()
	ts := p5TestServer(t, "t1", p5)
	defer ts.Close()

	status, root := p5Call(t, ts, http.MethodPost, "/v1/tenants/t1/organizations", map[string]any{
		"id": "org-root", "name": "Group", "model_package_id": "clinic",
	})
	if status != http.StatusCreated {
		t.Fatalf("root status=%d body=%+v", status, root)
	}
	status, child := p5Call(t, ts, http.MethodPost, "/v1/tenants/t1/organizations", map[string]any{
		"id": "org-child", "name": "Clinic", "parent_id": "org-root", "capabilities": []string{"clinic.visit"},
	})
	if status != http.StatusCreated {
		t.Fatalf("child status=%d body=%+v", status, child)
	}
	status, resolved := p5Call(t, ts, http.MethodGet, "/v1/tenants/t1/organizations/org-child/model", nil)
	if status != http.StatusOK || resolved["inherited_from"] != "org-root" {
		t.Fatalf("model status=%d body=%+v", status, resolved)
	}

	status, dev := p5Call(t, ts, http.MethodPost, "/v1/tenants/t1/devices", map[string]any{
		"id": "edge-1", "name": "Edge dispenser", "public_key": "pk-edge-1",
	})
	if status != http.StatusCreated {
		t.Fatalf("device status=%d body=%+v", status, dev)
	}
	status, trusted := p5Call(t, ts, http.MethodPost, "/v1/tenants/t1/devices/edge-1/trust", map[string]any{"trusted": true})
	if status != http.StatusOK || trusted["trusted"] != true {
		t.Fatalf("trust status=%d body=%+v", status, trusted)
	}
	status, g := p5Call(t, ts, http.MethodPost, "/v1/tenants/t1/devices/edge-1/grants", map[string]any{
		"id": "grant-1", "operator_id": "human:op", "capability": "device.dispense", "command": "Dispense", "entity_id": "job-1", "max_actions": 1, "expires_in_seconds": 600,
	})
	if status != http.StatusCreated {
		t.Fatalf("grant status=%d body=%+v", status, g)
	}
	status, ex := p5Call(t, ts, http.MethodPost, "/v1/tenants/t1/devices/edge-1/offline/execute", map[string]any{
		"action": map[string]any{"id": "action-1", "grant_id": "grant-1", "device_id": "edge-1", "operator_id": "human:op", "capability": "device.dispense", "command": "Dispense", "entity_id": "job-1"},
	})
	if status != http.StatusOK {
		t.Fatalf("execute status=%d body=%+v", status, ex)
	}
	result := ex["result"].(map[string]any)
	if result["status"] != "ack" {
		t.Fatalf("offline result=%+v", result)
	}
	status, sync := p5Call(t, ts, http.MethodPost, "/v1/tenants/t1/devices/edge-1/offline/sync", nil)
	if status != http.StatusOK || len(sync["acks"].([]any)) == 0 {
		t.Fatalf("sync status=%d body=%+v", status, sync)
	}
}

func TestP5HTTPCapabilityNetworkExplicitShare(t *testing.T) {
	p5 := NewP5Runtime()
	t1 := p5TestServer(t, "t1", p5)
	defer t1.Close()
	t2 := p5TestServer(t, "t2", p5)
	defer t2.Close()

	status, offer := p5Call(t, t1, http.MethodPost, "/v1/tenants/t1/capability-network/offers", map[string]any{
		"id": "offer-1", "capability": "clinic.visit", "name": "Visit capacity", "environments": []string{"business"},
	})
	if status != http.StatusCreated {
		t.Fatalf("publish status=%d body=%+v", status, offer)
	}
	status, view := p5Call(t, t2, http.MethodGet, "/v1/tenants/t2/capability-network", nil)
	if status != http.StatusOK || len(view["offers"].([]any)) != 0 {
		t.Fatalf("private offer visible before share: %+v", view)
	}
	status, share := p5Call(t, t1, http.MethodPost, "/v1/tenants/t1/capability-network/offers/offer-1/shares", map[string]any{"to_tenant": "t2"})
	if status != http.StatusCreated {
		t.Fatalf("share status=%d body=%+v", status, share)
	}
	status, view = p5Call(t, t2, http.MethodGet, "/v1/tenants/t2/capability-network", nil)
	if status != http.StatusOK || len(view["offers"].([]any)) != 1 {
		t.Fatalf("shared offer not visible: %+v", view)
	}
	status, _ = p5Call(t, t2, http.MethodGet, "/v1/tenants/t2/capability-network/offers/offer-1", nil)
	if status != http.StatusOK {
		t.Fatalf("shared offer read status=%d", status)
	}
}
