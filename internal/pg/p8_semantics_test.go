package pg

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"eoi/internal/capability"
	"eoi/internal/eep"
	"eoi/internal/governance"
	"eoi/internal/model"
	"eoi/internal/operating"
)

func TestP8SemanticClosure(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()
	pool, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	svc := New(pool)
	tenant := fmt.Sprintf("p8_%d", time.Now().UnixNano())
	if err := svc.EnsureTenant(ctx, tenant, "P8 semantic closure"); err != nil {
		t.Fatal(err)
	}
	compiled, err := model.Load("../../domainpacks/sales_order.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Load(ctx, tenant, compiled); err != nil {
		t.Fatal(err)
	}
	for _, permission := range []string{"sales_order.confirm", "sales_order.fulfill"} {
		if err := svc.SetRolePermission(ctx, tenant, "operator", permission); err != nil {
			t.Fatal(err)
		}
	}
	actor := governance.Identity{TenantID: tenant, ID: "human-1", Kind: "human", Roles: []string{"operator"}}
	if _, err := svc.Create(ctx, tenant, "SalesOrder", "p8-order", map[string]any{"customer_id": "c1", "amount": 150000}); err != nil {
		t.Fatal(err)
	}

	noApproval := eep.Grant{
		ID: "p8-no-approval", TenantID: tenant, OwnerID: "owner-1", OwnerKind: "human", ActorID: actor.ID,
		Capability: "sales.confirm", EntityType: "SalesOrder", EntityID: "p8-order",
		Permission: "sales_order.confirm", MaxCalls: 1, ExpiresAt: time.Now().Add(time.Hour),
		Scope:  &eep.GrantScope{AmountCents: 150000, DataClasses: []string{"financial"}, Environment: "business"},
		Limits: &eep.GrantLimits{MaxCalls: 1, MaxAmountCents: 150000},
	}
	if _, err := svc.IssueGrant(ctx, actor, noApproval); !errors.Is(err, eep.ErrApproval) {
		t.Fatalf("issue without approval = %v, want ErrApproval", err)
	}

	if err := svc.PutApproval(ctx, tenant, "p8-approval", "SalesOrder/p8-order:sales_order.confirm", "sales_order.confirm", "approver-1", true); err != nil {
		t.Fatal(err)
	}
	approved := noApproval
	approved.ID = "p8-approved"
	approved.ApprovalID = "p8-approval"
	approved.Limits = &eep.GrantLimits{MaxCalls: 2, MaxAmountCents: 150000}
	approved.MaxCalls = 2
	g, err := svc.IssueGrant(ctx, actor, approved)
	if err != nil {
		t.Fatal(err)
	}
	if g.IssuerID != actor.ID || g.AuthorizerID != "approver-1" || g.RiskClass == "" || !eepGrantSigned(*g) {
		t.Fatalf("grant chain = %+v", g)
	}
	req := eep.Request{
		ID: "p8-exec-1", TenantID: tenant, Actor: actor, RequesterID: "requester-1",
		GrantID: g.ID, Capability: "sales.confirm", EntityType: "SalesOrder", EntityID: "p8-order",
		Command: "ConfirmOrder", Environment: "business", DataClasses: []string{"financial"}, AmountCents: 150000,
	}
	result, err := svc.Execute(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if result.State != "confirmed" || result.Accountability.AuthorizerID != "approver-1" {
		t.Fatalf("result = %+v", result)
	}
	session, err := svc.EEPSession(ctx, tenant, result.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	if session.Status != eep.SessionSucceeded || session.RequesterID != "requester-1" || session.AuthorizerID != "approver-1" || len(session.Events) != 4 {
		t.Fatalf("session = %+v", session)
	}
	if _, err := svc.TransitionEEPSession(ctx, tenant, session.ID, "cancel", actor.ID, "too late"); !errors.Is(err, eep.ErrSessionState) {
		t.Fatalf("transition after terminal = %v, want ErrSessionState", err)
	}

	if _, err := svc.Create(ctx, tenant, "SalesOrder", "p8-tamper-order", map[string]any{"customer_id": "c2", "amount": 150000}); err != nil {
		t.Fatal(err)
	}
	if err := svc.PutApproval(ctx, tenant, "p8-tamper-approval", "SalesOrder/p8-tamper-order:sales_order.confirm", "sales_order.confirm", "approver-1", true); err != nil {
		t.Fatal(err)
	}
	tamperGrant, err := svc.IssueGrant(ctx, actor, eep.Grant{
		ID: "p8-tamper-grant", TenantID: tenant, OwnerID: "owner-1", OwnerKind: "human", ActorID: actor.ID,
		Capability: "sales.confirm", EntityType: "SalesOrder", EntityID: "p8-tamper-order",
		Permission: "sales_order.confirm", MaxCalls: 2, ExpiresAt: time.Now().Add(time.Hour),
		ApprovalID: "p8-tamper-approval",
		Scope:      &eep.GrantScope{AmountCents: 150000, DataClasses: []string{"financial"}, Environment: "business"},
		Limits:     &eep.GrantLimits{MaxCalls: 2, MaxAmountCents: 150000},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := TenantTx(ctx, pool, tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE eoi_core.grant_record SET signature='tampered' WHERE tenant_id=$1 AND grant_id=$2`, tenant, tamperGrant.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	_, err = svc.Execute(ctx, eep.Request{
		ID: "p8-exec-tampered", TenantID: tenant, Actor: actor, GrantID: tamperGrant.ID,
		Capability: "sales.confirm", EntityType: "SalesOrder", EntityID: "p8-tamper-order", Command: "ConfirmOrder",
	})
	if !errors.Is(err, eep.ErrSignature) {
		t.Fatalf("tampered grant = %v, want ErrSignature", err)
	}
	sessions, err := svc.EEPSessions(ctx, tenant, "", "", 100)
	if err != nil {
		t.Fatal(err)
	}
	var rejected bool
	for _, item := range sessions {
		if item.RequestID == "p8-exec-tampered" && item.Status == eep.SessionRejected {
			rejected = true
		}
	}
	if !rejected {
		t.Fatalf("tampered execution did not persist a rejected session: %+v", sessions)
	}

	// A long-running session can wait, resume and be cancelled. The transition
	// API must follow the same state machine as the in-memory runtime.
	if err := TenantTx(ctx, pool, tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.eep_session
			(tenant_id, session_id, request_id, grant_id, requester_id, actor_id, authorizer_id, owner_id, adapter_kind,
			 capability, entity_type, entity_id, command, status, state, execution_status, business_result,
			 verification_status, confidence, error_code, result_json)
			VALUES ($1,'session:p8-state','p8-state-req',$2,'requester-1',$3,'approver-1','owner-1','human',
			 'sales.confirm','SalesOrder','p8-order','ConfirmOrder','running','draft','pending','unverified','unverified',0,'','{}'::jsonb)`,
			tenant, g.ID, actor.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"wait", "resume", "cancel"} {
		session, err = svc.TransitionEEPSession(ctx, tenant, "session:p8-state", action, actor.ID, "p8 lifecycle")
		if err != nil {
			t.Fatalf("transition %s: %v", action, err)
		}
		want := map[string]string{"wait": eep.SessionWaiting, "resume": eep.SessionRunning, "cancel": eep.SessionCancelled}[action]
		if session.Status != want {
			t.Fatalf("transition %s status = %s, want %s", action, session.Status, want)
		}
	}

	if _, err := svc.PutCapabilityProvider(ctx, tenant, capability.Manifest{ID: "human:confirm", Kind: capability.KindHuman, Capabilities: []string{"sales.confirm"}, Enabled: true, Quality: 90}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PutCapabilityProvider(ctx, tenant, capability.Manifest{ID: "software:fulfill", Kind: capability.KindSoftware, Capabilities: []string{"sales.fulfill"}, Enabled: true, Quality: 80}); err != nil {
		t.Fatal(err)
	}
	objective := operating.Objective{ID: "p8-objective", Name: "Grow revenue", Owner: "ops", Metric: "revenue", Target: 1000, Direction: "increase"}
	plan, err := svc.CreateOperatingPlanFromObjective(ctx, tenant, objective)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Objective == nil || len(plan.Objective.Needs) != 2 || len(plan.Activity.Tasks) != 2 || len(plan.Activities) != 1 {
		t.Fatalf("derived plan = %+v", plan)
	}
	var dependent operating.Task
	for _, task := range plan.Activity.Tasks {
		if task.Capability == "sales.fulfill" {
			dependent = task
		}
	}
	if len(dependent.DependsOn) != 1 {
		t.Fatalf("derived dependency = %+v", dependent)
	}
	if _, err := svc.PutOperatingFact(ctx, tenant, operating.Fact{Metric: "revenue", Value: 1200, Source: "p8-test"}); err != nil {
		t.Fatal(err)
	}
	outcome, err := svc.RecomputeOperatingOutcome(ctx, tenant, plan.Activity.ID)
	if err != nil {
		t.Fatal(err)
	}
	if outcome.Actual != 1200 || outcome.Variance != 200 || !outcome.GoalMet {
		t.Fatalf("fact-derived outcome = %+v", outcome)
	}
	proposal, err := svc.ProposeModelChangeFromOutcome(ctx, tenant, plan.Activity.ID)
	if err != nil {
		t.Fatal(err)
	}
	if proposal.Recommendation != "review_target_and_guardrails" || proposal.Variance != 200 {
		t.Fatalf("proposal = %+v", proposal)
	}
}

func eepGrantSigned(g eep.Grant) bool {
	return g.Signature != "" && g.SignatureKeyID != ""
}
