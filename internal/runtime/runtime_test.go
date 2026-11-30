package runtime

import (
	"errors"
	"testing"

	"eoi/internal/kernel"
	"eoi/internal/model"
)

func loadPack(t *testing.T, name string) *model.Compiled {
	t.Helper()
	c, err := model.Load("../../domainpacks/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestThreeDomainPacksExecute(t *testing.T) {
	cases := []struct {
		pack, entity, id, command, want string
		attrs                           map[string]any
	}{
		{"sales_order", "SalesOrder", "o1", "ConfirmOrder", "confirmed", map[string]any{"customer_id": "c1", "amount": 10}},
		{"service_ticket", "ServiceTicket", "t1", "AssignTicket", "assigned", map[string]any{"asset_id": "a1", "priority": "high"}},
		{"equipment_maintenance", "MaintenanceOrder", "m1", "ScheduleMaintenance", "scheduled", map[string]any{"equipment_id": "e1", "window": "tomorrow"}},
	}
	for _, tc := range cases {
		e := NewEngine()
		if err := e.Load("tenant", loadPack(t, tc.pack)); err != nil {
			t.Fatalf("%s load: %v", tc.pack, err)
		}
		inst, err := e.Create("tenant", tc.entity, tc.id, tc.attrs)
		if err != nil {
			t.Fatalf("%s create: %v", tc.pack, err)
		}
		inst, ev, err := e.Execute("tenant", tc.entity, tc.id, tc.command, Actor{ID: "human-1", Kind: "human"})
		if err != nil {
			t.Fatalf("%s execute: %v", tc.pack, err)
		}
		if inst.State != tc.want {
			t.Fatalf("%s state = %s, want %s", tc.pack, inst.State, tc.want)
		}
		if ev.Command != tc.command || ev.From == "" || ev.To != tc.want {
			t.Fatalf("%s event = %+v", tc.pack, ev)
		}
	}
}

func TestIllegalTransitionRejected(t *testing.T) {
	e := NewEngine()
	if err := e.Load("tenant", loadPack(t, "sales_order")); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Create("tenant", "SalesOrder", "o1", map[string]any{"customer_id": "c1", "amount": 10}); err != nil {
		t.Fatal(err)
	}
	_, _, err := e.Execute("tenant", "SalesOrder", "o1", "FulfillOrder", Actor{ID: "human-1", Kind: "human"})
	if !errors.Is(err, ErrTransition) {
		t.Fatalf("error = %v, want transition error", err)
	}
	if inst, _ := e.Get("tenant", "SalesOrder", "o1"); inst.State != "draft" {
		t.Fatalf("state changed after rejection: %s", inst.State)
	}
}

func TestUnknownEntityRejected(t *testing.T) {
	e := NewEngine()
	if err := e.Load("tenant", loadPack(t, "sales_order")); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Create("tenant", "Unknown", "x1", nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("create error = %v", err)
	}
	if _, _, err := e.Execute("tenant", "Unknown", "x1", "Noop", Actor{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("execute error = %v", err)
	}
}

func TestInstancePinsItsModelVersion(t *testing.T) {
	v1 := loadPack(t, "sales_order")
	e := NewEngine()
	if err := e.Load("tenant", v1); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Create("tenant", "SalesOrder", "old", map[string]any{"customer_id": "c1", "amount": 1}); err != nil {
		t.Fatal(err)
	}

	v2 := *v1
	v2.Package = v1.Package
	v2.Package.Version = "2.0.0"
	v2.Package.Commands = nil
	v2.Package.Workspaces = nil
	v2.Package.Events = nil
	v2.Package.Activities = nil
	v2.Package.Orchestrations = nil
	v2.Digest = ""
	compiled2, err := model.Compile(v2.Package)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Load("tenant", compiled2); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Create("tenant", "SalesOrder", "new", map[string]any{"customer_id": "c2", "amount": 2}); err != nil {
		t.Fatal(err)
	}

	// Old instance must still execute under v1.
	if _, _, err := e.Execute("tenant", "SalesOrder", "old", "ConfirmOrder", Actor{ID: "h", Kind: "human"}); err != nil {
		t.Fatalf("old instance should pinned to v1: %v", err)
	}
	// New instance belongs to v2 and has no such command.
	if _, _, err := e.Execute("tenant", "SalesOrder", "new", "ConfirmOrder", Actor{ID: "h", Kind: "human"}); !errors.Is(err, ErrTransition) && !errors.Is(err, ErrNotFound) {
		t.Fatalf("new instance should use v2: %v", err)
	}
	if ver, _ := e.Version("tenant", "SalesOrder"); ver != "2.0.0" {
		t.Fatalf("active version = %s", ver)
	}
}

func TestUnknownTenantIsolated(t *testing.T) {
	e := NewEngine()
	if err := e.Load("a", loadPack(t, "sales_order")); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Create("b", "SalesOrder", "x", nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("tenant b should not see pack: %v", err)
	}
}

var _ = kernel.Package{}
