package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"eoi/internal/model"
	"eoi/internal/verify"
)

func runEvolve(args []string) error {
	fs := flag.NewFlagSet("evolve", flag.ContinueOnError)
	packPath := fs.String("pack", "", "base model package")
	changePath := fs.String("changeset", "", "JSON change set")
	scriptPath := fs.String("script", "", "proof script; defaults to the package's conventional script")
	strict := fs.Bool("strict", true, "require a strict proof before the change is publishable")
	waive := fs.String("waive", "", "comma-separated invariant IDs to waive")
	outPath := fs.String("out", "", "write the proven-change evidence bundle to this JSON file")
	asJSON := fs.Bool("json", false, "emit the evidence bundle as JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *packPath == "" || *changePath == "" {
		return fmt.Errorf("evolve requires -pack and -changeset")
	}

	base, err := model.Load(*packPath)
	if err != nil {
		return err
	}
	rawChanges, err := os.ReadFile(*changePath)
	if err != nil {
		return err
	}
	var changes model.ChangeSet
	if err := json.Unmarshal(rawChanges, &changes); err != nil {
		return fmt.Errorf("decode change set %s: %w", *changePath, err)
	}

	var script *verify.Script
	if *scriptPath != "" {
		script, err = verify.LoadScript(*scriptPath)
	} else {
		script, err = verify.LoadDefaultScript(*packPath)
	}
	if err != nil {
		return err
	}

	bundle, proveErr := verify.ProveChange(base.Package, changes, script, *strict, splitList(*waive))
	encoded, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		return err
	}
	if *outPath != "" {
		if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(*outPath, append(encoded, '\n'), 0o644); err != nil {
			return err
		}
	}
	if *asJSON {
		fmt.Println(string(encoded))
	} else {
		status := "ok"
		if !bundle.OK {
			status = "REJECTED"
		}
		fmt.Printf("%s change=%s %s %s -> %s %s digest=%s\n",
			status, bundle.ChangeSetID, bundle.BaseID, bundle.BaseVersion,
			bundle.NextVersion, bundle.NextID, shortDigest(bundle.NextDigest))
		for _, invariant := range bundle.Proof.Invariants {
			fmt.Printf("  %-10s %-28s %s\n", invariant.Status, invariant.ID, invariant.Message)
		}
		for _, finding := range bundle.Proof.Findings {
			fmt.Printf("  %-7s %-32s %s\n", finding.Severity, finding.Code, finding.Message)
		}
	}
	if proveErr != nil {
		return proveErr
	}
	return nil
}
