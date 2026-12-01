package projection

import (
	"errors"
	"testing"
	"time"

	"eoi/internal/eep"
	"eoi/internal/model"
)

func loadSalesOrder(t *testing.T) *model.Compiled {
	t.Helper()
	c, err := model.Load("../../domainpacks/sales_order.json")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestBindingsCarryAuthorityAndEventContract(t *testing.T) {
	c := loadSalesOrder(t)
	bindings, err := Bindings(c.Package, "sales")
	if err != nil {
		t.Fatal(err)
	}
	if len(bindings) != 2 {
		t.Fatalf("bindings = %d", len(bindings))
	}
	confirm := bindings[0]
	if confirm.Command != "ConfirmOrder" || confirm.Permission != "sales_order.confirm" || confirm.To != "confirmed" {
		t.Fatalf("binding = %+v", confirm)
	}
	if len(confirm.RequiredFields) == 0 || confirm.RequiredFields[0] != "amount" {
		t.Fatalf("required fields = %v", confirm.RequiredFields)
	}
}

func TestExecutorRunsGovernedProjectionAction(t *testing.T) {
	c := loadSalesOrder(t)
	executor, err := NewExecutor(c.Package, PermissionAuthorizer{})
	if err != nil {
		t.Fatal(err)
	}
	grant := &Grant{ID: "g1", Subject: "alice", Permissions: []string{"sales_order.confirm"}}
	result, err := executor.Execute(Request{
		WorkspaceID: "sales_workspace", Entity: "SalesOrder", ID: "o1", Command: "ConfirmOrder",
		Principal: Principal{ID: "alice", Kind: "human"}, Grant: grant, CreateIfMissing: true,
		Attributes: map[string]any{"customer_id": "c1", "amount": 10.0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.State != "confirmed" || result.Event.Command != "ConfirmOrder" {
		t.Fatalf("result = %+v", result)
	}
}

func TestExecutorRequiresApprovalForHighRiskBinding(t *testing.T) {
	c, err := model.Load("../../spec/self-model.json")
	if err != nil {
		t.Fatal(err)
	}
	executor, err := NewExecutor(c.Package, PermissionAuthorizer{})
	if err != nil {
		t.Fatal(err)
	}
	grant := &Grant{ID: "g1", Subject: "alice", Permissions: []string{"eoi.model.publish"}}
	_, err = executor.Execute(Request{
		WorkspaceID: "self_model_workspace", Entity: "ModelPackage", ID: "self-proof", Command: "PublishPackage",
		Principal: Principal{ID: "alice", Kind: "human"}, Grant: grant, CreateIfMissing: true,
		Attributes: map[string]any{"name": "eoi", "version": "1.0.0", "digest": "sha256:proof"},
	})
	if !errors.Is(err, ErrApproval) {
		t.Fatalf("error = %v, want approval required", err)
	}

	compileGrant := &Grant{ID: "g2", Subject: "alice", Permissions: []string{"eoi.model.compile"}}
	if _, err := executor.Execute(Request{
		WorkspaceID: "self_model_workspace", Entity: "ModelPackage", ID: "self-proof", Command: "CompilePackage",
		Principal: Principal{ID: "alice", Kind: "human"}, Grant: compileGrant, CreateIfMissing: true,
		Attributes: map[string]any{"name": "eoi", "version": "1.0.0", "digest": "sha256:proof"},
	}); err != nil {
		t.Fatal(err)
	}
	result, err := executor.Execute(Request{
		WorkspaceID: "self_model_workspace", Entity: "ModelPackage", ID: "self-proof", Command: "PublishPackage",
		Principal: Principal{ID: "alice", Kind: "human"}, Grant: grant, Approval: &Approval{ID: "approval-1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.State != "published" {
		t.Fatalf("state = %s, want published", result.State)
	}
	if result.Approval == nil || result.Approval.ID != "approval-1" {
		t.Fatalf("approval = %+v", result.Approval)
	}
}

func TestExecutorRejectsMissingGrant(t *testing.T) {
	c := loadSalesOrder(t)
	executor, err := NewExecutor(c.Package, PermissionAuthorizer{})
	if err != nil {
		t.Fatal(err)
	}
	_, err = executor.Execute(Request{
		WorkspaceID: "sales_workspace", ID: "o1", Command: "ConfirmOrder",
		Principal: Principal{ID: "alice", Kind: "human"}, CreateIfMissing: true,
		Attributes: map[string]any{"customer_id": "c1", "amount": 10.0},
	})
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("error = %v, want unauthorized", err)
	}
}

func TestExecutorRejectsWrongWorkspace(t *testing.T) {
	c := loadSalesOrder(t)
	executor, err := NewExecutor(c.Package, PermissionAuthorizer{})
	if err != nil {
		t.Fatal(err)
	}
	grant := &Grant{ID: "g1", WorkspaceID: "finance_workspace", Permissions: []string{"sales_order.confirm"}}
	_, err = executor.Execute(Request{
		WorkspaceID: "sales_workspace", ID: "o1", Command: "ConfirmOrder",
		Principal: Principal{ID: "alice", Kind: "human"}, Grant: grant, CreateIfMissing: true,
		Attributes: map[string]any{"customer_id": "c1", "amount": 10.0},
	})
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("error = %v, want unauthorized", err)
	}
}

func TestDenyAllIsDefault(t *testing.T) {
	c := loadSalesOrder(t)
	executor, err := NewExecutor(c.Package, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = executor.Execute(Request{WorkspaceID: "sales_workspace", ID: "o1", Command: "ConfirmOrder", Grant: &Grant{Permissions: []string{"sales_order.confirm"}}})
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("error = %v, want unauthorized", err)
	}
}

func TestGrantFromEEPIsBoundedAndNeverWidens(t *testing.T) {
	c := loadSalesOrder(t)
	executor, err := NewExecutor(c.Package, PermissionAuthorizer{})
	if err != nil {
		t.Fatal(err)
	}
	base := eep.Grant{
		ID: "eep-1", TenantID: "t1", ActorID: "alice", Capability: "sales.confirm",
		EntityType: "SalesOrder", EntityID: "o1", Permission: "sales_order.confirm",
		ExpiresAt: time.Now().Add(time.Hour),
	}
	grant := GrantFromEEP(base)
	request := Request{
		TenantID: "t1", WorkspaceID: "sales_workspace", Entity: "SalesOrder", ID: "o1", Command: "ConfirmOrder",
		Principal: Principal{ID: "alice", Kind: "human"}, Grant: grant, CreateIfMissing: true,
		Attributes: map[string]any{"customer_id": "c1", "amount": 10.0},
	}
	if _, err := executor.Execute(request); err != nil {
		t.Fatalf("bounded EEP grant should authorize: %v", err)
	}

	wrongCapability := GrantFromEEP(base)
	wrongCapability.Capability = "sales.fulfill"
	request.Grant = wrongCapability
	if _, err := executor.Execute(request); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("widened capability error = %v, want unauthorized", err)
	}

	wrongEntity := GrantFromEEP(base)
	wrongEntity.EntityID = "o2"
	request.Grant = wrongEntity
	if _, err := executor.Execute(request); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("mismatched entity error = %v, want unauthorized", err)
	}

	wrongTenant := GrantFromEEP(base)
	request.Grant = wrongTenant
	request.TenantID = "t2"
	if _, err := executor.Execute(request); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("mismatched tenant error = %v, want unauthorized", err)
	}
	request.TenantID = "t1"

	expired := GrantFromEEP(base)
	past := time.Now().Add(-time.Minute)
	expired.ExpiresAt = &past
	request.Grant = expired
	if _, err := executor.Execute(request); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("expired grant error = %v, want unauthorized", err)
	}
}
