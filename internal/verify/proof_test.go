package verify

import (
	"testing"

	"eoi/internal/model"
)

func loadSalesOrder(t *testing.T) *model.Compiled {
	t.Helper()
	c, err := model.Load("../../domainpacks/sales_order.json")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestProveRunsScriptAgainstBothInterpreters(t *testing.T) {
	c := loadSalesOrder(t)
	script := &Script{Steps: []Step{
		{Op: "create", Entity: "SalesOrder", ID: "o1", Attributes: map[string]any{"customer_id": "c1", "amount": 10.0}},
		{Op: "execute", Entity: "SalesOrder", ID: "o1", Command: "ConfirmOrder", Expect: &Expectation{State: "confirmed"}},
	}}
	report := Prove(c.Package, script, false, nil)
	if !report.OK {
		t.Fatalf("proof failed: %+v", report)
	}
	if len(report.Witnesses) != 2 {
		t.Fatalf("witnesses = %d", len(report.Witnesses))
	}
	for _, witness := range report.Witnesses {
		if !witness.Match || witness.Reference != "ok" || witness.Runtime != "ok" {
			t.Fatalf("witness = %+v", witness)
		}
	}
	statuses := map[string]InvariantStatus{}
	for _, invariant := range report.Invariants {
		statuses[invariant.ID] = invariant.Status
	}
	if statuses["I7.script-determinism"] != Passed || statuses["I8.trace-equivalence"] != Passed {
		t.Fatalf("script invariants = %+v", statuses)
	}
	if statuses["I3.event-contract"] != Passed {
		t.Fatalf("event-contract invariant = %s, want pass (sales_order is strictly closed)", statuses["I3.event-contract"])
	}
}

func TestProveMarksMissingScriptUncheckedAndStrictFails(t *testing.T) {
	c := loadSalesOrder(t)
	report := Prove(c.Package, nil, true, nil)
	if report.OK {
		t.Fatal("strict proof without a script must fail")
	}
	unchecked := 0
	for _, invariant := range report.Invariants {
		if invariant.Status == Unchecked {
			unchecked++
		}
	}
	if unchecked < 2 {
		t.Fatalf("unchecked invariants = %d", unchecked)
	}
}

func TestProveWaivesUncheckedInvariant(t *testing.T) {
	c := loadSalesOrder(t)
	report := Prove(c.Package, nil, true, []string{"I7.script-determinism", "I8.trace-equivalence"})
	for _, invariant := range report.Invariants {
		if invariant.ID == "I7.script-determinism" || invariant.ID == "I8.trace-equivalence" {
			if invariant.Status != Waived {
				t.Fatalf("%s status = %s", invariant.ID, invariant.Status)
			}
		}
	}
}

func TestProveReportsExpectationMismatch(t *testing.T) {
	c := loadSalesOrder(t)
	script := &Script{Steps: []Step{{
		Op: "create", Entity: "SalesOrder", ID: "o1",
		Attributes: map[string]any{"customer_id": "c1", "amount": 10.0},
		Expect:     &Expectation{State: "confirmed"},
	}}}
	report := Prove(c.Package, script, false, nil)
	if report.OK {
		t.Fatal("a mismatched expectation must fail the proof")
	}
	if report.Witnesses[0].Match {
		t.Fatal("witness must record the mismatch")
	}
}
