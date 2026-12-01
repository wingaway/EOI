package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"eoi/internal/model"
	"eoi/internal/verify"
)

func runVerify(args []string) error {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	pack := fs.String("pack", "", "model package to verify; a directory verifies every *.json")
	all := fs.Bool("all", false, "verify domainpacks/*.json and spec/self-model.json")
	base := fs.String("base", "", "optional base package for evolution compatibility")
	scriptPath := fs.String("script", "", "optional model script executed against both interpreters")
	strict := fs.Bool("strict", false, "treat warnings and unchecked invariants as failures")
	witnessPath := fs.String("witness", "", "write the proof report and step witnesses to this JSON file")
	waive := fs.String("waive", "", "comma-separated invariant IDs to waive")
	list := fs.Bool("list-invariants", false, "print the invariant catalog and exit")
	asJSON := fs.Bool("json", false, "emit JSON reports")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *list {
		for _, spec := range verify.Catalog() {
			fmt.Printf("%-28s %-7s %s\n", spec.ID, spec.Severity, spec.Title)
		}
		return nil
	}

	paths := []string{}
	if *pack != "" {
		info, err := os.Stat(*pack)
		if err != nil {
			paths = append(paths, *pack)
		} else if info.IsDir() {
			matches, err := filepath.Glob(filepath.Join(*pack, "*.json"))
			if err != nil {
				return err
			}
			paths = append(paths, matches...)
		} else {
			paths = append(paths, *pack)
		}
	}
	if *all {
		packs, err := filepath.Glob(filepath.Join("domainpacks", "*.json"))
		if err != nil {
			return err
		}
		paths = append(paths, packs...)
		paths = append(paths, filepath.Join("spec", "self-model.json"))
	}
	if len(paths) == 0 {
		return fmt.Errorf("verify requires -pack or -all")
	}
	sort.Strings(paths)
	paths = uniquePaths(paths)

	var explicitScript *verify.Script
	if *scriptPath != "" {
		loaded, err := verify.LoadScript(*scriptPath)
		if err != nil {
			return err
		}
		explicitScript = loaded
	}
	waived := splitList(*waive)

	reports := make([]verify.ProofReport, 0, len(paths))
	failed := 0
	for _, path := range paths {
		script := explicitScript
		if script == nil {
			loaded, err := verify.LoadDefaultScript(path)
			if err != nil {
				return err
			}
			script = loaded
		}
		report, err := verify.ProveFile(path, script, *strict, waived)
		if err != nil && len(report.Findings) == 0 {
			report.AddFinding("verify.failed", verify.Error, err.Error())
		}
		if *base != "" {
			basePkg, baseErr := model.Load(*base)
			nextPkg, nextErr := model.Load(path)
			if baseErr != nil {
				report.AddFinding("base.load_failed", verify.Error, baseErr.Error())
			} else if nextErr == nil {
				if _, compileErr := model.CompileEvolution(basePkg.Package, nextPkg.Package); compileErr != nil {
					report.AddFinding("evolution.rejected", verify.Error, compileErr.Error())
				}
			}
		}
		reports = append(reports, report)
		if !report.OK {
			failed++
		}
	}

	if *witnessPath != "" {
		raw, err := json.MarshalIndent(reports, "", "  ")
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(*witnessPath), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(*witnessPath, append(raw, '\n'), 0o644); err != nil {
			return err
		}
	}
	if *asJSON {
		raw, err := json.MarshalIndent(reports, "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(raw))
	} else {
		for _, report := range reports {
			status := "ok"
			if !report.OK {
				status = "FAILED"
			}
			fmt.Printf("%s %s %s %s\n", status, report.PackageID, report.Version, shortDigest(report.Digest))
			for _, invariant := range report.Invariants {
				fmt.Printf("  %-10s %-28s %s\n", invariant.Status, invariant.ID, invariant.Message)
			}
			for _, witness := range report.Witnesses {
				mark := "match"
				if !witness.Match {
					mark = "DIVERGED"
				}
				fmt.Printf("  witness %d %-7s %-12s %-16s ref=%s runtime=%s state=%s %s\n",
					witness.Step, witness.Op, witness.Entity, witness.Command,
					witness.Reference, witness.Runtime, witness.State, mark)
			}
			for _, finding := range report.Findings {
				fmt.Printf("  %-7s %-32s %s\n", finding.Severity, finding.Code, finding.Message)
			}
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d package(s) failed verification", failed)
	}
	return nil
}

func splitList(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func shortDigest(digest string) string {
	if len(digest) > 12 {
		return digest[:12]
	}
	return digest
}

func uniquePaths(paths []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(paths))
	for _, path := range paths {
		if seen[path] {
			continue
		}
		seen[path] = true
		out = append(out, path)
	}
	return out
}
