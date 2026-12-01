package kernel

import (
	"errors"
	"testing"
)

func contractPackage() Package {
	return Package{
		ID: "test", Version: "1.0.0",
		Entities: []Entity{{Name: "Order", Attributes: []Attribute{{Name: "amount", Type: "decimal"}}, States: []string{"draft", "done"}, Initial: "draft"}},
		Commands: []Command{{Name: "Complete", Entity: "Order", From: []string{"draft"}, To: "done"}},
		Events: []EventContract{{
			ID: "order.completed", Entity: "Order", Command: "Complete",
			Type: "Order.Completed", RequiredFields: []string{"amount"},
		}},
	}
}

func TestValidateEventContractAcceptsPresentField(t *testing.T) {
	pkg := contractPackage()
	if err := pkg.ValidateEventContract("Order", "Complete", map[string]any{"amount": 0}, false); err != nil {
		t.Fatal(err)
	}
}

func TestValidateEventContractRejectsMissingField(t *testing.T) {
	pkg := contractPackage()
	err := pkg.ValidateEventContract("Order", "Complete", map[string]any{}, false)
	if err == nil || !errors.Is(err, ErrContract) {
		t.Fatalf("error = %v, want contract violation", err)
	}
	var violation *ContractViolation
	if !errors.As(err, &violation) || violation.Field != "amount" {
		t.Fatalf("violation = %+v", violation)
	}
}

func TestValidateEventContractRejectsEmptyEvidence(t *testing.T) {
	pkg := contractPackage()
	pkg.Events[0].RequiredFields = nil
	pkg.Events[0].EvidenceRequired = true
	if err := pkg.ValidateEventContract("Order", "Complete", map[string]any{}, false); err == nil {
		t.Fatal("missing evidence must be rejected")
	}
	if err := pkg.ValidateEventContract("Order", "Complete", map[string]any{}, true); err != nil {
		t.Fatal(err)
	}
}

func TestValidateEventContractWithoutContractPasses(t *testing.T) {
	pkg := contractPackage()
	pkg.Events = nil
	if err := pkg.ValidateEventContract("Order", "Complete", nil, false); err != nil {
		t.Fatal(err)
	}
}
