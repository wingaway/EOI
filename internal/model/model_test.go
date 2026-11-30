package model

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"eoi/internal/kernel"
)

func TestDomainPacksCompile(t *testing.T) {
	paths, err := filepath.Glob("../../domainpacks/*.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 6 {
		t.Fatalf("expected 6 domain packs, got %d", len(paths))
	}
	for _, path := range paths {
		c, err := Load(path)
		if err != nil {
			t.Fatalf("load %s: %v", path, err)
		}
		if c.Digest == "" {
			t.Fatalf("%s produced empty digest", path)
		}
	}
}

func TestCompilationIsDeterministic(t *testing.T) {
	path := "../../domainpacks/sales_order.json"
	a, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if a.Digest != b.Digest {
		t.Fatalf("digest changed: %s != %s", a.Digest, b.Digest)
	}
}

func TestInvalidPackageFailsCompilation(t *testing.T) {
	path := t.TempDir() + "/bad.json"
	if err := os.WriteFile(path, []byte(`{"id":"bad","version":"1.0.0","entities":[{"name":"X","states":["a"],"initial":"a"},{"name":"X","states":["b"],"initial":"b"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("expected duplicate entity to fail")
	}
}

func TestDiffAndImpact(t *testing.T) {
	base, err := Load("../../domainpacks/sales_order.json")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(base.Package)
	if err != nil {
		t.Fatal(err)
	}
	var nextPkg kernel.Package
	if err := json.Unmarshal(raw, &nextPkg); err != nil {
		t.Fatal(err)
	}
	nextPkg.Version = "1.1.0"
	nextPkg.Commands[0].From = []string{"draft", "confirmed"}
	nextPkg.Goals[0].Target = 120000
	next, err := Compile(nextPkg)
	if err != nil {
		t.Fatal(err)
	}
	d := DiffPackages(base.Package, next.Package)
	foundCommand := false
	for _, c := range d.Changes {
		if c.Kind == "command" && c.Name == "ConfirmOrder" && c.Change == "changed" {
			foundCommand = true
		}
	}
	if !foundCommand {
		t.Fatalf("diff did not report changed command: %+v", d.Changes)
	}
	foundGoal := false
	for _, c := range d.Changes {
		if c.Kind == "goal" && c.Name == "grow_revenue" && c.Change == "changed" {
			foundGoal = true
		}
	}
	if !foundGoal {
		t.Fatalf("diff did not report changed goal: %+v", d.Changes)
	}
	imp := ImpactOf(base.Package, next.Package, d)
	foundWorkspace := false
	for _, w := range imp.Workspaces {
		if w == "sales_workspace" {
			foundWorkspace = true
		}
	}
	if !foundWorkspace {
		t.Fatalf("impact did not include sales workspace: %+v", imp)
	}
}
