package model

import (
	"path/filepath"
	"testing"
)

func TestAllDomainPacksHaveEightCompilerStages(t *testing.T) {
	paths, err := filepath.Glob("../../domainpacks/*.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) < 4 {
		t.Fatalf("expected at least four domain packs, got %d", len(paths))
	}
	want := []string{"parsing", "type_checking", "semantic_validation", "dependency_analysis", "policy_validation", "compatibility_analysis", "test_generation", "packaging"}
	for _, path := range paths {
		c, err := Load(path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		report, err := CompileDetailed(c.Package)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if len(report.Stages) != len(want) {
			t.Fatalf("%s: %d stages", path, len(report.Stages))
		}
		for i, name := range want {
			if report.Stages[i].Name != name {
				t.Fatalf("%s: stage %d = %s, want %s", path, i, report.Stages[i].Name, name)
			}
			if report.Stages[i].Status == "failed" {
				t.Fatalf("%s: stage %s failed: %s", path, name, report.Stages[i].Detail)
			}
		}
		if report.Artifact.SHA256 == "" || !report.Artifact.Immutable {
			t.Fatalf("%s: incomplete artifact %+v", path, report.Artifact)
		}
	}
}
