package organization

import (
	"testing"
	"time"
)

func TestEffectivePolicyNarrowsParent(t *testing.T) {
	tree := NewTree()
	if _, err := tree.Add(Node{ID: "root", TenantID: "t1", Name: "Group"}); err != nil {
		t.Fatal(err)
	}
	if _, err := tree.Add(Node{ID: "child", TenantID: "t1", Name: "Clinic", ParentID: "root"}); err != nil {
		t.Fatal(err)
	}
	if err := tree.SetPolicy(Policy{TenantID: "t1", NodeID: "root", AllowedCapabilities: []string{"a", "b"}, MaxAmountCents: 1000, DeniedPermissions: []string{"x"}}); err != nil {
		t.Fatal(err)
	}
	if err := tree.SetPolicy(Policy{TenantID: "t1", NodeID: "child", AllowedCapabilities: []string{"b", "c"}, MaxAmountCents: 5000}); err != nil {
		t.Fatal(err)
	}
	effective := tree.EffectivePolicy("t1", "child", Policy{})
	if len(effective.AllowedCapabilities) != 1 || effective.AllowedCapabilities[0] != "b" {
		t.Fatalf("capabilities must intersect: %+v", effective.AllowedCapabilities)
	}
	if effective.MaxAmountCents != 1000 {
		t.Fatalf("child must not widen parent limit: %d", effective.MaxAmountCents)
	}
	if len(effective.DeniedPermissions) != 1 || effective.DeniedPermissions[0] != "x" {
		t.Fatalf("denied permissions must union: %+v", effective.DeniedPermissions)
	}
}

func TestMemberAuthorityInheritsUpward(t *testing.T) {
	tree := NewTree()
	for _, node := range []Node{{ID: "root", TenantID: "t1", Name: "Group"}, {ID: "child", TenantID: "t1", Name: "Clinic", ParentID: "root"}} {
		if _, err := tree.Add(node); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tree.AddMember(Member{TenantID: "t1", MemberID: "m1", NodeID: "root", UserID: "u1", Name: "Root Manager", Role: "manager", Active: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := tree.AddMember(Member{TenantID: "t1", MemberID: "m2", NodeID: "child", UserID: "u2", Name: "Child Manager", Role: "manager", Active: true}); err != nil {
		t.Fatal(err)
	}
	if !tree.HasAuthorityOver("t1", "m1", "child") {
		t.Fatal("parent manager must have authority over child")
	}
	if tree.HasAuthorityOver("t1", "m2", "root") {
		t.Fatal("child manager must not escalate to parent")
	}
}

func TestGroupConsolidationEliminatesAndReportsControlFailures(t *testing.T) {
	group := Group{ID: "g1", TenantID: "t1", Entities: []LegalEntity{
		{ID: "e1", TenantID: "t1", Name: "Holdings", OwnershipPercent: 100, ConsolidationMethod: "full"},
		{ID: "e2", TenantID: "t1", Name: "Clinic", ParentID: "e1", OwnershipPercent: 80, ConsolidationMethod: "full"},
	}}
	report, err := group.Consolidate([]InternalTransaction{
		{ID: "tx1", TenantID: "t1", FromEntity: "e1", ToEntity: "e2", AmountCents: 500, Currency: "CNY", ArmLength: true, Eliminated: true},
		{ID: "tx2", TenantID: "t1", FromEntity: "e2", ToEntity: "e1", AmountCents: 250, Currency: "CNY", ArmLength: false, Eliminated: false},
	}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if report.EliminatedCents != 500 {
		t.Fatalf("expected 500 eliminated, got %d", report.EliminatedCents)
	}
	if len(report.Uneliminated) != 1 || len(report.ControlFailures) != 1 {
		t.Fatalf("expected one uneliminated and one control failure: %+v", report)
	}
}
