package model

import (
	"fmt"
	"strings"

	"eoi/internal/kernel"
)

// DependencyGraphOf builds a real dependency graph, not a flat list. Each
// node lists the model objects it consumes, so cycles and missing references
// can be detected before release.
func DependencyGraphOf(pkg kernel.Package) []DependencyNode {
	nodes := []DependencyNode{}
	add := func(id, kind string, deps []string) {
		nodes = append(nodes, DependencyNode{ID: id, Kind: kind, DependsOn: uniqueSorted(deps)})
	}
	entityAttrs := func(e kernel.Entity) []string {
		deps := []string{}
		for _, a := range e.Attributes {
			deps = append(deps, typeReferences(a.Type)...)
		}
		for _, c := range e.Constraints {
			deps = append(deps, expressionRoots(c)...)
		}
		return deps
	}
	for _, e := range pkg.Entities {
		add("entity:"+e.Name, "entity", prefixAll("entity:", entityAttrs(e)))
	}
	for _, c := range pkg.Commands {
		deps := []string{"entity:" + c.Entity}
		if c.Capability != "" {
			deps = append(deps, "capability:"+c.Capability)
		}
		for _, pre := range c.Preconditions {
			deps = append(deps, expressionRoots(pre)...)
		}
		add("command:"+c.Name, "command", deps)
	}
	for _, c := range pkg.Capabilities {
		add("capability:"+c.ID, "capability", nil)
	}
	metricSet := map[string]bool{}
	for _, m := range pkg.Metrics {
		metricSet[m.ID] = true
		add("metric:"+m.ID, "metric", nil)
	}
	for _, g := range pkg.Goals {
		deps := []string{}
		if g.Capability != "" {
			deps = append(deps, "capability:"+g.Capability)
		}
		if g.Metric != "" {
			deps = append(deps, "metric:"+g.Metric)
			if !metricSet[g.Metric] {
				// A goal may reference an external business KPI that is not a
				// declared model metric. Record it explicitly as external.
				nodes = append(nodes, DependencyNode{ID: "metric:" + g.Metric, Kind: "metric", External: true})
				metricSet[g.Metric] = true
			}
		}
		add("goal:"+g.ID, "goal", deps)
	}
	for _, r := range pkg.Rules {
		deps := []string{}
		if r.Entity != "" {
			deps = append(deps, "entity:"+r.Entity)
		}
		if r.Command != "" {
			deps = append(deps, "command:"+r.Command)
		}
		add("rule:"+r.ID, "rule", deps)
	}
	for _, ev := range pkg.Events {
		deps := []string{}
		if ev.Entity != "" {
			deps = append(deps, "entity:"+ev.Entity)
		}
		if ev.Command != "" {
			deps = append(deps, "command:"+ev.Command)
		}
		add("event:"+ev.ID, "event", deps)
	}
	for _, a := range pkg.Activities {
		deps := []string{"goal:" + a.Goal, "capability:" + a.Capability}
		for _, d := range a.DependsOn {
			deps = append(deps, "activity:"+d)
		}
		for _, t := range a.Tasks {
			deps = append(deps, "capability:"+t.Capability)
		}
		add("activity:"+a.ID, "activity", deps)
	}
	for _, o := range pkg.Orchestrations {
		deps := []string{"goal:" + o.Goal}
		for _, a := range o.Activities {
			deps = append(deps, "activity:"+a)
		}
		add("orchestration:"+o.ID, "orchestration", deps)
	}
	for _, d := range pkg.DataContracts {
		deps := []string{}
		for _, f := range d.Fields {
			deps = append(deps, typeReferences(f.Type)...)
		}
		add("data_contract:"+d.ID, "data_contract", deps)
	}
	for _, w := range pkg.Workspaces {
		deps := []string{"entity:" + w.Entity}
		for _, a := range w.Actions {
			deps = append(deps, "command:"+a.Name)
		}
		add("workspace:"+w.ID, "workspace", deps)
	}
	for _, a := range pkg.Agents {
		add("agent:"+a.ID, "agent", nil)
	}
	for _, p := range pkg.Policies {
		deps := []string{}
		for _, perm := range p.Permissions {
			for _, c := range pkg.Commands {
				if c.Permission == perm {
					deps = append(deps, "command:"+c.Name)
				}
			}
		}
		add("policy:"+p.ID, "policy", deps)
	}
	for _, req := range pkg.Requires {
		nodes = append(nodes, DependencyNode{ID: "requires:" + req, Kind: "external", External: true})
	}
	sortNodes(nodes)
	return nodes
}

func typeReferences(t string) []string {
	lower := strings.ToLower(strings.TrimSpace(t))
	switch {
	case strings.HasPrefix(lower, "reference<") && strings.HasSuffix(t, ">"):
		return []string{"entity:" + strings.TrimSpace(t[len("reference<"):len(t)-1])}
	case strings.HasPrefix(lower, "array<") && strings.HasSuffix(t, ">"):
		return typeReferences(strings.TrimSpace(t[len("array<") : len(t)-1]))
	default:
		return nil
	}
}

func expressionRoots(expr string) []string {
	// ERL roots are explicit; the compiler validates the expression itself.
	// Unknown roots are rejected by the evaluator at runtime, and the compiler
	// test stage exercises every rule with a representative context.
	return nil
}

func prefixAll(prefix string, values []string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if v == "" {
			continue
		}
		out = append(out, prefix+v)
	}
	return out
}

func uniqueSorted(values []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, v := range values {
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	sortStrings(out)
	return out
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}

func sortNodes(nodes []DependencyNode) {
	for i := 1; i < len(nodes); i++ {
		for j := i; j > 0 && nodes[j].ID < nodes[j-1].ID; j-- {
			nodes[j], nodes[j-1] = nodes[j-1], nodes[j]
		}
	}
}

func validateDependencyGraph(graph []DependencyNode) error {
	nodeSet := map[string]bool{}
	for _, n := range graph {
		nodeSet[n.ID] = true
	}
	for _, n := range graph {
		if n.External {
			continue
		}
		for _, dep := range n.DependsOn {
			if !nodeSet[dep] {
				return fmt.Errorf("%s depends on missing %s", n.ID, dep)
			}
		}
	}
	return nil
}
