package semantics

import (
	"errors"
	"testing"

	"eoi/internal/kernel"
	"eoi/internal/model"
	"eoi/internal/runtime"
)

func loadPackage(t *testing.T, name string) *model.Compiled {
	t.Helper()
	c, err := model.Load("../../domainpacks/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestMachineFollowsLifecycleAndRejectsIllegalTransition(t *testing.T) {
	c := loadPackage(t, "sales_order")
	m := New(c.Package)
	if _, err := m.Create("tenant", "SalesOrder", "o1", map[string]any{"customer_id": "c1", "amount": 10.0}); err != nil {
		t.Fatal(err)
	}
	inst, step, err := m.Execute("tenant", "SalesOrder", "o1", "ConfirmOrder", Actor{ID: "human-1", Kind: "human"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if inst.State != "confirmed" || step.From != "draft" || step.To != "confirmed" {
		t.Fatalf("unexpected transition: %+v %+v", inst, step)
	}
	if _, _, err := m.Execute("tenant", "SalesOrder", "o1", "ConfirmOrder", Actor{ID: "human-1", Kind: "human"}, nil); !errors.Is(err, ErrTransition) {
		t.Fatalf("second confirm error = %v, want transition", err)
	}
	if inst, _ := m.Get("tenant", "SalesOrder", "o1"); inst.State != "confirmed" {
		t.Fatalf("state changed after rejected transition: %s", inst.State)
	}
}

func TestMachineRejectsRuleViolation(t *testing.T) {
	c := loadPackage(t, "sales_order")
	m := New(c.Package)
	if _, err := m.Create("tenant", "SalesOrder", "bad", map[string]any{"customer_id": "c1", "amount": -1.0}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.Execute("tenant", "SalesOrder", "bad", "ConfirmOrder", Actor{ID: "human-1", Kind: "human"}, nil); !errors.Is(err, ErrRule) {
		t.Fatalf("rule violation error = %v, want rule", err)
	}
	if inst, _ := m.Get("tenant", "SalesOrder", "bad"); inst.State != "draft" {
		t.Fatalf("state changed after rule violation: %s", inst.State)
	}
}

// TestDifferentialAgainstInMemoryRuntime is the first executable form of the
// semantic-closure invariant: for the same package and script, the reference
// interpreter and the production runtime must agree on success, failure and
// resulting state.
func TestDifferentialAgainstInMemoryRuntime(t *testing.T) {
	c := loadPackage(t, "sales_order")
	ref := New(c.Package)
	live := runtime.NewEngine()
	if err := live.Load("tenant", c); err != nil {
		t.Fatal(err)
	}

	type action struct {
		op      string
		entity  string
		id      string
		command string
		attrs   map[string]any
	}
	script := []action{
		{op: "create", entity: "SalesOrder", id: "o1", attrs: map[string]any{"customer_id": "c1", "amount": 10.0}},
		{op: "execute", entity: "SalesOrder", id: "o1", command: "ConfirmOrder"},
		{op: "execute", entity: "SalesOrder", id: "o1", command: "FulfillOrder"},
		{op: "execute", entity: "SalesOrder", id: "o1", command: "FulfillOrder"},
		{op: "create", entity: "SalesOrder", id: "bad", attrs: map[string]any{"customer_id": "c2", "amount": -1.0}},
		{op: "execute", entity: "SalesOrder", id: "bad", command: "ConfirmOrder"},
		{op: "execute", entity: "SalesOrder", id: "missing", command: "ConfirmOrder"},
	}

	for i, step := range script {
		var refErr, liveErr error
		if step.op == "create" {
			_, refErr = ref.Create("tenant", step.entity, step.id, step.attrs)
			_, liveErr = live.Create("tenant", step.entity, step.id, step.attrs)
		} else {
			_, _, refErr = ref.Execute("tenant", step.entity, step.id, step.command, Actor{ID: "human-1", Kind: "human"}, nil)
			_, _, liveErr = live.Execute("tenant", step.entity, step.id, step.command, runtime.Actor{ID: "human-1", Kind: "human"})
		}
		if (refErr == nil) != (liveErr == nil) {
			t.Fatalf("step %d %s/%s/%s: reference err=%v runtime err=%v", i, step.op, step.entity, step.command, refErr, liveErr)
		}
		if got, want := classify(refErr, ErrNotFound, ErrTransition, ErrValidation, ErrRule), classify(liveErr, runtime.ErrNotFound, runtime.ErrTransition, runtime.ErrValidation, runtime.ErrRule); got != want {
			t.Fatalf("step %d %s/%s/%s: error class reference=%s runtime=%s", i, step.op, step.entity, step.command, got, want)
		}
		if step.op == "create" && refErr == nil {
			refInst, _ := ref.Get("tenant", step.entity, step.id)
			liveInst, _ := live.Get("tenant", step.entity, step.id)
			if refInst.State != liveInst.State {
				t.Fatalf("step %d state reference=%s runtime=%s", i, refInst.State, liveInst.State)
			}
		}
		if step.op == "execute" && refErr == nil {
			refInst, _ := ref.Get("tenant", step.entity, step.id)
			liveInst, _ := live.Get("tenant", step.entity, step.id)
			if refInst.State != liveInst.State {
				t.Fatalf("step %d state reference=%s runtime=%s", i, refInst.State, liveInst.State)
			}
		}
	}

	if got, want := len(live.Events()), 2; got != want {
		t.Fatalf("runtime successful events = %d, want %d", got, want)
	}
	successful := 0
	for _, step := range ref.Steps() {
		if step.Op == "execute" && step.Error == "" {
			successful++
		}
	}
	if successful != len(live.Events()) {
		t.Fatalf("reference successful transitions = %d, runtime = %d", successful, len(live.Events()))
	}
}

func TestReferenceRejectsEventContractViolation(t *testing.T) {
	c, err := model.Compile(kernel.Package{
		ID: "contract", Version: "1.0.0",
		Entities: []kernel.Entity{{
			Name: "Task", Attributes: []kernel.Attribute{{Name: "title", Type: "string", Required: true}},
			States: []string{"open", "submitted"}, Initial: "open",
		}},
		Commands: []kernel.Command{{Name: "Submit", Entity: "Task", From: []string{"open"}, To: "submitted", Permission: "task.submit"}},
		Events: []kernel.EventContract{{
			ID: "task.submitted", Name: "Task Submitted", Entity: "Task", Command: "Submit", Type: "Task.Submitted",
			RequiredFields: []string{"title"}, EvidenceRequired: true,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	m := New(c.Package)
	if _, err := m.Create("tenant", "Task", "t1", map[string]any{"title": "pay"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := m.Execute("tenant", "Task", "t1", "Submit", Actor{ID: "h", Kind: "human"}, nil); !errors.Is(err, ErrContract) {
		t.Fatalf("execute error = %v, want contract", err)
	}
	if inst, _ := m.Get("tenant", "Task", "t1"); inst.State != "open" {
		t.Fatalf("state changed after contract rejection: %s", inst.State)
	}
}

func classify(err, notFound, transition, validation, rule error) string {
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, notFound):
		return "not_found"
	case errors.Is(err, transition):
		return "invalid_transition"
	case errors.Is(err, validation):
		return "validation_failed"
	case errors.Is(err, rule):
		return "rule_rejected"
	default:
		return "other"
	}
}
