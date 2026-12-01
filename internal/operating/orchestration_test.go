package operating

import "testing"

func TestRuntimeSchedulerPreemptsAndReplans(t *testing.T) {
	plan := &Plan{OrchestrationMode: "parallel", Activities: []Activity{{
		ID: "a1",
		Tasks: []Task{
			{ID: "low", ActivityID: "a1", Capability: "c1", Priority: 1, Status: "ready", MaxAttempts: 2},
			{ID: "high", ActivityID: "a1", Capability: "c2", Priority: 9, Status: "ready", MaxAttempts: 2},
			{ID: "dependent", ActivityID: "a1", Capability: "c3", Priority: 5, DependsOn: []string{"low"}, Status: "pending"},
		},
	}}}
	state := BuildRuntimeState(plan, &Objective{ID: "o1", MaxParallel: 1})
	first := state.Step(nil)
	if len(first.Start) != 1 || first.Start[0] != "high" {
		t.Fatalf("expected high priority first, got %+v", first)
	}
	state.Complete("high", "completed", "")
	next := state.Step(nil)
	if len(next.Start) != 1 || next.Start[0] != "low" {
		t.Fatalf("expected low priority next, got %+v", next)
	}
	state.Complete("low", "failed", "boom")
	state.Complete("low", "failed", "boom")
	blocked := state.Step(nil)
	if !blocked.Replan {
		t.Fatalf("expected replan after permanent failure, got %+v", blocked)
	}
	if state.Tasks["dependent"].Status != "blocked" {
		t.Fatalf("dependent should be blocked, got %s", state.Tasks["dependent"].Status)
	}
}

func TestConditionalActivitySkipsWhenFalse(t *testing.T) {
	ok, err := EvalCondition("inventory >= 10 && true", ConditionContext{"inventory": 12})
	if err != nil || !ok {
		t.Fatalf("condition should pass: %v %v", ok, err)
	}
	plan := &Plan{Activities: []Activity{{ID: "a", Tasks: []Task{{ID: "t", Capability: "c", Condition: "inventory > 100", Status: "ready"}}}}}
	state := BuildRuntimeState(plan, &Objective{ID: "o"})
	decision := state.Step(ConditionContext{"inventory": 1})
	if state.Tasks["t"].Status != "skipped" {
		t.Fatalf("expected skipped, got %s (%+v)", state.Tasks["t"].Status, decision)
	}
}
