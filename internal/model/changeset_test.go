package model

import (
	"encoding/json"
	"testing"
)

func TestChangeSetAppliesPointerAndProducesMigration(t *testing.T) {
	pkg := loadSalesPackage(t)
	value, _ := json.Marshal(2.5)
	result, err := ApplyChangeSet(pkg, ChangeSet{
		ID: "cs-target", Rationale: "raise the target", Author: "owner-1",
		Changes: []ChangeOp{{Op: "replace", Path: "/goals/0/target", Value: value}},
	})
	if err != nil {
		t.Fatalf("apply change set: %v", err)
	}
	if result.Package.Version == pkg.Version {
		t.Fatalf("version did not change: %s", result.Package.Version)
	}
	if result.Package.Goals[0].Target != 2.5 {
		t.Fatalf("target not applied: %v", result.Package.Goals[0].Target)
	}
	if !result.Migration.ReviewRequired || len(result.Migration.Steps) == 0 {
		t.Fatalf("expected a reviewable migration plan: %+v", result.Migration)
	}
	if result.Compilation == nil || result.Compilation.Digest == "" {
		t.Fatalf("expected compiled artifact")
	}
}

func TestChangeSetRejectsBrokenPath(t *testing.T) {
	pkg := loadSalesPackage(t)
	if _, err := ApplyToPackage(pkg, ChangeSet{ID: "bad", Changes: []ChangeOp{{Op: "replace", Path: "/not_there", Value: json.RawMessage(`1`)}}}); err == nil {
		t.Fatal("expected missing path to fail")
	}
}
