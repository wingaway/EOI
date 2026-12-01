package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"eoi/internal/model"
	"eoi/internal/verify"
)

func runVerify(args []string) error {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	pack := fs.String("pack", "", "model package to verify; a directory verifies every *.json")
	all := fs.Bool("all", false, "verify domainpacks/*.json and spec/self-model.json")
	base := fs.String("base", "", "optional base package for evolution compatibility")
	asJSON := fs.Bool("json", false, "emit JSON reports")
	if err := fs.Parse(args); err != nil {
		return err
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

	reports := make([]verify.Report, 0, len(paths))
	failed := 0
	for _, path := range paths {
		report, err := verify.CheckFile(path)
		reports = append(reports, report)
		if err != nil && len(report.Findings) == 0 {
			reports[len(reports)-1].Findings = append(reports[len(reports)-1].Findings, verify.Finding{
				Code: "verify.failed", Severity: verify.Error, Message: err.Error(),
			})
		}
		if *base != "" {
			basePkg, baseErr := model.Load(*base)
			nextPkg, nextErr := model.Load(path)
			if baseErr != nil {
				reports[len(reports)-1].Findings = append(reports[len(reports)-1].Findings, verify.Finding{
					Code: "base.load_failed", Severity: verify.Error, Message: baseErr.Error(),
				})
			} else if nextErr == nil {
				if _, compileErr := model.CompileEvolution(basePkg.Package, nextPkg.Package); compileErr != nil {
					reports[len(reports)-1].Findings = append(reports[len(reports)-1].Findings, verify.Finding{
						Code: "evolution.rejected", Severity: verify.Error, Message: compileErr.Error(),
					})
				}
			}
			reports[len(reports)-1].OK = reportOK(reports[len(reports)-1])
		}
		if !reports[len(reports)-1].OK {
			failed++
		}
	}
	if *asJSON {
		raw, _ := json.MarshalIndent(reports, "", "  ")
		fmt.Println(string(raw))
	} else {
		for _, report := range reports {
			status := "ok"
			if !report.OK {
				status = "FAILED"
			}
			fmt.Printf("%s %s %s %s\n", status, report.PackageID, report.Version, shortDigest(report.Digest))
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

func reportOK(report verify.Report) bool {
	for _, finding := range report.Findings {
		if finding.Severity == verify.Error {
			return false
		}
	}
	return true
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
