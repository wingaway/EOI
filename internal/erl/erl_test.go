package erl

import "testing"

func TestEvalComparisonsAndBoolean(t *testing.T) {
	ctx := map[string]any{
		"self":    map[string]any{"amount": 490.0, "status": "draft"},
		"actor":   map[string]any{"roles": []any{"manager", "sales"}},
		"command": map[string]any{"requires_approval": false},
		"tenant":  "clinic",
	}
	cases := []struct {
		expr string
		want bool
	}{
		{"self.amount > 0 and self.status == 'draft'", true},
		{"self.amount >= 500 or self.status == 'draft'", true},
		{"actor.roles in ['manager','admin']", true},
		{"actor.roles in ['finance']", false},
		{"not command.requires_approval", true},
		{"self.missing is null", true},
		{"tenant == 'clinic'", true},
	}
	for _, tc := range cases {
		got, err := Eval(tc.expr, ctx)
		if err != nil {
			t.Fatalf("%s: %v", tc.expr, err)
		}
		if got != tc.want {
			t.Fatalf("%s = %v, want %v", tc.expr, got, tc.want)
		}
	}
}

func TestEvalFailsClosedOnUnknownRoot(t *testing.T) {
	if _, err := Eval("missing.field > 0", map[string]any{}); err == nil {
		t.Fatal("unknown root must error")
	}
}

func TestValidateRejectsBrokenSyntax(t *testing.T) {
	if err := Validate("self.amount >"); err == nil {
		t.Fatal("broken expression accepted")
	}
	if err := Validate("(self.amount > 0"); err == nil {
		t.Fatal("unclosed paren accepted")
	}
	if err := Validate("self.amount > 0 and actor.roles in ['manager']"); err != nil {
		t.Fatal(err)
	}
}

func TestEvalArithmeticFunctionsAndTime(t *testing.T) {
	ctx := map[string]any{
		"self": map[string]any{"amount": 199.5, "tags": []any{"vip", "recall"}, "name": "Clinic"},
		"now":  "2026-11-30T12:00:00Z",
	}
	cases := []struct {
		expr string
		want bool
	}{
		{"self.amount * 2 + 1 >= 400", true},
		{"round(self.amount) == 200", true},
		{"len(self.tags) == 2", true},
		{"contains(self.tags, 'vip')", true},
		{"starts_with(lower(self.name), 'cli')", true},
		{"days_between('2026-11-28', today()) == 2", true},
		{"max(self.amount, 10) == self.amount", true},
		{"coalesce(self.missing, 'fallback') == 'fallback'", true},
	}
	for _, tc := range cases {
		got, err := Eval(tc.expr, ctx)
		if err != nil {
			t.Fatalf("%s: %v", tc.expr, err)
		}
		if got != tc.want {
			t.Fatalf("%s = %v, want %v", tc.expr, got, tc.want)
		}
	}
}

func TestValidateRejectsUnknownFunctionAndArity(t *testing.T) {
	if err := Validate("danger(self.amount)"); err == nil {
		t.Fatal("unknown function accepted")
	}
	if err := Validate("len() > 0"); err == nil {
		t.Fatal("wrong arity accepted")
	}
	if err := Validate("contains('a')"); err == nil {
		t.Fatal("wrong contains arity accepted")
	}
}
