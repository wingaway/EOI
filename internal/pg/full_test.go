package pg

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"eoi/internal/capability"
	"eoi/internal/data"
	"eoi/internal/eep"
	"eoi/internal/governance"
	"eoi/internal/intelligence"
	"eoi/internal/kernel"
	"eoi/internal/model"
	"eoi/internal/operating"
)

func TestFullPlatformEndToEnd(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()
	pool, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	svc := New(pool)
	tenant := fmt.Sprintf("fulltest_%d", time.Now().UnixNano())
	if err := svc.EnsureTenant(ctx, tenant, "Full EOI test"); err != nil {
		t.Fatal(err)
	}
	base, err := model.Load("../../domainpacks/sales_order.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Load(ctx, tenant, base); err != nil {
		t.Fatal(err)
	}

	nextPkg := kernel.Package{}
	raw, err := json.Marshal(base.Package)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &nextPkg); err != nil {
		t.Fatal(err)
	}
	nextPkg.Version = "1.1.0"
	nextPkg.Goals[0].Target = 120000
	nextPkg.Workspaces[0].Kind = "executive"
	rel, err := svc.CreateModelRelease(ctx, tenant, nextPkg, "test release", "tester")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PublishModelRelease(ctx, tenant, rel.Version, "tester"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GrayModelRelease(ctx, tenant, rel.Version, 20, "tester"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ActivateModelRelease(ctx, tenant, rel.Version, "tester"); err != nil {
		t.Fatal(err)
	}
	diff, impact, err := svc.ModelDiff(ctx, tenant, "1.0.0", "1.1.0")
	if err != nil {
		t.Fatal(err)
	}
	if len(diff.Changes) == 0 || len(impact.Workspaces) == 0 {
		t.Fatalf("diff/impact empty: %+v %+v", diff, impact)
	}
	if _, err := svc.RollbackModelRelease(ctx, tenant, rel.Version, "tester"); err != nil {
		t.Fatal(err)
	}

	goal := operating.Goal{ID: "g1", Name: "Grow", Owner: "human:ops", Capability: "sales.confirm", Metric: "orders", Target: 2}
	plan, err := svc.CreateOperatingPlan(ctx, tenant, goal, []operating.TaskSpec{
		{ID: "t1", Name: "prepare", Owner: "ops", Capability: "sales.confirm"},
		{ID: "t2", Name: "confirm", Owner: "ops", Capability: "sales.confirm", DependsOn: []string{"t1"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Outcome.Total != 2 {
		t.Fatalf("plan outcome = %+v", plan.Outcome)
	}
	if _, err := svc.UpdateOperatingTask(ctx, tenant, "t1", "completed"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateOperatingTask(ctx, tenant, "t2", "ready"); err != nil {
		t.Fatal(err)
	}
	snap, err := svc.OperatingSnapshot(ctx, tenant)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Tasks) != 2 || len(snap.Outcomes) != 1 {
		t.Fatalf("snapshot = %+v", snap)
	}

	if _, err := svc.PutCapabilityDefinition(ctx, tenant, capability.Definition{ID: "sales.confirm", Name: "Sales Confirm", Risk: "R2", TargetLevel: 2}); err != nil {
		t.Fatal(err)
	}
	contract := &capability.Contract{
		ID: "sales.confirm.contract", Capability: "sales.confirm", Version: "1.0.0",
		InputSchema:  map[string]any{"order_id": map[string]any{"required": true}},
		OutputSchema: map[string]any{"state": map[string]any{"type": "string"}},
		LatencyMS:    200, Availability: 0.99, MaxRetries: 2, BackwardCompatible: true,
	}
	if _, err := svc.PutCapabilityDefinition(ctx, tenant, capability.Definition{ID: "sales.confirm", Name: "Sales Confirm", Risk: "R2", TargetLevel: 2, Contract: contract}); err != nil {
		t.Fatal(err)
	}
	defs, err := svc.ListCapabilityDefinitions(ctx, tenant)
	if err != nil {
		t.Fatal(err)
	}
	foundContract := false
	for _, d := range defs {
		if d.ID == "sales.confirm" && d.Contract != nil && d.Contract.Version == "1.0.0" {
			foundContract = true
		}
	}
	if !foundContract {
		t.Fatalf("contract not persisted: %+v", defs)
	}
	breaking := *contract
	breaking.InputSchema = map[string]any{}
	if _, err := svc.PutCapabilityDefinition(ctx, tenant, capability.Definition{ID: "sales.confirm", Name: "Sales Confirm", Risk: "R2", TargetLevel: 2, Contract: &breaking}); err == nil {
		t.Fatal("breaking same-major contract must be rejected")
	}
	if _, err := svc.PutCapabilityProvider(ctx, tenant, capability.Manifest{ID: "human:ops", Kind: capability.KindHuman, Capabilities: []string{"sales.confirm"}, Enabled: true, Quality: 90}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PutCapabilityProvider(ctx, tenant, capability.Manifest{ID: "software:fulfill", Kind: capability.KindSoftware, Capabilities: []string{"sales.fulfill"}, Enabled: true, Quality: 80}); err != nil {
		t.Fatal(err)
	}
	objective := operating.Objective{
		ID: "obj-grow", Name: "Grow revenue", Owner: "human:ops", Metric: "revenue", Target: 1000,
		Direction: "increase",
		Needs: []operating.CapabilityNeed{
			{Capability: "sales.confirm", Priority: 2},
			{Capability: "sales.fulfill", DependsOn: []string{"sales.confirm"}, Priority: 1},
		},
	}
	objPlan, err := svc.CreateOperatingPlanFromObjective(ctx, tenant, objective)
	if err != nil {
		t.Fatal(err)
	}
	if objPlan.Objective == nil || len(objPlan.Activity.Tasks) != 2 {
		t.Fatalf("objective plan = %+v", objPlan)
	}
	out, err := svc.SetOperatingActual(ctx, tenant, objPlan.Activity.ID, 1200)
	if err != nil {
		t.Fatal(err)
	}
	if !out.GoalMet || out.Actual != 1200 || out.Variance != 200 {
		t.Fatalf("objective outcome = %+v", out)
	}
	snap, err = svc.OperatingSnapshot(ctx, tenant)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Objectives) != 1 || len(snap.Executions) != 0 {
		t.Fatalf("objective snapshot = %+v", snap)
	}
	cmap, err := svc.CapabilityMap(ctx, tenant)
	if err != nil {
		t.Fatal(err)
	}
	if len(cmap.Scores) == 0 {
		t.Fatal("capability map empty")
	}

	if _, err := svc.PutDataContract(ctx, tenant, data.Contract{ID: "orders", Name: "Orders", SystemOfRecord: "erp", Classification: "internal", Fields: []data.Field{{Name: "id", Type: "string", Required: true}, {Name: "amount", Type: "decimal"}}}); err != nil {
		t.Fatal(err)
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"records":[{"order_id":"o-1","amount":42}]}`))
	}))
	defer upstream.Close()
	if _, err := svc.CreateDataConnector(ctx, tenant, data.Connector{ID: "erp-http", Name: "ERP", URL: upstream.URL, Mapping: data.Mapping{ConnectorID: "erp-http", Fields: map[string]string{"order_id": "id", "amount": "amount"}}, Direction: "inbound", Enabled: true}, ""); err != nil {
		t.Fatal(err)
	}
	result, err := svc.SyncDataConnector(ctx, tenant, "erp-http", "orders")
	if err != nil {
		t.Fatal(err)
	}
	if result.Records != 1 {
		t.Fatalf("sync records = %+v", result)
	}
	if err := svc.SetRolePermission(ctx, tenant, "data_reader", "data.read"); err != nil {
		t.Fatal(err)
	}
	decision, err := svc.DataAccess(ctx, tenant, "reader-1", []string{"data_reader"}, data.AccessRequest{ID: "a1", Purpose: "test", Contract: "orders", Fields: []string{"id", "pii.email"}})
	if err != nil {
		t.Fatal(err)
	}
	if !decision.Allowed || len(decision.Masked) == 0 {
		t.Fatalf("access decision = %+v", decision)
	}

	if _, err := svc.PutAgentProfile(ctx, tenant, AgentProfile{AgentID: "agent-1", Name: "Agent", Tools: []string{"search"}, MaxSteps: 2, BudgetCents: 10, Risk: "R1"}); err != nil {
		t.Fatal(err)
	}
	run, err := svc.StartAgentRun(ctx, tenant, "agent-1", "research")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RecordAgentStep(ctx, tenant, run.RunID, intelligence.ToolCall{Tool: "search", CostCents: 6, Status: "ok", At: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RecordAgentStep(ctx, tenant, run.RunID, intelligence.ToolCall{Tool: "search", CostCents: 6, Status: "ok", At: time.Now().UTC()}); err == nil {
		t.Fatal("expected budget error")
	}
	if _, err := svc.FinishAgentRun(ctx, tenant, run.RunID, "completed"); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.PutPolicyRule(ctx, tenant, governance.PolicyRule{ID: "deny-t2", Name: "deny T2", Effect: "deny", Permissions: []string{"sales_order.confirm"}, Risk: "R2"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.PutTrustScore(ctx, tenant, "operator-1", 20, map[string]any{"reason": "test"}); err != nil {
		t.Fatal(err)
	}
	policyDecision, err := svc.DecidePolicy(ctx, tenant, "operator-1", []string{"operator"}, "sales_order.confirm", "sales_order/o1", "R2", nil, "business")
	if err != nil {
		t.Fatal(err)
	}
	if policyDecision.Allowed {
		t.Fatalf("expected deny decision: %+v", policyDecision)
	}

	if _, err := svc.Create(ctx, tenant, "SalesOrder", "o1", map[string]any{"customer_id": "c1", "amount": 10}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetRolePermission(ctx, tenant, "operator", "sales_order.confirm"); err != nil {
		t.Fatal(err)
	}
	actor := governance.Identity{TenantID: tenant, ID: "operator-1", Kind: "human", Roles: []string{"operator"}}
	if _, err := svc.IssueGrant(ctx, actor, eep.Grant{ID: "g1", TenantID: tenant, OwnerID: "owner", OwnerKind: "human", ActorID: actor.ID, Capability: "sales.confirm", EntityType: "SalesOrder", EntityID: "o1", Permission: "sales_order.confirm", Risk: "R2", MaxCalls: 1, ExpiresAt: time.Now().Add(time.Hour)}); err == nil {
		t.Fatal("expected grant denied by policy")
	}
}
