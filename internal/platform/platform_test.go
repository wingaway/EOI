package platform

import (
	"errors"
	"testing"
	"time"

	"eoi/internal/eep"
	"eoi/internal/governance"
	"eoi/internal/model"
	"eoi/internal/runtime"
)

func TestTenantIsolation(t *testing.T) {
	p := New()
	a, _ := model.Load("../../domainpacks/sales_order.json")
	b, _ := model.Load("../../domainpacks/service_ticket.json")
	if err := p.Load("a", a); err != nil {
		t.Fatal(err)
	}
	if err := p.Load("b", b); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Create("a", "SalesOrder", "o1", map[string]any{"customer_id": "c1", "amount": 10}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Get("b", "SalesOrder", "o1"); !errors.Is(err, runtime.ErrNotFound) {
		t.Fatalf("cross tenant read error = %v", err)
	}
	if _, err := p.Get("a", "SalesOrder", "o1"); err != nil {
		t.Fatal(err)
	}
}

func TestDifferentModelVersionsPerTenant(t *testing.T) {
	p := New()
	v1, _ := model.Load("../../domainpacks/sales_order.json")
	if err := p.Load("a", v1); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Create("a", "SalesOrder", "o1", map[string]any{"customer_id": "c1", "amount": 10}); err != nil {
		t.Fatal(err)
	}

	pkg := v1.Package
	pkg.Version = "2.0.0"
	pkg.Commands = nil
	pkg.Workspaces = nil
	pkg.Events = nil
	pkg.Activities = nil
	pkg.Orchestrations = nil
	v2, err := model.Compile(pkg)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Load("b", v2); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Create("b", "SalesOrder", "o2", map[string]any{"customer_id": "c2", "amount": 20}); err != nil {
		t.Fatal(err)
	}
	if ver, _ := p.Version("a", "SalesOrder"); ver != "1.0.0" {
		t.Fatalf("tenant a version = %s", ver)
	}
	if ver, _ := p.Version("b", "SalesOrder"); ver != "2.0.0" {
		t.Fatalf("tenant b version = %s", ver)
	}
}

func TestCrossTenantExecutionBlocked(t *testing.T) {
	p := New()
	c, _ := model.Load("../../domainpacks/sales_order.json")
	if err := p.Load("a", c); err != nil {
		t.Fatal(err)
	}
	if err := p.Load("b", c); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Create("a", "SalesOrder", "o1", map[string]any{"customer_id": "c1", "amount": 10}); err != nil {
		t.Fatal(err)
	}
	p.Allow("operator", "sales_order.confirm")
	actorB := governance.Identity{TenantID: "b", ID: "u-b", Kind: "human", Roles: []string{"operator"}}
	g, err := p.IssueGrant(actorB, eep.Grant{
		ID: "g-b", TenantID: "b", OwnerID: "owner-b", OwnerKind: "human", ActorID: "u-b", Capability: "sales.confirm",
		EntityType: "SalesOrder", EntityID: "o1", Permission: "sales_order.confirm", MaxCalls: 1, ExpiresAt: time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = p.Execute(Request{ID: "r-b", TenantID: "b", Actor: actorB, GrantID: g.ID, Capability: "sales.confirm", EntityType: "SalesOrder", EntityID: "o1", Command: "ConfirmOrder"})
	if !errors.Is(err, runtime.ErrNotFound) && !errors.Is(err, eep.ErrGrantScope) {
		t.Fatalf("cross tenant execution error = %v", err)
	}
}
