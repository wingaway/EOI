package governance

import (
	"testing"
)

func human(id string, roles ...string) Identity {
	return Identity{TenantID: "t1", ID: id, Kind: "human", Roles: roles}
}

func TestPolicyDeniesUnauthorizedPermission(t *testing.T) {
	e := New()
	e.Allow("sales", "sales_order.confirm")
	d := e.Decide(human("u1", "sales"), "sales_order.confirm")
	if !d.Allowed {
		t.Fatalf("expected allow: %+v", d)
	}
	d = e.Decide(human("u2", "finance"), "sales_order.confirm")
	if d.Allowed {
		t.Fatalf("expected deny: %+v", d)
	}
}

func TestApprovalRequiredForHighRisk(t *testing.T) {
	store := NewApprovalStore()
	a := Approval{ID: "a1", TenantID: "t1", Subject: "entity-1", Permission: "maintenance.complete", ApproverID: "manager-1", Approved: true}
	if err := store.Add(a); err != nil {
		t.Fatal(err)
	}
	if !store.Valid("t1", "entity-1", "maintenance.complete") {
		t.Fatal("approval should be valid")
	}
	if store.Valid("t1", "entity-2", "maintenance.complete") {
		t.Fatal("approval must be scoped to subject")
	}
	if store.Valid("t1", "entity-1", "other.permission") {
		t.Fatal("approval must be scoped to permission")
	}
}

func TestDelegationCannotExceedDelegator(t *testing.T) {
	delegator := human("manager", "manager")
	permitted := map[string]bool{"a": true, "b": true}
	if err := CheckDelegation(delegator, permitted, []string{"a"}); err != nil {
		t.Fatalf("subset should pass: %v", err)
	}
	if err := CheckDelegation(delegator, permitted, []string{"a", "c"}); err == nil {
		t.Fatal("superset must fail")
	}
}

func TestAuditHashChainDetectsTampering(t *testing.T) {
	log := NewAuditLog()
	log.Append(AuditEntry{TenantID: "t1", ActorID: "u1", Action: "grant", Subject: "g1", Result: "allowed"})
	log.Append(AuditEntry{TenantID: "t1", ActorID: "u1", Action: "execute", Subject: "e1", Result: "success"})
	if !log.Verify() {
		t.Fatal("fresh chain should verify")
	}
	log.entries[0].Action = "tampered"
	if log.Verify() {
		t.Fatal("tampered chain should fail")
	}
}

func TestModelChangeRequiresFourEyes(t *testing.T) {
	if err := CheckSeparation("u1", "u1"); err == nil {
		t.Fatal("self approval must fail")
	}
	store := NewChangeStore()
	if _, err := store.Create(ChangeRequest{ID: "c1", TenantID: "t1", ModelVersion: "v2", RequesterID: "u1", ApproverID: "u1"}); err == nil {
		t.Fatal("self-approving change must fail")
	}
	req, err := store.Create(ChangeRequest{ID: "c2", TenantID: "t1", ModelVersion: "v2", RequesterID: "u1", ApproverID: "u2"})
	if err != nil {
		t.Fatal(err)
	}
	if req.Status != "pending" {
		t.Fatalf("status = %s", req.Status)
	}
	decided, err := store.Decide("t1", "c2", "u3", true)
	if err != nil {
		t.Fatal(err)
	}
	if decided.Status != "approved" || decided.ApproverID != "u3" {
		t.Fatalf("decided = %+v", decided)
	}
	if _, err := store.Decide("t1", "c2", "u4", true); err == nil {
		t.Fatal("double decision must fail")
	}
}

func TestPolicyEngineDenyOverridesAllowAndTrust(t *testing.T) {
	p := NewPolicyEngine()
	if err := p.Put(PolicyRule{ID: "allow-sales", Name: "allow sales", Effect: "allow", Roles: []string{"sales"}, Permissions: []string{"sales_order.confirm"}}); err != nil {
		t.Fatal(err)
	}
	if err := p.Put(PolicyRule{ID: "deny-r4", Name: "deny R4", Effect: "deny", Risk: "R4"}); err != nil {
		t.Fatal(err)
	}
	d := p.Decide(human("u1", "sales"), PolicyInput{Permission: "sales_order.confirm", Risk: "R2", Trust: 80})
	if !d.Allowed || d.Policy != "allow-sales" {
		t.Fatalf("expected allow: %+v", d)
	}
	d = p.Decide(human("u1", "sales"), PolicyInput{Permission: "sales_order.confirm", Risk: "R4", Trust: 80})
	if d.Allowed || d.Policy != "deny-r4" {
		t.Fatalf("deny should override: %+v", d)
	}
	d = p.Decide(human("u2", "finance"), PolicyInput{Permission: "sales_order.confirm", Risk: "R2", Trust: 80})
	if d.Allowed {
		t.Fatalf("allow rules should fail closed: %+v", d)
	}
	trust := NewPolicyEngine(PolicyRule{ID: "trust-gate", Name: "trust gate", Effect: "allow", Permissions: []string{"data.export"}, MinTrust: 90})
	d = trust.Decide(human("u3", "finance"), PolicyInput{Permission: "data.export", Trust: 50})
	if d.Allowed {
		t.Fatalf("low trust should deny: %+v", d)
	}
}
