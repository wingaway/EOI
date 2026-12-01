package generator

import (
	"encoding/json"
	"fmt"

	"eoi/internal/kernel"
	"eoi/internal/model"
)

// Variant is one point in the reproducible model space. The space is a product
// of topology, lifecycle profile and seed, not a list of industry templates.
type Variant struct {
	Topology     string `json:"topology"`
	StateProfile string `json:"state_profile"`
	Seed         int64  `json:"seed"`
}

// Variants returns the default model-space slice.
func Variants() []Variant {
	var out []Variant
	for _, topology := range []string{"chain", "ring", "star", "mesh"} {
		for _, profile := range []string{"simple", "guarded"} {
			for seed := int64(1); seed <= 3; seed++ {
				out = append(out, Variant{Topology: topology, StateProfile: profile, Seed: seed})
			}
		}
	}
	return out
}

// GenerateSpace materializes every variant, failing on the first invalid one.
func GenerateSpace(base Options) ([]kernel.Package, error) {
	variants := Variants()
	out := make([]kernel.Package, 0, len(variants))
	for _, variant := range variants {
		opts := base
		opts.Topology = variant.Topology
		opts.StateProfile = variant.StateProfile
		opts.Seed = variant.Seed
		pkg, err := Generate(opts)
		if err != nil {
			return nil, fmt.Errorf("variant %+v: %w", variant, err)
		}
		out = append(out, pkg)
	}
	return out, nil
}

type Mutant struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Package     kernel.Package `json:"package"`
}

// SemanticMutations returns compiler-valid packages whose meaning is weaker
// than the source. They are counterexamples for proof scripts: a model that
// still compiles after losing evidence, a precondition or a rule must not be
// mistaken for an equivalent model.
func SemanticMutations(pkg kernel.Package) []Mutant {
	var out []Mutant
	for i, rule := range pkg.Rules {
		if rule.Effect != "require" && rule.Effect != "allow" {
			continue
		}
		next := clonePackage(pkg)
		next.Rules[i].Expression = "true"
		next.Rules[i].Message = "weakened by semantic mutation"
		if compiles(next) {
			out = append(out, Mutant{Name: "weaken_rule", Description: "replace a require/allow rule with true", Package: next})
			break
		}
	}
	for i, event := range pkg.Events {
		if !event.EvidenceRequired {
			continue
		}
		next := clonePackage(pkg)
		next.Events[i].EvidenceRequired = false
		if compiles(next) {
			out = append(out, Mutant{Name: "drop_evidence", Description: "remove an evidence requirement", Package: next})
			break
		}
	}
	for i, command := range pkg.Commands {
		if len(command.Preconditions) == 0 {
			continue
		}
		next := clonePackage(pkg)
		next.Commands[i].Preconditions = nil
		if compiles(next) {
			out = append(out, Mutant{Name: "drop_precondition", Description: "remove command preconditions", Package: next})
			break
		}
	}
	for i := range pkg.Events {
		next := clonePackage(pkg)
		next.Events = append(next.Events[:i], next.Events[i+1:]...)
		if compiles(next) {
			out = append(out, Mutant{Name: "drop_event", Description: "remove an event contract", Package: next})
			break
		}
	}
	return out
}

// Minimize removes optional declarations while preserving compilation. It is
// a deterministic, delta-debugging-shaped reduction, not a semantic minimizer:
// the result is the smallest package that still compiles, not the smallest
// package with identical behavior.
func Minimize(pkg kernel.Package) (kernel.Package, error) {
	if !compiles(pkg) {
		return kernel.Package{}, fmt.Errorf("generator: cannot minimize an invalid package")
	}
	out := clonePackage(pkg)
	steps := []struct {
		name string
		drop func(*kernel.Package)
	}{
		{"data_contracts", func(p *kernel.Package) { p.DataContracts = nil }},
		{"agents", func(p *kernel.Package) { p.Agents = nil }},
		{"policies", func(p *kernel.Package) { p.Policies = nil }},
		{"orchestrations", func(p *kernel.Package) { p.Orchestrations = nil }},
		{"activities", func(p *kernel.Package) { p.Activities = nil }},
		{"relations", func(p *kernel.Package) { p.Relations = nil }},
		{"rules", func(p *kernel.Package) { p.Rules = nil }},
		{"goals", func(p *kernel.Package) { p.Goals = nil }},
		{"metrics", func(p *kernel.Package) { p.Metrics = nil }},
	}
	for _, step := range steps {
		candidate := clonePackage(out)
		step.drop(&candidate)
		if compiles(candidate) {
			out = candidate
		}
	}
	for i := range out.Entities {
		for {
			removed := false
			for _, attr := range out.Entities[i].Attributes {
				if attr.Required {
					continue
				}
				candidate := clonePackage(out)
				candidate.Entities[i].Attributes = removeAttribute(candidate.Entities[i].Attributes, attr.Name)
				if compiles(candidate) {
					out = candidate
					removed = true
					break
				}
			}
			if !removed {
				break
			}
		}
	}
	return out, nil
}

func removeAttribute(attrs []kernel.Attribute, name string) []kernel.Attribute {
	out := make([]kernel.Attribute, 0, len(attrs))
	for _, attr := range attrs {
		if attr.Name != name {
			out = append(out, attr)
		}
	}
	return out
}

func compiles(pkg kernel.Package) bool {
	_, err := model.Compile(pkg)
	return err == nil
}

func clonePackage(pkg kernel.Package) kernel.Package {
	raw, err := json.Marshal(pkg)
	if err != nil {
		return pkg
	}
	var out kernel.Package
	if err := json.Unmarshal(raw, &out); err != nil {
		return pkg
	}
	return out
}
