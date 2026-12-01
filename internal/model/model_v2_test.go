package model

import (
	"encoding/json"
	"strings"
	"testing"

	"eoi/internal/kernel"
)

func loadPack(t *testing.T, path string) kernel.Package {
	t.Helper()
	compiled, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return compiled.Package
}

func clonePack(t *testing.T, pkg kernel.Package) kernel.Package {
	t.Helper()
	raw, err := json.Marshal(pkg)
	if err != nil {
		t.Fatal(err)
	}
	var out kernel.Package
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestCompileDetailedStagesAndDigest(t *testing.T) {
	pkg := loadPack(t, "../../domainpacks/sales_order.json")
	report, err := CompileDetailed(pkg)
	if err != nil {
		t.Fatal(err)
	}
	if report.ID != "sales_order" || report.Version != "1.0.0" {
		t.Fatalf("report identity = %+v", report)
	}
	if len(report.Stages) != 8 {
		t.Fatalf("stages = %+v", report.Stages)
	}
	for _, stage := range report.Stages {
		if stage.Name == "compatibility_analysis" {
			if stage.Status != "skipped" {
				t.Fatalf("stage %s = %s (%s)", stage.Name, stage.Status, stage.Detail)
			}
			continue
		}
		if stage.Status != "passed" {
			t.Fatalf("stage %s = %s (%s)", stage.Name, stage.Status, stage.Detail)
		}
	}
	if len(report.Tests) == 0 {
		t.Fatal("expected generated test baseline")
	}
	if !report.Artifact.Immutable || len(report.Artifact.SHA256) != 64 || report.Artifact.Size == 0 {
		t.Fatalf("artifact = %+v", report.Artifact)
	}
	if len(report.Digest) != 64 {
		t.Fatalf("digest = %q", report.Digest)
	}
	if strings.Contains(strings.ToLower(report.Digest), "sales_order") {
		t.Fatalf("digest leaked package id")
	}
	if len(report.Dependencies) == 0 {
		t.Fatal("expected dependency catalog")
	}
}

func TestCompileEvolutionMarksIncompatibleStage(t *testing.T) {
	base := loadPack(t, "../../domainpacks/sales_order.json")
	next := clonePack(t, base)
	next.Version = "1.1.0"
	for i := range next.Entities {
		if next.Entities[i].Name != "SalesOrder" {
			continue
		}
		for j := range next.Entities[i].Attributes {
			if next.Entities[i].Attributes[j].Name == "customer_id" {
				next.Entities[i].Attributes[j].Type = "string"
				break
			}
		}
		break
	}
	report, err := CompileEvolution(base, next)
	if err == nil {
		t.Fatal("expected incompatible evolution to fail")
	}
	if len(report.Stages) != 8 {
		t.Fatalf("stages = %+v", report.Stages)
	}
	found := false
	for _, stage := range report.Stages {
		if stage.Name == "compatibility_analysis" {
			found = true
			if stage.Status != "failed" {
				t.Fatalf("compatibility stage = %+v", stage)
			}
		}
	}
	if !found {
		t.Fatal("missing compatibility stage")
	}
}

func TestCompileRejectsUnknownAttributeType(t *testing.T) {
	pkg := loadPack(t, "../../domainpacks/sales_order.json")
	pkg.Entities[0].Attributes[0].Type = "mystery"
	report, err := CompileDetailed(pkg)
	if err == nil {
		t.Fatal("expected unknown type to fail")
	}
	found := false
	for _, stage := range report.Stages {
		if stage.Name == "type_checking" && stage.Status == "failed" {
			found = true
		}
	}
	if !found {
		t.Fatalf("type stage = %+v", report.Stages)
	}
}

func TestEOMValidationRejectsDanglingReference(t *testing.T) {
	pkg := loadPack(t, "../../domainpacks/clinic_pilot.json")
	if pkg.EOM == nil {
		t.Fatal("clinic pack must carry EOM")
	}
	pkg.EOM.StrategyModel[0].Refs = append(pkg.EOM.StrategyModel[0].Refs, "entity:MissingEntity")
	if err := pkg.Validate(); err == nil {
		t.Fatal("expected dangling EOM reference to fail")
	}
}

func TestSignAndVerifyArtifact(t *testing.T) {
	pkg := loadPack(t, "../../domainpacks/clinic_pilot.json")
	signer := HMACSigner{KeyID: "local-p4a", Secret: []byte("p4a-test-secret")}
	artifact, err := SignArtifact(pkg, signer)
	if err != nil {
		t.Fatal(err)
	}
	if artifact.Signature == nil || artifact.Signature.KeyID != "local-p4a" {
		t.Fatalf("artifact signature = %+v", artifact.Signature)
	}
	if err := VerifyArtifact(pkg, *artifact, signer); err != nil {
		t.Fatal(err)
	}
	pkg.Version = "9.9.9"
	if err := VerifyArtifact(pkg, *artifact, signer); err == nil {
		t.Fatal("tampered package must fail verification")
	}
}

func TestCheckCompatibilityBlocksRemovalAndTypeChange(t *testing.T) {
	base := loadPack(t, "../../domainpacks/sales_order.json")
	if got := CheckCompatibility(base, clonePack(t, base)); !got.Compatible || len(got.Breaking) != 0 {
		t.Fatalf("identical package should be compatible: %+v", got)
	}

	removed := clonePack(t, base)
	removed.Entities = removed.Entities[:len(removed.Entities)-1]
	got := CheckCompatibility(base, removed)
	if got.Compatible || !contains(got.Breaking, "SalesOrder") {
		t.Fatalf("entity removal should break: %+v", got)
	}

	changed := clonePack(t, base)
	for i := range changed.Entities {
		if changed.Entities[i].Name != "SalesOrder" {
			continue
		}
		for j := range changed.Entities[i].Attributes {
			if changed.Entities[i].Attributes[j].Name == "amount" {
				changed.Entities[i].Attributes[j].Type = "money"
			}
		}
	}
	got = CheckCompatibility(base, changed)
	if got.Compatible || !contains(got.Breaking, "SalesOrder") || !contains(got.Breaking, "amount") {
		t.Fatalf("field type change should break: %+v", got)
	}
}

func TestDiffPackagesReportsFieldLevelChanges(t *testing.T) {
	base := loadPack(t, "../../domainpacks/sales_order.json")
	next := clonePack(t, base)
	next.Version = "1.1.0"
	for i := range next.Entities {
		if next.Entities[i].Name != "SalesOrder" {
			continue
		}
		next.Entities[i].Attributes = append(next.Entities[i].Attributes, kernel.Attribute{Name: "priority", Type: "string"})
		for j := range next.Entities[i].Attributes {
			if next.Entities[i].Attributes[j].Name == "amount" {
				next.Entities[i].Attributes[j].Required = false
			}
		}
	}
	diff := DiffPackages(base, next)
	if diff.Base != "1.0.0" || diff.Next != "1.1.0" || len(diff.Changes) == 0 {
		t.Fatalf("diff = %+v", diff)
	}
	var fieldChanges int
	for _, change := range diff.Changes {
		if change.Kind != "entity_field" {
			continue
		}
		fieldChanges++
		if !strings.HasPrefix(change.Name, "SalesOrder.") {
			t.Fatalf("field change name = %+v", change)
		}
	}
	if fieldChanges < 2 {
		t.Fatalf("expected add + optional change, got %d: %+v", fieldChanges, diff.Changes)
	}
}

func contains(items []string, want string) bool {
	for _, item := range items {
		if strings.Contains(item, want) {
			return true
		}
	}
	return false
}
