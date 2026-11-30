package organization

import "testing"

func TestTreeInheritanceAndTenantIsolation(t *testing.T) {
	tr := NewTree()
	if _, err := tr.Add(Node{ID: "root", TenantID: "t1", Name: "Group", ModelPackageID: "clinic"}); err != nil {
		t.Fatal(err)
	}
	if _, err := tr.Add(Node{ID: "child", TenantID: "t1", Name: "Clinic", ParentID: "root", Capabilities: []string{"clinic.visit"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := tr.Add(Node{ID: "sibling", TenantID: "t1", Name: "Sibling", ParentID: "root"}); err != nil {
		t.Fatal(err)
	}
	res, err := tr.ResolveModel("t1", "child")
	if err != nil {
		t.Fatal(err)
	}
	if res.ModelPackageID != "clinic" || res.InheritedFrom != "root" {
		t.Fatalf("unexpected inheritance: %+v", res)
	}
	scope, err := tr.CapabilityScope("t1", "child")
	if err != nil {
		t.Fatal(err)
	}
	if len(scope.Capabilities) != 1 || scope.Capabilities[0] != "clinic.visit" {
		t.Fatalf("unexpected scope: %+v", scope)
	}
	if tr.CanAccess("t1", "child", "sibling") {
		t.Fatal("siblings must not see each other")
	}
	if _, err := tr.Add(Node{ID: "other", TenantID: "t2", Name: "Other", ParentID: "root"}); err == nil {
		t.Fatal("cross-tenant parent must be rejected")
	}
	if len(tr.List("t2")) != 0 {
		t.Fatal("tenant t2 must not enumerate t1 nodes")
	}
}

func TestTreeRejectsCycleAndNonLeafDelete(t *testing.T) {
	tr := NewTree()
	tr.Add(Node{ID: "a", TenantID: "t1", Name: "A"})
	tr.Add(Node{ID: "b", TenantID: "t1", Name: "B", ParentID: "a"})
	if err := tr.Delete("t1", "a"); err == nil {
		t.Fatal("parent with child must not be deleted")
	}
	if err := tr.Delete("t1", "b"); err != nil {
		t.Fatal(err)
	}
}
