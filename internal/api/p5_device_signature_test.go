package api

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"testing"
	"time"

	"eoi/internal/device"
)

// TestP5OrganizationMembersBindPeople closes the "org tree describes units but
// not people" gap: a member is stored under a node and can be listed back.
func TestP5OrganizationMembersBindPeople(t *testing.T) {
	p5 := NewP5Runtime()
	ts := p5TestServer(t, "t1", p5)
	defer ts.Close()

	status, _ := p5Call(t, ts, http.MethodPost, "/v1/tenants/t1/organizations", map[string]any{
		"id": "org-root", "name": "Group", "model_package_id": "clinic",
	})
	if status != http.StatusCreated {
		t.Fatalf("create node status=%d", status)
	}
	status, member := p5Call(t, ts, http.MethodPost, "/v1/tenants/t1/organizations/org-root/members", map[string]any{
		"member_id": "m-1", "user_id": "oidc:alice", "name": "Alice", "role": "manager",
	})
	if status != http.StatusCreated {
		t.Fatalf("add member status=%d body=%+v", status, member)
	}
	if member["active"] != true || member["node_id"] != "org-root" {
		t.Fatalf("member not bound correctly: %+v", member)
	}
	status, list := p5Call(t, ts, http.MethodGet, "/v1/tenants/t1/organizations/org-root/members", nil)
	if status != http.StatusOK {
		t.Fatalf("list members status=%d", status)
	}
	members := list["members"].([]any)
	if len(members) != 1 {
		t.Fatalf("expected one member, got %+v", members)
	}
	// A member cannot be attached to a node that does not exist.
	status, _ = p5Call(t, ts, http.MethodPost, "/v1/tenants/t1/organizations/missing/members", map[string]any{
		"member_id": "m-2", "user_id": "oidc:bob", "name": "Bob", "role": "member",
	})
	if status != http.StatusBadRequest && status != http.StatusConflict {
		t.Fatalf("missing node should fail, got %d", status)
	}
}

// TestP5DeviceOfflineExecuteVerifiesSignature proves a device action is bound
// to a server nonce, the exact action fields and the device's Ed25519 key, and
// that replaying the same signed request is rejected.
func TestP5DeviceOfflineExecuteVerifiesSignature(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	p5 := NewP5Runtime()
	ts := p5TestServer(t, "t1", p5)
	defer ts.Close()

	status, _ := p5Call(t, ts, http.MethodPost, "/v1/tenants/t1/devices", map[string]any{
		"id": "edge-signed", "name": "Edge", "public_key": base64.StdEncoding.EncodeToString(pub),
	})
	if status != http.StatusCreated {
		t.Fatalf("register device status=%d", status)
	}
	status, _ = p5Call(t, ts, http.MethodPost, "/v1/tenants/t1/devices/edge-signed/trust", map[string]any{"trusted": true})
	if status != http.StatusOK {
		t.Fatalf("trust status=%d", status)
	}
	status, _ = p5Call(t, ts, http.MethodPost, "/v1/tenants/t1/devices/edge-signed/grants", map[string]any{
		"id": "grant-signed", "operator_id": "human:op", "capability": "device.dispense", "command": "Dispense",
		"entity_id": "job-1", "max_actions": 3, "expires_in_seconds": 600,
	})
	if status != http.StatusCreated {
		t.Fatalf("grant status=%d", status)
	}
	status, challenge := p5Call(t, ts, http.MethodPost, "/v1/tenants/t1/devices/edge-signed/challenge", nil)
	if status != http.StatusCreated {
		t.Fatalf("challenge status=%d body=%+v", status, challenge)
	}
	nonce := challenge["challenge"].(string)
	action := device.LocalAction{
		ID: "action-signed", GrantID: "grant-signed", DeviceID: "edge-signed", OperatorID: "human:op",
		Capability: "device.dispense", EntityID: "job-1", Command: "Dispense", At: time.Now().UTC().Truncate(time.Second),
	}
	signature := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, device.ActionMessage("edge-signed", nonce, action)))
	body := map[string]any{"action": action, "challenge": nonce, "signature": signature}
	status, executed := p5Call(t, ts, http.MethodPost, "/v1/tenants/t1/devices/edge-signed/offline/execute", body)
	if status != http.StatusOK {
		t.Fatalf("signed execute status=%d body=%+v", status, executed)
	}
	if executed["mode"] != "verified" {
		t.Fatalf("expected verified mode, got %+v", executed["mode"])
	}
	// The nonce is single-use: the identical signed request must not execute twice.
	status, _ = p5Call(t, ts, http.MethodPost, "/v1/tenants/t1/devices/edge-signed/offline/execute", body)
	if status != http.StatusConflict {
		t.Fatalf("replay should be rejected, got %d", status)
	}
	// A signature over different action fields is rejected before execution.
	status, challenge2 := p5Call(t, ts, http.MethodPost, "/v1/tenants/t1/devices/edge-signed/challenge", nil)
	if status != http.StatusCreated {
		t.Fatalf("second challenge status=%d", status)
	}
	tampered := action
	tampered.EntityID = "job-999"
	status, _ = p5Call(t, ts, http.MethodPost, "/v1/tenants/t1/devices/edge-signed/offline/execute", map[string]any{
		"action": tampered, "challenge": challenge2["challenge"].(string), "signature": signature,
	})
	if status != http.StatusForbidden {
		t.Fatalf("tampered action should be forbidden, got %d", status)
	}
	// A device that has a real key may not fall back to unsigned execution.
	status, _ = p5Call(t, ts, http.MethodPost, "/v1/tenants/t1/devices/edge-signed/offline/execute", map[string]any{
		"action": action,
	})
	if status != http.StatusUnauthorized {
		t.Fatalf("unsigned action from keyed device should be rejected, got %d", status)
	}
}
