package generator

import (
	"strings"
	"testing"

	"eoi/internal/model"
)

func TestGenerateProducesCompilableModels(t *testing.T) {
	for _, entities := range []int{1, 2, 3, 5, 8} {
		for seed := int64(1); seed <= 5; seed++ {
			pkg, err := Generate(Options{Seed: seed, Entities: entities, IncludeData: true})
			if err != nil {
				t.Fatalf("entities=%d seed=%d generate: %v", entities, seed, err)
			}
			report, err := model.CompileDetailed(pkg)
			if err != nil {
				t.Fatalf("entities=%d seed=%d compile: %v (stages=%+v)", entities, seed, err, report.Stages)
			}
			coverage := Cover(pkg)
			if coverage.Entities != entities || coverage.Commands < entities*2 {
				t.Fatalf("unexpected coverage: %+v", coverage)
			}
			if coverage.Rules == 0 || coverage.Events == 0 || coverage.Workspaces == 0 || coverage.Sections == 0 {
				t.Fatalf("generator did not cover rules/events/workspaces: %+v", coverage)
			}
		}
	}
}

func TestSeedChangesWorkspaceKind(t *testing.T) {
	first, err := Generate(Options{Seed: 1, Entities: 1})
	if err != nil {
		t.Fatal(err)
	}
	second, err := Generate(Options{Seed: 2, Entities: 1})
	if err != nil {
		t.Fatal(err)
	}
	if first.Workspaces[0].Kind == second.Workspaces[0].Kind {
		t.Fatalf("seed did not change workspace kind: %s", first.Workspaces[0].Kind)
	}
}

func TestInvalidMutationsAreRejected(t *testing.T) {
	base, err := Generate(DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	for _, mutation := range InvalidMutations {
		mutated, err := Mutate(base, mutation)
		if err != nil {
			t.Fatalf("%s mutate: %v", mutation, err)
		}
		if _, err := model.Compile(mutated); err == nil {
			t.Fatalf("%s: compiler accepted an invalid model", mutation)
		}
	}
}

func TestAdditiveMutationIsAccepted(t *testing.T) {
	base, err := Generate(DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	next, err := AddOptionalAttribute(base, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := model.Compile(next); err != nil {
		t.Fatalf("additive mutation rejected: %v", err)
	}
	if len(next.Entities[0].Attributes) != len(base.Entities[0].Attributes)+1 {
		t.Fatal("attribute was not added")
	}
}

func TestGeneratedModelHasNoIndustryVocabulary(t *testing.T) {
	pkg, err := Generate(DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	raw := strings.ToLower(pkg.Description)
	for _, term := range []string{"clinic", "patient", "sales", "order", "retail", "manufactur"} {
		if strings.Contains(raw, term) {
			t.Fatalf("generated description contains industry term %q: %s", term, pkg.Description)
		}
	}
}
