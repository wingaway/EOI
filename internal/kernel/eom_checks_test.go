package kernel_test

import (
	"testing"

	"eoi/internal/kernel"
	"eoi/internal/model"
)

func TestEnterpriseModelChecksAndApproval(t *testing.T) {
	compiled, err := model.Load("../../domainpacks/sales_order.json")
	if err != nil {
		t.Fatal(err)
	}
	pkg := compiled.Package
	if pkg.EOM == nil {
		t.Skip("sales pack has no EOM")
	}
	validation := pkg.EOM.ValidateEnterpriseModel(pkg)
	if len(validation.Checks) != 9 {
		t.Fatalf("expected nine checks, got %+v", validation)
	}
	if validation.Blocking > 0 {
		t.Fatalf("published sales pack should not have blocking EOM findings: %+v", validation.Findings)
	}
	element := pkg.EOM.ValueCreationModel[0]
	if element.Provenance == nil {
		element.Provenance = &kernel.EOMProvenance{SourceType: "inferred"}
	}
	if err := pkg.EOM.ApproveElement(element.ID, "owner-1", "2026-12-01T00:00:00Z"); err != nil {
		t.Fatalf("approve: %v", err)
	}
	approved := false
	for _, item := range pkg.EOM.ValueCreationModel {
		if item.ID == element.ID && item.Provenance != nil && item.Provenance.Approval.Status == "approved" {
			approved = true
		}
	}
	if !approved {
		t.Fatal("approval was not persisted on the element")
	}
}
