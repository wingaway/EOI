package verify

import (
	"fmt"

	"eoi/internal/kernel"
	"eoi/internal/model"
)

// ProvenChange is the release-grade evidence bundle for a model change set.
// A change set is not publishable just because it compiles: the resulting
// package must also pass the executable proof and the evolution compiler.
type ProvenChange struct {
	ChangeSetID string                 `json:"change_set_id"`
	BaseID      string                 `json:"base_id"`
	BaseVersion string                 `json:"base_version"`
	BaseDigest  string                 `json:"base_digest"`
	NextID      string                 `json:"next_id"`
	NextVersion string                 `json:"next_version"`
	NextDigest  string                 `json:"next_digest"`
	OK          bool                   `json:"ok"`
	Result      *model.ChangeSetResult `json:"result,omitempty"`
	Evolution   *model.Compilation     `json:"evolution,omitempty"`
	Proof       ProofReport            `json:"proof"`
}

// ProveChange applies a change set to a base package, proves the next package
// with the supplied script, checks evolution compatibility, and binds the proof
// digest to the compiled next package. Callers must treat an error as a hard
// release gate: a compiled but unproven or incompatible change is not a model.
func ProveChange(base kernel.Package, changes model.ChangeSet, script *Script, strict bool, waived []string) (ProvenChange, error) {
	out := ProvenChange{ChangeSetID: changes.ID, BaseID: base.ID, BaseVersion: base.Version}
	baseReport, err := model.Compile(base)
	if err != nil {
		return out, fmt.Errorf("base package does not compile: %w", err)
	}
	out.BaseDigest = baseReport.Digest

	next, err := model.ApplyToPackage(base, changes)
	if err != nil {
		return out, fmt.Errorf("apply change set %s: %w", changes.ID, err)
	}
	out.NextID = next.ID
	out.NextVersion = next.Version

	result, changeErr := model.ApplyChangeSet(base, changes)
	if changeErr == nil {
		out.Result = &result
		if result.Compilation != nil {
			out.NextDigest = result.Compilation.Digest
		}
	}

	proof := Prove(next, script, strict, waived)
	out.Proof = proof
	evolution, evolutionErr := model.CompileEvolution(base, next)
	out.Evolution = evolution
	if changeErr != nil {
		return out, changeErr
	}
	if evolutionErr != nil {
		return out, fmt.Errorf("change set %s is not evolution-compatible: %w", changes.ID, evolutionErr)
	}
	if evolution != nil && evolution.Digest != "" {
		if out.NextDigest == "" {
			out.NextDigest = evolution.Digest
		} else if out.NextDigest != evolution.Digest {
			return out, fmt.Errorf("change set %s produced divergent digests: %s != %s", changes.ID, out.NextDigest, evolution.Digest)
		}
	}
	if result.Compilation == nil {
		return out, fmt.Errorf("change set %s has no compilation report", changes.ID)
	}
	if bindingErr := RequireProof(proof, next, result.Compilation.Digest); bindingErr != nil {
		return out, bindingErr
	}
	out.OK = true
	return out, nil
}

// RequireProof is the reusable proof-binding gate. It rejects a proof that is
// not strict, failed, refers to another package or version, or was produced for
// different package content. The digest check is what prevents a valid proof
// from being replayed for a different release.
func RequireProof(report ProofReport, pkg kernel.Package, compiledDigest string) error {
	if !report.Strict {
		return fmt.Errorf("proof for %s is not strict", pkg.ID)
	}
	if !report.OK {
		return fmt.Errorf("proof for %s did not pass", pkg.ID)
	}
	if report.PackageID != pkg.ID {
		return fmt.Errorf("proof package id %q does not match %q", report.PackageID, pkg.ID)
	}
	if report.Version != pkg.Version {
		return fmt.Errorf("proof version %q does not match %q", report.Version, pkg.Version)
	}
	if compiledDigest == "" {
		return fmt.Errorf("proof for %s has no compiled digest to bind to", pkg.ID)
	}
	if report.Digest != compiledDigest {
		return fmt.Errorf("proof digest %q does not match compiled digest %q", report.Digest, compiledDigest)
	}
	for _, invariant := range report.Invariants {
		if invariant.Status == Waived {
			return fmt.Errorf("proof for %s waives %s; a release proof cannot waive an invariant", pkg.ID, invariant.ID)
		}
	}
	return nil
}
