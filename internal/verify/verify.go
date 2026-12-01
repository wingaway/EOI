// Package verify turns EOI's philosophical invariants into machine-checkable
// findings. It is intentionally conservative: errors block a package, warnings
// identify model incompleteness without rejecting a valid package.
package verify

import (
	"fmt"
	"sort"

	"eoi/internal/kernel"
	"eoi/internal/model"
)

type Severity string

const (
	Error   Severity = "error"
	Warning Severity = "warning"
)

type Finding struct {
	Code     string   `json:"code"`
	Severity Severity `json:"severity"`
	Message  string   `json:"message"`
}

type Report struct {
	PackageID string    `json:"package_id"`
	Version   string    `json:"version"`
	Digest    string    `json:"digest,omitempty"`
	Findings  []Finding `json:"findings"`
	OK        bool      `json:"ok"`
}

func (r *Report) add(code string, severity Severity, format string, args ...any) {
	r.Findings = append(r.Findings, Finding{Code: code, Severity: severity, Message: fmt.Sprintf(format, args...)})
}

// Check compiles a package and then checks invariants that the compiler does
// not own: command authority, capability binding, event evidence, goal metrics,
// workspace coverage and action-permission consistency.
func Check(pkg kernel.Package) Report {
	report := Report{PackageID: pkg.ID, Version: pkg.Version}
	compiled, err := model.Compile(pkg)
	if err != nil {
		report.add("compile.failed", Error, "%v", err)
		report.OK = false
		return report
	}
	report.Digest = compiled.Digest

	metrics := map[string]bool{}
	for _, m := range pkg.Metrics {
		metrics[m.ID] = true
	}
	for _, g := range pkg.Goals {
		if g.Metric == "" {
			report.add("goal.metric_missing", Warning, "goal %s has no metric", g.ID)
		} else if !metrics[g.Metric] {
			report.add("goal.metric_unknown", Warning, "goal %s references metric %s not declared in this package", g.ID, g.Metric)
		}
		if g.Owner == "" {
			report.add("goal.owner_missing", Warning, "goal %s has no accountable owner", g.ID)
		}
	}

	events := map[string]bool{}
	for _, ev := range pkg.Events {
		if ev.Command != "" {
			events[ev.Command] = true
		}
	}
	for _, c := range pkg.Commands {
		if c.Permission == "" {
			report.add("command.permission_missing", Error, "command %s has no permission", c.Name)
		}
		if c.Capability == "" {
			report.add("command.capability_missing", Error, "command %s has no capability", c.Name)
		}
		if !events[c.Name] {
			report.add("command.event_missing", Warning, "command %s has no event contract", c.Name)
		}
	}

	workspaceEntities := map[string]bool{}
	for _, w := range pkg.Workspaces {
		workspaceEntities[w.Entity] = true
		if len(w.Sections) == 0 {
			report.add("workspace.sections_missing", Warning, "workspace %s has no model-driven sections", w.ID)
		}
		for _, action := range w.Actions {
			command, ok := pkg.Command(w.Entity, action.Name)
			if !ok {
				continue
			}
			if action.Permission == "" {
				report.add("workspace.action_permission_missing", Warning, "workspace %s action %s has no declared permission", w.ID, action.Name)
			} else if action.Permission != command.Permission {
				report.add("workspace.action_permission_mismatch", Warning,
					"workspace %s action %s permission %s does not match command permission %s",
					w.ID, action.Name, action.Permission, command.Permission)
			}
		}
	}
	for _, e := range pkg.Entities {
		if !workspaceEntities[e.Name] {
			report.add("entity.workspace_missing", Warning, "entity %s has no workspace projection", e.Name)
		}
	}

	if pkg.Description == "" {
		report.add("package.description_missing", Warning, "package has no description")
	}
	if len(pkg.Requires) == 0 {
		report.add("package.requires_missing", Warning, "package declares no explicit requirements")
	}

	sort.SliceStable(report.Findings, func(i, j int) bool {
		if report.Findings[i].Severity != report.Findings[j].Severity {
			return report.Findings[i].Severity < report.Findings[j].Severity
		}
		return report.Findings[i].Code < report.Findings[j].Code
	})
	report.OK = true
	for _, finding := range report.Findings {
		if finding.Severity == Error {
			report.OK = false
			break
		}
	}
	return report
}

func CheckFile(path string) (Report, error) {
	compiled, err := model.Load(path)
	if err != nil {
		return Report{PackageID: path, Findings: []Finding{{
			Code: "load.failed", Severity: Error, Message: err.Error(),
		}}}, err
	}
	return Check(compiled.Package), nil
}
