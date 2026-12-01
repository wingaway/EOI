package eep

import (
	"errors"
	"testing"
	"time"

	"eoi/internal/governance"
	"eoi/internal/model"
	"eoi/internal/runtime"
)

func newService(t *testing.T) (*Service, *runtime.Engine, *governance.Engine, *governance.AuditLog) {
	t.Helper()
	c, err := model.Load("../../domainpacks/sales_order.json")
	if err != nil {
		t.Fatal(err)
	}
	rt := runtime.NewEngine()
	if err := rt.Load("t1", c); err != nil {
		t.Fatal(err)
	}
	pol := governance.New()
	pol.Allow("operator", "sales_order.confirm")
	audit := governance.NewAuditLog()
	return New(rt, pol, audit), rt, pol, audit
}

func issue(t *testing.T, s *Service) *Grant {
	t.Helper()
	actor := governance.Identity{TenantID: "t1", ID: "human-1", Kind: "human", Roles: []string{"operator"}}
	g, err := s.IssueGrant(actor, Grant{
		ID: "g1", TenantID: "t1", OwnerID: "owner-1", OwnerKind: "human", ActorID: "human-1",
		Capability: "sales.confirm", EntityType: "SalesOrder", EntityID: "o1",
		Permission: "sales_order.confirm", MaxCalls: 1, ExpiresAt: time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestFailureCreatesRejectedSession(t *testing.T) {
	s, _, _, _ := newService(t)
	actor := governance.Identity{TenantID: "t1", ID: "human-1", Kind: "human", Roles: []string{"operator"}}
	_, err := s.Execute(Request{ID: "rf", Actor: actor, GrantID: "missing", Capability: "sales.confirm", EntityType: "SalesOrder", EntityID: "o1", Command: "ConfirmOrder"})
	if !errors.Is(err, ErrNoGrant) {
		t.Fatalf("error = %v", err)
	}
	sess, err := s.Session("t1", "session:t1:rf")
	if err != nil {
		t.Fatal(err)
	}
	if sess.Status != SessionRejected {
		t.Fatalf("status = %s", sess.Status)
	}
	if sess.RequesterID != "human-1" || sess.ActorID != "human-1" {
		t.Fatalf("accountability = %#v", sess)
	}
}

func TestSessionStateMachineTransitions(t *testing.T) {
	s, _, _, _ := newService(t)
	now := time.Now().UTC()
	sess := &Session{ID: "session:t1:s1", TenantID: "t1", ActorID: "human-1", RequesterID: "human-1", OwnerID: "owner-1", Status: SessionAuthorized, CreatedAt: now, UpdatedAt: now}
	s.mu.Lock()
	s.sessions[tenantKey("t1", sess.ID)] = sess
	s.mu.Unlock()
	if _, err := s.TransitionSession("t1", sess.ID, "wait", "human-1", "external vendor"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.TransitionSession("t1", sess.ID, "resume", "human-1", "vendor replied"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.TransitionSession("t1", sess.ID, "cancel", "human-1", "operator cancelled"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.TransitionSession("t1", sess.ID, "resume", "human-1", "too late"); !errors.Is(err, ErrSessionState) {
		t.Fatalf("terminal session resumed: %v", err)
	}
}
func TestRequestWithoutGrantIsDenied(t *testing.T) {
	s, _, _, audit := newService(t)
	_, err := s.Execute(Request{
		ID: "r1", Actor: governance.Identity{TenantID: "t1", ID: "human-1", Kind: "human", Roles: []string{"operator"}},
		GrantID: "missing", Capability: "sales.confirm", EntityType: "SalesOrder", EntityID: "o1", Command: "ConfirmOrder",
	})
	if !errors.Is(err, ErrNoGrant) {
		t.Fatalf("error = %v", err)
	}
	if len(audit.Entries()) == 0 {
		t.Fatal("denial must be audited")
	}
}

func TestSessionVerificationRequiresIndependence(t *testing.T) {
	now := time.Now().UTC()
	sess := &Session{
		ID: "session:t1:verify", TenantID: "t1", ActorID: "human-1", RequesterID: "human-1",
		Status: SessionSucceeded, ExecutionStatus: "success", VerificationStatus: "unverified",
		CreatedAt: now, UpdatedAt: now,
	}
	if err := sess.MarkVerified("human-1", "met", "", now); !errors.Is(err, ErrGrantScope) {
		t.Fatalf("self-verification error = %v", err)
	}
	if err := sess.MarkVerified("human-2", "met", "checked against the settlement record", now); err != nil {
		t.Fatal(err)
	}
	if sess.VerificationStatus != "verified" || sess.BusinessResult != "met" || sess.VerifiedBy != "human-2" {
		t.Fatalf("verification = %#v", sess)
	}
	if len(sess.Events) == 0 || sess.Events[len(sess.Events)-1].Type != "verified" {
		t.Fatalf("events = %#v", sess.Events)
	}
	if err := sess.MarkVerified("human-3", "not_met", "second check", now); !errors.Is(err, ErrSessionState) {
		t.Fatalf("repeat verification error = %v", err)
	}
}

func TestGrantIsBoundToCommand(t *testing.T) {
	s, rt, _, _ := newService(t)
	if _, err := rt.Create("t1", "SalesOrder", "o1", map[string]any{"customer_id": "c1", "amount": 10}); err != nil {
		t.Fatal(err)
	}
	g := issue(t, s)
	if g.Command != "ConfirmOrder" {
		t.Fatalf("grant command = %q", g.Command)
	}
	actor := governance.Identity{TenantID: "t1", ID: "human-1", Kind: "human", Roles: []string{"operator"}}
	// The request claims the grant's capability; only command binding can
	// reject a different command on the same entity.
	_, err := s.Execute(Request{ID: "cross-command", Actor: actor, GrantID: g.ID, Capability: "sales.confirm", EntityType: "SalesOrder", EntityID: "o1", Command: "FulfillOrder"})
	if !errors.Is(err, ErrGrantScope) {
		t.Fatalf("cross-command error = %v", err)
	}
}

func TestGrantIsScoped(t *testing.T) {
	s, rt, _, _ := newService(t)
	if _, err := rt.Create("t1", "SalesOrder", "o1", map[string]any{"customer_id": "c1", "amount": 10}); err != nil {
		t.Fatal(err)
	}
	g := issue(t, s)
	actor := governance.Identity{TenantID: "t1", ID: "human-1", Kind: "human", Roles: []string{"operator"}}

	if _, err := s.Execute(Request{ID: "r1", Actor: actor, GrantID: g.ID, Capability: "sales.confirm", EntityType: "SalesOrder", EntityID: "o2", Command: "ConfirmOrder"}); !errors.Is(err, ErrGrantScope) {
		t.Fatalf("wrong entity error = %v", err)
	}
	if _, err := s.Execute(Request{ID: "r2", Actor: governance.Identity{TenantID: "t1", ID: "human-2", Kind: "human", Roles: []string{"operator"}}, GrantID: g.ID, Capability: "sales.confirm", EntityType: "SalesOrder", EntityID: "o1", Command: "ConfirmOrder"}); !errors.Is(err, ErrGrantScope) {
		t.Fatalf("wrong actor error = %v", err)
	}
	if _, err := s.Execute(Request{ID: "r3", Actor: actor, GrantID: g.ID, Capability: "other", EntityType: "SalesOrder", EntityID: "o1", Command: "ConfirmOrder"}); !errors.Is(err, ErrGrantScope) {
		t.Fatalf("wrong capability error = %v", err)
	}
	res, err := s.Execute(Request{ID: "r4", Actor: actor, GrantID: g.ID, Capability: "sales.confirm", EntityType: "SalesOrder", EntityID: "o1", Command: "ConfirmOrder"})
	if err != nil {
		t.Fatal(err)
	}
	if res.State != "confirmed" {
		t.Fatalf("state = %s", res.State)
	}
	if g.Used != 1 {
		t.Fatalf("used = %d", g.Used)
	}
}

func TestSessionEvidenceAndUnknownQueue(t *testing.T) {
	s, rt, _, _ := newService(t)
	if _, err := rt.Create("t1", "SalesOrder", "o1", map[string]any{"customer_id": "c1", "amount": 10}); err != nil {
		t.Fatal(err)
	}
	g := issue(t, s)
	actor := governance.Identity{TenantID: "t1", ID: "human-1", Kind: "human", Roles: []string{"operator"}}
	res, err := s.Execute(Request{ID: "session-run", Actor: actor, GrantID: g.ID, Capability: "sales.confirm", EntityType: "SalesOrder", EntityID: "o1", Command: "ConfirmOrder"})
	if err != nil {
		t.Fatal(err)
	}
	if res.SessionID == "" {
		t.Fatal("result has no session id")
	}
	sess, err := s.Session("t1", res.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	if sess.Status != "succeeded" || len(sess.Events) != 4 || len(sess.Evidence) == 0 {
		t.Fatalf("session = %+v", sess)
	}
	if sess.Evidence[0].SHA256 == "" {
		t.Fatal("evidence has no digest")
	}

	queue := s.UnknownResults()
	if err := queue.Add(UnknownResult{ID: "u1", TenantID: "t1", SessionID: sess.ID, RequestID: res.RequestID, Status: "open"}); err != nil {
		t.Fatal(err)
	}
	if got := queue.List("t1"); len(got) != 1 {
		t.Fatalf("unknown list = %+v", got)
	}
	if _, err := queue.Resolve("t1", "u1", "human-1", "resolved"); err != nil {
		t.Fatal(err)
	}
	if got := queue.List("t1"); len(got) != 0 {
		t.Fatalf("resolved unknown still open: %+v", got)
	}
}

type stubAdapter struct{ kind string }

func (a stubAdapter) Kind() string { return a.kind }
func (a stubAdapter) Execute(Session, Request) (AdapterResult, error) {
	return AdapterResult{Status: "succeeded"}, nil
}

func TestAdapterRegistryHasFourKinds(t *testing.T) {
	s, _, _, _ := newService(t)
	for _, kind := range []string{"human", "agent", "software", "device"} {
		if err := s.Adapters().Register(stubAdapter{kind: kind}); err != nil {
			t.Fatal(err)
		}
	}
	if len(s.Adapters().Kinds()) != 4 {
		t.Fatalf("adapter kinds = %+v", s.Adapters().Kinds())
	}
	if err := s.Adapters().Register(stubAdapter{kind: "human"}); err == nil {
		t.Fatal("duplicate adapter must be rejected")
	}
	if err := s.Adapters().Register(stubAdapter{kind: "unknown"}); err == nil {
		t.Fatal("unknown adapter kind must be rejected")
	}
}

func TestRepeatedRequestIsIdempotent(t *testing.T) {
	s, rt, _, _ := newService(t)
	if _, err := rt.Create("t1", "SalesOrder", "o1", map[string]any{"customer_id": "c1", "amount": 10}); err != nil {
		t.Fatal(err)
	}
	g := issue(t, s)
	actor := governance.Identity{TenantID: "t1", ID: "human-1", Kind: "human", Roles: []string{"operator"}}
	req := Request{ID: "same", Actor: actor, GrantID: g.ID, Capability: "sales.confirm", EntityType: "SalesOrder", EntityID: "o1", Command: "ConfirmOrder"}
	first, err := s.Execute(req)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Execute(req)
	if err != nil {
		t.Fatal(err)
	}
	if first.RequestID != second.RequestID || g.Used != 1 {
		t.Fatalf("first=%+v second=%+v used=%d", first, second, g.Used)
	}
}

func TestAccountabilityRequiresHumanOwner(t *testing.T) {
	s, rt, _, _ := newService(t)
	if _, err := rt.Create("t1", "SalesOrder", "o1", map[string]any{"customer_id": "c1", "amount": 10}); err != nil {
		t.Fatal(err)
	}
	g := issue(t, s)
	actor := governance.Identity{TenantID: "t1", ID: "human-1", Kind: "human", Roles: []string{"operator"}}
	res, err := s.Execute(Request{ID: "r1", Actor: actor, GrantID: g.ID, Capability: "sales.confirm", EntityType: "SalesOrder", EntityID: "o1", Command: "ConfirmOrder"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Accountability.OwnerID != "owner-1" || res.Accountability.ActorID != "human-1" || res.Accountability.GrantID != "g1" {
		t.Fatalf("accountability = %+v", res.Accountability)
	}
	bad := Grant{ID: "g2", TenantID: "t1", OwnerID: "agent-1", OwnerKind: "agent", ActorID: "human-1", Capability: "sales.confirm", EntityType: "SalesOrder", EntityID: "o1", Permission: "sales_order.confirm", MaxCalls: 1, ExpiresAt: time.Now().Add(time.Hour)}
	if _, err := s.IssueGrant(actor, bad); err == nil {
		t.Fatal("agent owner must be rejected")
	}
}
