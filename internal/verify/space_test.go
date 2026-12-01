package verify

import (
	"testing"

	"eoi/internal/generator"
	"eoi/internal/kernel"
)

func generatedLifecycleScript() *Script {
	return &Script{
		Description: "generic generated-model lifecycle",
		Steps: []Step{
			{
				Op: "create", Entity: "Entity0", ID: "e0",
				Attributes: map[string]any{"name": "n", "amount": 10},
				Expect:     &Expectation{State: "draft"},
			},
			{
				Op: "execute", Entity: "Entity0", ID: "e0", Command: "ActivateEntity0",
				Expect: &Expectation{State: "active"},
			},
			{
				Op: "execute", Entity: "Entity0", ID: "e0", Command: "CloseEntity0",
				Expect: &Expectation{State: "closed"},
			},
		},
	}
}

func TestAllTwentyFourModelSpaceVariantsPassStrictProof(t *testing.T) {
	pkgs, err := generator.GenerateSpace(generator.Options{Seed: 1, Entities: 2, IncludeData: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(pkgs) != 24 {
		t.Fatalf("model space = %d, want 24", len(pkgs))
	}
	for i, pkg := range pkgs {
		report := Prove(pkg, generatedLifecycleScript(), true, nil)
		if !report.OK {
			t.Fatalf("variant %d (%s/%s/%d) failed strict proof: %+v", i,
				generator.Variants()[i].Topology, generator.Variants()[i].StateProfile,
				generator.Variants()[i].Seed, report.Invariants)
		}
	}
}

func mutationFixture(t *testing.T) kernel.Package {
	t.Helper()
	pkg, err := generator.Generate(generator.Options{Seed: 1, Entities: 1, Topology: "chain", StateProfile: "simple"})
	if err != nil {
		t.Fatal(err)
	}
	return pkg
}

func mutantNamed(mutants []generator.Mutant, name string) (generator.Mutant, bool) {
	for _, mutant := range mutants {
		if mutant.Name == name {
			return mutant, true
		}
	}
	return generator.Mutant{}, false
}

func TestSemanticMutantsAreRejectedByBaseProof(t *testing.T) {
	cases := []struct {
		name  string
		apply func(*kernel.Package)
		steps []Step
		want  string
	}{
		{
			name: "weaken_rule",
			apply: func(pkg *kernel.Package) {
				pkg.Rules[0].Expression = "self.amount >= 100"
			},
			steps: []Step{
				{Op: "create", Entity: "Entity0", ID: "e", Attributes: map[string]any{"name": "n", "amount": 50}},
				{Op: "execute", Entity: "Entity0", ID: "e", Command: "ActivateEntity0", Expect: &Expectation{Error: "rule"}},
			},
			want: "rule",
		},
		{
			name: "drop_precondition",
			apply: func(pkg *kernel.Package) {
				pkg.Rules[0].Expression = "self.amount > -1000"
			},
			steps: []Step{
				{Op: "create", Entity: "Entity0", ID: "e", Attributes: map[string]any{"name": "n", "amount": -50}},
				{Op: "execute", Entity: "Entity0", ID: "e", Command: "ActivateEntity0", Expect: &Expectation{Error: "rule"}},
			},
			want: "rule",
		},
		{
			name: "drop_event",
			apply: func(pkg *kernel.Package) {
				pkg.Events[0].RequiredFields = []string{"note"}
			},
			steps: []Step{
				{Op: "create", Entity: "Entity0", ID: "e", Attributes: map[string]any{"name": "n", "amount": 10}},
				{Op: "execute", Entity: "Entity0", ID: "e", Command: "ActivateEntity0", Expect: &Expectation{Error: "contract"}},
			},
			want: "contract",
		},
		{
			name: "drop_evidence",
			apply: func(pkg *kernel.Package) {
				pkg.Events[0].EvidenceRequired = true
			},
			steps: []Step{
				{Op: "create", Entity: "Entity0", ID: "e", Attributes: map[string]any{"name": "n", "amount": 10}},
				{Op: "execute", Entity: "Entity0", ID: "e", Command: "ActivateEntity0", Expect: &Expectation{Error: "contract"}},
			},
			want: "contract",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			base := mutationFixture(t)
			tc.apply(&base)
			script := &Script{Steps: tc.steps}
			baseReport := Prove(base, script, true, nil)
			if !baseReport.OK {
				t.Fatalf("base fixture must pass its own script: %+v", baseReport.Invariants)
			}
			mutant, ok := mutantNamed(generator.SemanticMutations(base), tc.name)
			if !ok {
				t.Fatalf("mutation %s was not generated", tc.name)
			}
			mutantReport := Prove(mutant.Package, script, true, nil)
			if mutantReport.OK {
				t.Fatalf("mutant %s passed the proof that rejects its base (%s)", tc.name, tc.want)
			}
		})
	}
}
