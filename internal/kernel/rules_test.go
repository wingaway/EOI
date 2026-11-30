package kernel

import "testing"

func TestEvaluateRuntimeRules(t *testing.T) {
	p := Package{
		ID: "p", Version: "1",
		Entities: []Entity{{
			Name: "Order", Attributes: []Attribute{{Name: "amount", Type: "number"}}, States: []string{"draft", "confirmed"}, Initial: "draft",
			Constraints: []string{"self.amount > 0"},
		}},
		Commands: []Command{{
			Name: "ConfirmOrder", Entity: "Order", From: []string{"draft"}, To: "confirmed",
			Permission: "order.confirm", Capability: "sales.confirm",
			Preconditions: []string{"self.state == 'draft'"},
		}},
		Rules: []Rule{{
			ID: "r1", Name: "manager only", Kind: "guard", Entity: "Order", Command: "ConfirmOrder",
			Expression: "actor.roles in ['manager']", Effect: "require", Message: "manager approval role required",
		}},
	}
	ctx := map[string]any{
		"self":    map[string]any{"amount": 100.0, "state": "draft"},
		"command": map[string]any{},
		"actor":   map[string]any{"roles": []any{"manager"}},
	}
	if err := p.EvaluateRuntimeRules("Order", "ConfirmOrder", ctx); err != nil {
		t.Fatal(err)
	}
	ctx["actor"] = map[string]any{"roles": []any{"clerk"}}
	var violation *RuleViolation
	err := p.EvaluateRuntimeRules("Order", "ConfirmOrder", ctx)
	if err == nil {
		t.Fatal("clerk should be denied")
	}
	if !asRuleViolation(err, &violation) || violation.RuleID != "r1" {
		t.Fatalf("unexpected violation: %#v %v", violation, err)
	}
}

func asRuleViolation(err error, target **RuleViolation) bool {
	if v, ok := err.(*RuleViolation); ok {
		*target = v
		return true
	}
	return false
}

func TestEventContractForPrefersCommandScope(t *testing.T) {
	p := Package{Events: []EventContract{
		{ID: "e1", Name: "entity", Entity: "Order", Type: "order.changed"},
		{ID: "e2", Name: "command", Entity: "Order", Command: "ConfirmOrder", Type: "order.confirmed"},
	}}
	ev, ok := p.EventContractFor("Order", "ConfirmOrder")
	if !ok || ev.ID != "e2" {
		t.Fatalf("got %#v %v", ev, ok)
	}
}
