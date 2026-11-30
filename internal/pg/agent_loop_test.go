package pg

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"eoi/internal/intelligence"
)

type scriptedPlanner struct {
	plans []AgentPlan
	index int
}

func (p *scriptedPlanner) NextStep(context.Context, AgentRun, AgentProfile) (AgentPlan, error) {
	if p.index >= len(p.plans) {
		return AgentPlan{Done: true, Reason: "nothing left"}, nil
	}
	plan := p.plans[p.index]
	p.index++
	return plan, nil
}

type fakeExecutor struct {
	cost int64
	err  error
}

func (e fakeExecutor) ExecuteTool(context.Context, string, string, string, map[string]any) (any, int64, error) {
	return map[string]any{"ok": true}, e.cost, e.err
}

// TestAgentLoopEnforcesGatesBeforeExecution proves the loop stops on its step
// and budget limits, and that a completion is a recorded decision.
func TestAgentLoopEnforcesGatesBeforeExecution(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()
	pool, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	svc := New(pool)
	tenant := fmt.Sprintf("p10agent_%d", time.Now().UnixNano())
	if err := svc.EnsureTenant(ctx, tenant, "P10 agent loop"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PutAgentProfile(ctx, tenant, AgentProfile{
		AgentID: "agent.p10", Name: "P10 agent", Tools: []string{"data.read"}, MaxSteps: 2, BudgetCents: 100,
	}); err != nil {
		t.Fatal(err)
	}
	run, err := svc.StartAgentRun(ctx, tenant, "agent.p10", "read something")
	if err != nil {
		t.Fatal(err)
	}
	planner := &scriptedPlanner{plans: []AgentPlan{{Tool: "data.read"}, {Tool: "data.read"}, {Tool: "data.read"}}}
	finished, err := svc.RunAgentLoop(ctx, tenant, run.RunID, planner, fakeExecutor{cost: 3}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if finished.Status != "failed" || !strings.Contains(finished.Error, "max steps") {
		t.Fatalf("run = %+v, want failed with max steps", finished)
	}
	stored, err := svc.GetAgentRun(ctx, tenant, run.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Steps) != 2 {
		t.Fatalf("steps = %d, want the 2 permitted steps", len(stored.Steps))
	}

	budgetRun, err := svc.StartAgentRun(ctx, tenant, "agent.p10", "read more")
	if err != nil {
		t.Fatal(err)
	}
	budgetPlanner := &scriptedPlanner{plans: []AgentPlan{{Tool: "data.read"}, {Tool: "data.read"}}}
	finished, err = svc.RunAgentLoop(ctx, tenant, budgetRun.RunID, budgetPlanner, fakeExecutor{cost: 60}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if finished.Status != "failed" || !strings.Contains(finished.Error, "budget") {
		t.Fatalf("budget run = %+v", finished)
	}
	stored, err = svc.GetAgentRun(ctx, tenant, budgetRun.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Steps) != 1 {
		t.Fatalf("steps after budget stop = %d, want 1", len(stored.Steps))
	}

	doneRun, err := svc.StartAgentRun(ctx, tenant, "agent.p10", "finish cleanly")
	if err != nil {
		t.Fatal(err)
	}
	finished, err = svc.RunAgentLoop(ctx, tenant, doneRun.RunID, &scriptedPlanner{plans: []AgentPlan{{Done: true, Reason: "goal satisfied"}}}, fakeExecutor{}, 5)
	if err != nil {
		t.Fatal(err)
	}
	if finished.Status != "completed" {
		t.Fatalf("done run = %+v", finished)
	}
	if finished.Outcome != "goal satisfied" {
		t.Fatalf("completion reason not recorded: %+v", finished)
	}
	stored, err = svc.GetAgentRun(ctx, tenant, doneRun.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Outcome != "goal satisfied" || len(stored.Steps) != 0 {
		t.Fatalf("stored done run = %+v", stored)
	}
	_ = intelligence.ToolCall{}
}
