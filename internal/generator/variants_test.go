package generator

import (
	"testing"

	"eoi/internal/kernel"
	"eoi/internal/model"
)

func modelCompile(pkg kernel.Package) (*model.Compiled, error) {
	return model.Compile(pkg)
}

func TestTopologiesProduceExpectedRelations(t *testing.T) {
	cases := map[string]int{"chain": 2, "ring": 3, "star": 2, "mesh": 3}
	for topology, want := range cases {
		pkg, err := Generate(Options{Seed: 1, Entities: 3, Topology: topology})
		if err != nil {
			t.Fatalf("%s: %v", topology, err)
		}
		if len(pkg.Relations) != want {
			t.Fatalf("%s relations = %d, want %d", topology, len(pkg.Relations), want)
		}
	}
}

func TestGuardedStateProfileAddsSuspendAndResume(t *testing.T) {
	pkg, err := Generate(Options{Seed: 1, Entities: 2, StateProfile: "guarded"})
	if err != nil {
		t.Fatal(err)
	}
	if got := len(pkg.Entities[0].States); got != 4 {
		t.Fatalf("states = %d, want 4", got)
	}
	if got := len(pkg.Commands); got != 8 {
		t.Fatalf("commands = %d, want 8", got)
	}
	if _, err := modelCompile(pkg); err != nil {
		t.Fatalf("guarded package does not compile: %v", err)
	}
}

func TestGenerateSpace(t *testing.T) {
	packages, err := GenerateSpace(Options{Entities: 2, IncludeData: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(packages) != len(Variants()) {
		t.Fatalf("packages = %d, variants = %d", len(packages), len(Variants()))
	}
}

func TestSemanticMutationsCompile(t *testing.T) {
	pkg, err := Generate(DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	mutants := SemanticMutations(pkg)
	if len(mutants) == 0 {
		t.Fatal("expected semantic mutants")
	}
	for _, mutant := range mutants {
		if _, err := modelCompile(mutant.Package); err != nil {
			t.Fatalf("%s does not compile: %v", mutant.Name, err)
		}
	}
}

func TestMinimizePreservesCompilationAndReduces(t *testing.T) {
	pkg, err := Generate(Options{Seed: 2, Entities: 2, IncludeData: true})
	if err != nil {
		t.Fatal(err)
	}
	minimal, err := Minimize(pkg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := modelCompile(minimal); err != nil {
		t.Fatalf("minimal package does not compile: %v", err)
	}
	if len(minimal.DataContracts) != 0 || len(minimal.Agents) != 0 || len(minimal.Policies) != 0 {
		t.Fatalf("minimizer kept optional declarations: %+v", minimal)
	}
}
