package experience

import (
	"errors"
	"testing"

	"eoi/internal/governance"
	"eoi/internal/kernel"
	"eoi/internal/model"
	"eoi/internal/runtime"
)

func fixture(t *testing.T) (*model.Compiled, *runtime.Instance, *governance.Engine) {
	t.Helper()
	c, err := model.Load("../../domainpacks/sales_order.json")
	if err != nil {
		t.Fatal(err)
	}
	rt := runtime.NewEngine()
	if err := rt.Load("t1", c); err != nil {
		t.Fatal(err)
	}
	inst, err := rt.Create("t1", "SalesOrder", "o1", map[string]any{"customer_id": "c1", "amount": 99})
	if err != nil {
		t.Fatal(err)
	}
	pol := governance.New()
	pol.Allow("sales", "sales_order.confirm")
	pol.Allow("finance", "sales_order.amount")
	return c, inst, pol
}

func TestWorkspaceViewByRole(t *testing.T) {
	c, inst, pol := fixture(t)
	p := NewProjector(pol)
	ws := c.Package.Workspaces[0]
	view, err := p.Project(governance.Identity{TenantID: "t1", ID: "u1", Kind: "human", Roles: []string{"sales"}}, ws, inst)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Fields) != 3 || view.Fields[0] != "customer_id" || view.Values["amount"] != 99 {
		t.Fatalf("view = %+v", view)
	}
	finance := c.Package.Workspaces[1]
	if _, err := p.Project(governance.Identity{TenantID: "t1", ID: "u2", Kind: "human", Roles: []string{"sales"}}, finance, inst); !errors.Is(err, ErrRole) {
		t.Fatalf("wrong role error = %v", err)
	}
}

func TestActionsFilteredByPolicy(t *testing.T) {
	c, inst, pol := fixture(t)
	p := NewProjector(pol)
	view, err := p.Project(governance.Identity{TenantID: "t1", ID: "u1", Kind: "human", Roles: []string{"sales"}}, c.Package.Workspaces[0], inst)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Actions) != 1 || view.Actions[0] != "ConfirmOrder" {
		t.Fatalf("actions = %+v", view.Actions)
	}
}

func TestRoleSchemaProjectsDifferentFieldsForSameEntity(t *testing.T) {
	c, inst, pol := fixture(t)
	p := NewProjector(pol)
	if err := p.PutRoleSchema(RoleSchema{TenantID: "t1", EntityType: "SalesOrder", Role: "sales", Fields: []string{"customer_id", "state"}, Actions: []string{"ConfirmOrder"}}); err != nil {
		t.Fatal(err)
	}
	if err := p.PutRoleSchema(RoleSchema{TenantID: "t1", EntityType: "SalesOrder", Role: "finance", Fields: []string{"amount"}, HiddenFields: []string{"customer_id"}}); err != nil {
		t.Fatal(err)
	}
	sales, err := p.Project(governance.Identity{TenantID: "t1", ID: "u1", Kind: "human", Roles: []string{"sales"}}, c.Package.Workspaces[0], inst)
	if err != nil {
		t.Fatal(err)
	}
	if len(sales.Fields) != 2 || sales.Values["amount"] != nil || len(sales.Actions) != 1 {
		t.Fatalf("sales schema view = %+v", sales)
	}
	finance, err := p.Project(governance.Identity{TenantID: "t1", ID: "u2", Kind: "human", Roles: []string{"finance"}}, c.Package.Workspaces[1], inst)
	if err != nil {
		t.Fatal(err)
	}
	if len(finance.Fields) != 1 || finance.Fields[0] != "amount" || finance.Values["amount"] != 99 {
		t.Fatalf("finance schema view = %+v", finance)
	}
}

var _ = kernel.Workspace{}
