package device

import (
	"errors"
	"testing"
	"time"
)

func TestOfflineAgentEnforcesGrantBudgetAndUnknownResults(t *testing.T) {
	r := NewRegistry()
	d, err := r.Register(Device{ID: "edge-1", TenantID: "t1", Name: "Edge", PublicKey: "pk"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Trust("t1", d.ID, true); err != nil {
		t.Fatal(err)
	}
	issuer := NewIssuer()
	g, err := issuer.Issue(OfflineGrant{ID: "g1", TenantID: "t1", DeviceID: "edge-1", OperatorID: "human:op", Capability: "device.dispense", Command: "Dispense", EntityID: "job-1", MaxActions: 2, ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	agent, err := NewLocalAgent(*d, []OfflineGrant{*g}, "edge-1", "human:op")
	if err != nil {
		t.Fatal(err)
	}
	action := LocalAction{ID: "a1", GrantID: "g1", DeviceID: "edge-1", OperatorID: "human:op", Capability: "device.dispense", Command: "Dispense", EntityID: "job-1"}
	res := agent.Execute(action, func(LocalAction) (map[string]any, error) { return map[string]any{"ok": true}, nil }, time.Now())
	if res.Status != "ack" {
		t.Fatalf("expected ack, got %+v", res)
	}
	action.ID = "a2"
	res = agent.Execute(action, func(LocalAction) (map[string]any, error) { return nil, errors.New("timeout") }, time.Now())
	if res.Status != "unknown" {
		t.Fatalf("expected unknown, got %+v", res)
	}
	action.ID = "a3"
	res = agent.Execute(action, func(LocalAction) (map[string]any, error) { return nil, nil }, time.Now())
	if res.Status != "rejected" {
		t.Fatalf("budget must be exhausted, got %+v", res)
	}
	sync := NewServerSync()
	acks := sync.Apply(agent.Outbox())
	if len(acks) != 3 {
		t.Fatalf("expected three acks, got %+v", acks)
	}
	acks = sync.Apply(agent.Outbox())
	for _, a := range acks {
		if a.Status != "accepted" {
			t.Fatalf("replay must be idempotent: %+v", a)
		}
	}
}

func TestOfflineAgentRejectsWrongOperator(t *testing.T) {
	r := NewRegistry()
	d, _ := r.Register(Device{ID: "edge-2", TenantID: "t1", Name: "Edge", PublicKey: "pk2"})
	_, _ = r.Trust("t1", "edge-2", true)
	g, _ := NewIssuer().Issue(OfflineGrant{ID: "g2", TenantID: "t1", DeviceID: "edge-2", OperatorID: "human:op", Capability: "device.dispense", Command: "Dispense", MaxActions: 1, ExpiresAt: time.Now().Add(time.Hour)})
	agent, _ := NewLocalAgent(*d, []OfflineGrant{*g}, "edge-2", "human:op")
	if _, err := agent.Check(LocalAction{GrantID: "g2", DeviceID: "edge-2", OperatorID: "human:other", Capability: "device.dispense", Command: "Dispense"}, time.Now()); err == nil {
		t.Fatal("wrong operator must be rejected")
	}
}
