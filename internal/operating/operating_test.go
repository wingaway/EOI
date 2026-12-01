package operating

import (
	"testing"
)

func TestGoalDecomposesIntoTasks(t *testing.T) {
	p := NewPlanner()
	act, err := p.Plan(Goal{ID: "g1", TenantID: "t1", Name: "Grow", Owner: "human:owner", Metric: "revenue", Target: 100},
		[]TaskSpec{
			{ID: "t1", Name: "Find leads", Owner: "human-1", Capability: "sales.confirm"},
			{ID: "t2", Name: "Confirm", Owner: "human-2", Capability: "sales.confirm", DependsOn: []string{"t1"}},
		})
	if err != nil {
		t.Fatal(err)
	}
	if len(act.Tasks) != 2 || act.Tasks[1].Status != "pending" {
		t.Fatalf("activity = %+v", act)
	}
	if act.Tasks[0].Owner == "" || act.Tasks[0].Capability == "" {
		t.Fatalf("task missing owner/capability: %+v", act.Tasks[0])
	}
}

func TestOutcomeAggregates(t *testing.T) {
	p := NewPlanner()
	act, err := p.Plan(Goal{ID: "g1", TenantID: "t1", Name: "Grow", Owner: "human:owner"}, []TaskSpec{
		{ID: "t1", Name: "A", Owner: "h1", Capability: "c1"},
		{ID: "t2", Name: "B", Owner: "h2", Capability: "c2"},
		{ID: "t3", Name: "C", Owner: "h3", Capability: "c3"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.SetStatus(act, "t1", "completed"); err != nil {
		t.Fatal(err)
	}
	if err := p.SetStatus(act, "t2", "failed"); err != nil {
		t.Fatal(err)
	}
	out := Evaluate(act)
	if out.Total != 3 || out.Completed != 1 || out.Failed != 1 || out.Blocked != 0 || out.GoalMet {
		t.Fatalf("outcome = %+v", out)
	}
	if err := p.SetStatus(act, "t2", "completed"); err != nil {
		t.Fatal(err)
	}
	if err := p.SetStatus(act, "t3", "completed"); err != nil {
		t.Fatal(err)
	}
	if out := Evaluate(act); !out.GoalMet {
		t.Fatalf("goal should be met: %+v", out)
	}
}

func TestInvalidTaskStatusRejected(t *testing.T) {
	p := NewPlanner()
	act, _ := p.Plan(Goal{ID: "g1", TenantID: "t1", Name: "Grow", Owner: "human:owner"}, []TaskSpec{{ID: "t1", Name: "A", Owner: "h1", Capability: "c1"}})
	if err := p.SetStatus(act, "t1", "unknown"); err == nil {
		t.Fatal("expected invalid status error")
	}
	if err := p.SetStatus(act, "missing", "completed"); err == nil {
		t.Fatal("expected missing task error")
	}
}

func TestReadyTasksRespectDependencies(t *testing.T) {
	p := NewPlanner()
	act, err := p.Plan(Goal{ID: "g1", TenantID: "t1", Name: "Grow", Owner: "human:owner"}, []TaskSpec{
		{ID: "a", Name: "A", Owner: "h1", Capability: "c1", Priority: 1},
		{ID: "b", Name: "B", Owner: "h1", Capability: "c1", DependsOn: []string{"a"}, Priority: 3},
		{ID: "c", Name: "C", Owner: "h1", Capability: "c1", Priority: 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	ready := p.Ready(act)
	if len(ready) != 2 || ready[0].ID != "a" || ready[1].ID != "c" {
		t.Fatalf("ready = %+v", ready)
	}
	if next := p.Next(act); next == nil || next.ID != "c" {
		t.Fatalf("next = %+v", next)
	}
	if err := p.SetStatus(act, "a", "completed"); err != nil {
		t.Fatal(err)
	}
	ready = p.Ready(act)
	if len(ready) != 2 {
		t.Fatalf("ready after a = %+v", ready)
	}
	if next := p.Next(act); next == nil || next.ID != "b" {
		t.Fatalf("next after a = %+v", next)
	}
}

func TestPlanFromObjectiveSelectsProvidersAndBuildsGraph(t *testing.T) {
	obj := Objective{
		ID: "obj-growth", TenantID: "t1", Name: "Grow revenue", Owner: "human:owner",
		Metric: "revenue", Target: 1000, Direction: "increase",
		Needs: []CapabilityNeed{
			{Capability: "sales.confirm", Priority: 2},
			{Capability: "sales.fulfill", DependsOn: []string{"sales.confirm"}, Priority: 1},
		},
	}
	offers := []CapabilityOffer{
		{Capability: "sales.confirm", ProviderID: "weak", ProviderKind: "human", Quality: 60, Enabled: true},
		{Capability: "sales.confirm", ProviderID: "strong", ProviderKind: "software", Quality: 90, CostPerCall: 10, Enabled: true},
		{Capability: "sales.fulfill", ProviderID: "fulfill", ProviderKind: "software", Quality: 80, Enabled: true},
	}
	plan, err := NewPlanner().PlanFromObjective(obj, offers)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Objective == nil || plan.Activity.ID != "activity:obj-growth" {
		t.Fatalf("plan = %+v", plan)
	}
	if len(plan.Activity.Tasks) != 2 {
		t.Fatalf("tasks = %+v", plan.Activity.Tasks)
	}
	var first, second Task
	for _, task := range plan.Activity.Tasks {
		if task.Capability == "sales.confirm" {
			first = task
		}
		if task.Capability == "sales.fulfill" {
			second = task
		}
	}
	if first.Capability != "sales.confirm" || first.Status != "ready" {
		t.Fatalf("confirm task must be plan-only: %+v", first)
	}
	if len(second.DependsOn) != 1 || second.DependsOn[0] != "task:obj-growth:sales.confirm" {
		t.Fatalf("fulfill deps = %+v", second)
	}
	if second.Status != "pending" {
		t.Fatalf("dependent task should be pending: %+v", second)
	}
}

func TestPlanFromObjectiveRejectsMissingProvider(t *testing.T) {
	obj := Objective{ID: "obj", Name: "Grow", Owner: "human:owner", Metric: "revenue", Target: 10,
		Needs: []CapabilityNeed{{Capability: "missing"}}}
	if _, err := NewPlanner().PlanFromObjective(obj, nil); err == nil {
		t.Fatal("expected missing provider error")
	}
}

func TestEvaluateObjectiveUsesActualAndGuardrails(t *testing.T) {
	obj := &Objective{ID: "obj", Metric: "revenue", Target: 100, Direction: "increase",
		Guardrails: []Guardrail{{Name: "cost", Metric: "cost", Max: 50}}}
	act := &Activity{Tasks: []Task{{ID: "t1", Status: "completed", Capability: "sales"}}}
	out := EvaluateObjective(obj, 120, act)
	if out.Actual != 120 || out.Variance != 20 || out.GoalMet {
		t.Fatalf("outcome = %+v", out)
	}
	if len(out.Guardrails) != 1 || out.Guardrails[0].Passed != false {
		t.Fatalf("guardrails = %+v", out.Guardrails)
	}
	if len(out.Attribution) != 1 || out.Attribution[0].Capability != "sales" {
		t.Fatalf("attribution = %+v", out.Attribution)
	}
}
