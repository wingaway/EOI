package model

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"eoi/internal/kernel"
)

// ErrSignature marks a package that is missing a signature or whose signature
// does not verify under the configured verifier. API callers map it to 403 so
// strict-signature deployments do not report an activation failure as a 500.
var ErrSignature = errors.New("model signature verification failed")

type Compiled struct {
	Package kernel.Package
	Digest  string
}

type CompileStage struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

type Compilation struct {
	ID              string                `json:"id"`
	Version         string                `json:"version"`
	Digest          string                `json:"digest"`
	Stages          []CompileStage        `json:"stages"`
	Dependencies    []string              `json:"dependencies"`
	DependencyGraph []DependencyNode      `json:"dependency_graph,omitempty"`
	Warnings        []string              `json:"warnings"`
	Tests           []ModelTest           `json:"tests,omitempty"`
	TestResults     []TestResult          `json:"test_results,omitempty"`
	Artifact        Artifact              `json:"artifact"`
	EOMDomains      []string              `json:"eom_domains,omitempty"`
	EOMValidation   *kernel.EOMValidation `json:"eom_validation,omitempty"`
}

type TestResult struct {
	TestID string `json:"test_id"`
	Kind   string `json:"kind"`
	Target string `json:"target"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

type DependencyNode struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"`
	DependsOn []string `json:"depends_on,omitempty"`
	External  bool     `json:"external,omitempty"`
}

type ModelTest struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Target      string `json:"target"`
	Description string `json:"description,omitempty"`
}

type Artifact struct {
	MediaType string            `json:"media_type"`
	SHA256    string            `json:"sha256"`
	Size      int               `json:"size"`
	Immutable bool              `json:"immutable"`
	Signature *PackageSignature `json:"signature,omitempty"`
}

type PackageSignature struct {
	Algorithm string `json:"algorithm"`
	KeyID     string `json:"key_id"`
	Value     string `json:"value"`
	SignedAt  string `json:"signed_at"`
}

type Compatibility struct {
	Compatible bool     `json:"compatible"`
	Breaking   []string `json:"breaking"`
	Warnings   []string `json:"warnings"`
}

type Change struct {
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Change  string `json:"change"`
	Details string `json:"details,omitempty"`
}

type Diff struct {
	Base    string   `json:"base"`
	Next    string   `json:"next"`
	Changes []Change `json:"changes"`
}

type Impact struct {
	Version      string   `json:"version"`
	Entities     []string `json:"entities"`
	Commands     []string `json:"commands"`
	Workspaces   []string `json:"workspaces"`
	Capabilities []string `json:"capabilities"`
}

// CompileDetailed is implemented in compiler.go. It runs the eight fixed
// stages and returns a report even when a middle stage fails.
func Compile(pkg kernel.Package) (*Compiled, error) {
	report, err := CompileDetailed(pkg)
	if err != nil {
		return nil, err
	}
	return &Compiled{Package: pkg, Digest: report.Digest}, nil
}

// DependenciesOf returns the stable dependency catalog used by compile
// reports and rollout impact checks.
func DependenciesOf(pkg kernel.Package) []string {
	deps := map[string]bool{}
	for _, e := range pkg.Entities {
		deps["entity:"+e.Name] = true
	}
	for _, c := range pkg.Commands {
		deps["command:"+c.Name] = true
		deps["entity:"+c.Entity] = true
		if c.Capability != "" {
			deps["capability:"+c.Capability] = true
		}
	}
	for _, c := range pkg.Capabilities {
		deps["capability:"+c.ID] = true
	}
	for _, c := range pkg.CapabilityCatalog {
		deps["capability:"+c.ID] = true
	}
	for _, g := range pkg.Goals {
		if g.Capability != "" {
			deps["capability:"+g.Capability] = true
		}
	}
	for _, d := range pkg.DataContracts {
		deps["data_contract:"+d.ID] = true
	}
	for _, a := range pkg.Agents {
		deps["agent:"+a.ID] = true
	}
	for _, p := range pkg.Policies {
		deps["policy:"+p.ID] = true
	}
	for _, w := range pkg.Workspaces {
		deps["workspace:"+w.ID] = true
		for _, a := range w.Actions {
			deps["command:"+a.Name] = true
		}
	}
	for _, r := range pkg.Rules {
		deps["rule:"+r.ID] = true
		if r.Entity != "" {
			deps["entity:"+r.Entity] = true
		}
		if r.Command != "" {
			deps["command:"+r.Command] = true
		}
	}
	for _, ev := range pkg.Events {
		deps["event:"+ev.ID] = true
		if ev.Entity != "" {
			deps["entity:"+ev.Entity] = true
		}
		if ev.Command != "" {
			deps["command:"+ev.Command] = true
		}
	}
	for _, a := range pkg.Activities {
		deps["activity:"+a.ID] = true
		deps["goal:"+a.Goal] = true
		deps["capability:"+a.Capability] = true
		for _, task := range a.Tasks {
			deps["capability:"+task.Capability] = true
		}
	}
	for _, o := range pkg.Orchestrations {
		deps["orchestration:"+o.ID] = true
		deps["goal:"+o.Goal] = true
		for _, a := range o.Activities {
			deps["activity:"+a] = true
		}
	}
	for _, g := range pkg.Goals {
		deps["goal:"+g.ID] = true
		if g.Metric != "" {
			deps["metric:"+g.Metric] = true
		}
	}
	for _, m := range pkg.Metrics {
		deps["metric:"+m.ID] = true
	}
	for _, req := range pkg.Requires {
		deps["requires:"+req] = true
	}
	out := make([]string, 0, len(deps))
	for d := range deps {
		out = append(out, d)
	}
	sort.Strings(out)
	return out
}

// CheckCompatibility rejects model evolutions that would break live data or
// experiences. Additive changes, target changes and presentation changes remain
// compatible.
func CheckCompatibility(base, next kernel.Package) Compatibility {
	c := Compatibility{Compatible: true, Breaking: []string{}, Warnings: []string{}}
	baseEntities := map[string]kernel.Entity{}
	for _, e := range base.Entities {
		baseEntities[e.Name] = e
	}
	nextEntities := map[string]kernel.Entity{}
	for _, e := range next.Entities {
		nextEntities[e.Name] = e
	}
	for name, old := range baseEntities {
		n, ok := nextEntities[name]
		if !ok {
			c.Breaking = append(c.Breaking, "entity "+name+" was removed")
			continue
		}
		oldAttrs := map[string]kernel.Attribute{}
		for _, a := range old.Attributes {
			oldAttrs[a.Name] = a
		}
		nextAttrs := map[string]kernel.Attribute{}
		for _, a := range n.Attributes {
			nextAttrs[a.Name] = a
		}
		for field, oa := range oldAttrs {
			na, ok := nextAttrs[field]
			if !ok {
				c.Breaking = append(c.Breaking, "entity "+name+" field "+field+" was removed")
				continue
			}
			if oa.Type != na.Type {
				c.Breaking = append(c.Breaking, "entity "+name+" field "+field+" type changed "+oa.Type+" -> "+na.Type)
			}
			if !oa.Required && na.Required {
				c.Breaking = append(c.Breaking, "entity "+name+" field "+field+" became required")
			}
		}
		nextStates := map[string]bool{}
		for _, s := range n.States {
			nextStates[s] = true
		}
		for _, s := range old.States {
			if !nextStates[s] {
				c.Breaking = append(c.Breaking, "entity "+name+" state "+s+" was removed")
			}
		}
	}
	baseCommands := map[string]kernel.Command{}
	for _, cmd := range base.Commands {
		baseCommands[cmd.Name] = cmd
	}
	nextCommands := map[string]kernel.Command{}
	for _, cmd := range next.Commands {
		nextCommands[cmd.Name] = cmd
	}
	for name := range baseCommands {
		if _, ok := nextCommands[name]; !ok {
			c.Breaking = append(c.Breaking, "command "+name+" was removed")
			continue
		}
		old := baseCommands[name]
		n := nextCommands[name]
		if old.Permission != n.Permission {
			c.Breaking = append(c.Breaking, "command "+name+" permission changed "+old.Permission+" -> "+n.Permission)
		}
		if old.Entity != n.Entity {
			c.Breaking = append(c.Breaking, "command "+name+" entity changed "+old.Entity+" -> "+n.Entity)
		}
		if riskRank(n.Risk) > riskRank(old.Risk) {
			c.Breaking = append(c.Breaking, "command "+name+" risk increased "+old.Risk+" -> "+n.Risk)
		}
	}
	baseEvents := map[string]kernel.EventContract{}
	for _, ev := range base.Events {
		baseEvents[ev.ID] = ev
	}
	nextEvents := map[string]kernel.EventContract{}
	for _, ev := range next.Events {
		nextEvents[ev.ID] = ev
	}
	for id, old := range baseEvents {
		n, ok := nextEvents[id]
		if !ok {
			c.Warnings = append(c.Warnings, "event contract "+id+" was removed")
			continue
		}
		for _, f := range n.RequiredFields {
			if !containsString(old.RequiredFields, f) {
				c.Breaking = append(c.Breaking, "event contract "+id+" added required field "+f)
			}
		}
		if n.EvidenceRequired && !old.EvidenceRequired {
			c.Breaking = append(c.Breaking, "event contract "+id+" now requires evidence")
		}
	}
	baseRules := map[string]bool{}
	for _, r := range base.Rules {
		baseRules[r.ID] = true
	}
	for _, r := range next.Rules {
		if !baseRules[r.ID] {
			c.Warnings = append(c.Warnings, "rule "+r.ID+" is new")
		}
	}
	baseActivities := map[string]bool{}
	for _, a := range base.Activities {
		baseActivities[a.ID] = true
	}
	for _, a := range next.Activities {
		if !baseActivities[a.ID] {
			c.Warnings = append(c.Warnings, "activity "+a.ID+" is new")
		}
	}
	baseWorkspaces := map[string]bool{}
	for _, w := range base.Workspaces {
		baseWorkspaces[w.ID] = true
	}
	for _, w := range next.Workspaces {
		if !baseWorkspaces[w.ID] {
			c.Warnings = append(c.Warnings, "workspace "+w.ID+" is new")
		}
	}
	if len(c.Breaking) > 0 {
		c.Compatible = false
	}
	sort.Strings(c.Breaking)
	sort.Strings(c.Warnings)
	return c
}

func riskRank(r string) int {
	switch strings.TrimSpace(r) {
	case "R1":
		return 1
	case "R2":
		return 2
	case "R3":
		return 3
	case "R4":
		return 4
	case "R5":
		return 5
	default:
		return 0
	}
}

func CompileBytes(data []byte) (*Compiled, error) {
	var pkg kernel.Package
	if err := json.Unmarshal(data, &pkg); err != nil {
		return nil, fmt.Errorf("decode model: %w", err)
	}
	return Compile(pkg)
}

func Load(path string) (*Compiled, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read model %s: %w", path, err)
	}
	c, err := CompileBytes(data)
	if err != nil {
		return nil, fmt.Errorf("load model %s: %w", path, err)
	}
	return c, nil
}

func diffEntityFields(entity string, old, next kernel.Entity) []Change {
	out := []Change{}
	oldAttrs := map[string]kernel.Attribute{}
	for _, a := range old.Attributes {
		oldAttrs[a.Name] = a
	}
	nextAttrs := map[string]kernel.Attribute{}
	for _, a := range next.Attributes {
		nextAttrs[a.Name] = a
	}
	for name, na := range nextAttrs {
		oa, ok := oldAttrs[name]
		if !ok {
			out = append(out, Change{Kind: "entity_field", Name: entity + "." + name, Change: "added"})
			continue
		}
		if oa.Type != na.Type {
			out = append(out, Change{Kind: "entity_field", Name: entity + "." + name, Change: "type_changed", Details: oa.Type + " -> " + na.Type})
		}
		if oa.Required != na.Required {
			detail := "optional -> required"
			if !na.Required {
				detail = "required -> optional"
			}
			out = append(out, Change{Kind: "entity_field", Name: entity + "." + name, Change: "required_changed", Details: detail})
		}
	}
	for name := range oldAttrs {
		if _, ok := nextAttrs[name]; !ok {
			out = append(out, Change{Kind: "entity_field", Name: entity + "." + name, Change: "removed"})
		}
	}
	return out
}

func diffDataFields(contract string, old, next kernel.DataContract) []Change {
	out := []Change{}
	oldFields := map[string]kernel.DataField{}
	for _, f := range old.Fields {
		oldFields[f.Name] = f
	}
	nextFields := map[string]kernel.DataField{}
	for _, f := range next.Fields {
		nextFields[f.Name] = f
	}
	for name, nf := range nextFields {
		of, ok := oldFields[name]
		if !ok {
			out = append(out, Change{Kind: "data_field", Name: contract + "." + name, Change: "added"})
			continue
		}
		if of.Type != nf.Type {
			out = append(out, Change{Kind: "data_field", Name: contract + "." + name, Change: "type_changed", Details: of.Type + " -> " + nf.Type})
		}
		if of.Classification != nf.Classification {
			out = append(out, Change{Kind: "data_field", Name: contract + "." + name, Change: "classification_changed", Details: of.Classification + " -> " + nf.Classification})
		}
		if of.Required != nf.Required {
			detail := "optional -> required"
			if !nf.Required {
				detail = "required -> optional"
			}
			out = append(out, Change{Kind: "data_field", Name: contract + "." + name, Change: "required_changed", Details: detail})
		}
	}
	for name := range oldFields {
		if _, ok := nextFields[name]; !ok {
			out = append(out, Change{Kind: "data_field", Name: contract + "." + name, Change: "removed"})
		}
	}
	return out
}

func DiffPackages(base, next kernel.Package) Diff {
	d := Diff{Base: base.Version, Next: next.Version}
	baseEntities := map[string]kernel.Entity{}
	for _, e := range base.Entities {
		baseEntities[e.Name] = e
	}
	nextEntities := map[string]kernel.Entity{}
	for _, e := range next.Entities {
		nextEntities[e.Name] = e
	}
	for name, e := range nextEntities {
		old, ok := baseEntities[name]
		if !ok {
			d.Changes = append(d.Changes, Change{Kind: "entity", Name: name, Change: "added"})
			continue
		}
		if !sameJSON(old, e) {
			if sameJSON(old.Attributes, e.Attributes) && sameJSON(old.States, e.States) && old.Initial == e.Initial {
				d.Changes = append(d.Changes, Change{Kind: "entity", Name: name, Change: "changed"})
			}
			d.Changes = append(d.Changes, diffEntityFields(name, old, e)...)
		}
	}
	for name := range baseEntities {
		if _, ok := nextEntities[name]; !ok {
			d.Changes = append(d.Changes, Change{Kind: "entity", Name: name, Change: "removed"})
		}
	}

	baseCommands := map[string]kernel.Command{}
	for _, c := range base.Commands {
		baseCommands[c.Name] = c
	}
	nextCommands := map[string]kernel.Command{}
	for _, c := range next.Commands {
		nextCommands[c.Name] = c
	}
	for name, c := range nextCommands {
		old, ok := baseCommands[name]
		if !ok {
			d.Changes = append(d.Changes, Change{Kind: "command", Name: name, Change: "added"})
			continue
		}
		if !sameJSON(old, c) {
			d.Changes = append(d.Changes, Change{Kind: "command", Name: name, Change: "changed"})
		}
	}
	for name := range baseCommands {
		if _, ok := nextCommands[name]; !ok {
			d.Changes = append(d.Changes, Change{Kind: "command", Name: name, Change: "removed"})
		}
	}

	baseCaps := map[string]kernel.Capability{}
	for _, c := range base.Capabilities {
		baseCaps[c.ID] = c
	}
	nextCaps := map[string]kernel.Capability{}
	for _, c := range next.Capabilities {
		nextCaps[c.ID] = c
	}
	for id, c := range nextCaps {
		old, ok := baseCaps[id]
		if !ok {
			d.Changes = append(d.Changes, Change{Kind: "capability", Name: id, Change: "added"})
		} else if !sameJSON(old, c) {
			d.Changes = append(d.Changes, Change{Kind: "capability", Name: id, Change: "changed"})
		}
	}
	for id := range baseCaps {
		if _, ok := nextCaps[id]; !ok {
			d.Changes = append(d.Changes, Change{Kind: "capability", Name: id, Change: "removed"})
		}
	}

	baseGoals := map[string]kernel.Goal{}
	for _, g := range base.Goals {
		baseGoals[g.ID] = g
	}
	nextGoals := map[string]kernel.Goal{}
	for _, g := range next.Goals {
		nextGoals[g.ID] = g
	}
	for id, g := range nextGoals {
		old, ok := baseGoals[id]
		if !ok {
			d.Changes = append(d.Changes, Change{Kind: "goal", Name: id, Change: "added"})
		} else if !sameJSON(old, g) {
			d.Changes = append(d.Changes, Change{Kind: "goal", Name: id, Change: "changed"})
		}
	}
	for id := range baseGoals {
		if _, ok := nextGoals[id]; !ok {
			d.Changes = append(d.Changes, Change{Kind: "goal", Name: id, Change: "removed"})
		}
	}

	baseRelations := map[string]kernel.Relation{}
	for _, r := range base.Relations {
		baseRelations[r.Name] = r
	}
	nextRelations := map[string]kernel.Relation{}
	for _, r := range next.Relations {
		nextRelations[r.Name] = r
	}
	for name, r := range nextRelations {
		old, ok := baseRelations[name]
		if !ok {
			d.Changes = append(d.Changes, Change{Kind: "relation", Name: name, Change: "added"})
		} else if !sameJSON(old, r) {
			d.Changes = append(d.Changes, Change{Kind: "relation", Name: name, Change: "changed"})
		}
	}
	for name := range baseRelations {
		if _, ok := nextRelations[name]; !ok {
			d.Changes = append(d.Changes, Change{Kind: "relation", Name: name, Change: "removed"})
		}
	}

	baseMetrics := map[string]kernel.Metric{}
	for _, m := range base.Metrics {
		baseMetrics[m.ID] = m
	}
	nextMetrics := map[string]kernel.Metric{}
	for _, m := range next.Metrics {
		nextMetrics[m.ID] = m
	}
	for id, m := range nextMetrics {
		old, ok := baseMetrics[id]
		if !ok {
			d.Changes = append(d.Changes, Change{Kind: "metric", Name: id, Change: "added"})
		} else if !sameJSON(old, m) {
			d.Changes = append(d.Changes, Change{Kind: "metric", Name: id, Change: "changed"})
		}
	}
	for id := range baseMetrics {
		if _, ok := nextMetrics[id]; !ok {
			d.Changes = append(d.Changes, Change{Kind: "metric", Name: id, Change: "removed"})
		}
	}

	baseCatalog := map[string]kernel.CapabilityDefinition{}
	for _, c := range base.CapabilityCatalog {
		baseCatalog[c.ID] = c
	}
	nextCatalog := map[string]kernel.CapabilityDefinition{}
	for _, c := range next.CapabilityCatalog {
		nextCatalog[c.ID] = c
	}
	for id, c := range nextCatalog {
		old, ok := baseCatalog[id]
		if !ok {
			d.Changes = append(d.Changes, Change{Kind: "capability_catalog", Name: id, Change: "added"})
		} else if !sameJSON(old, c) {
			d.Changes = append(d.Changes, Change{Kind: "capability_catalog", Name: id, Change: "changed"})
		}
	}
	for id := range baseCatalog {
		if _, ok := nextCatalog[id]; !ok {
			d.Changes = append(d.Changes, Change{Kind: "capability_catalog", Name: id, Change: "removed"})
		}
	}

	baseWS := map[string]kernel.Workspace{}
	for _, w := range base.Workspaces {
		baseWS[w.ID] = w
	}
	nextWS := map[string]kernel.Workspace{}
	for _, w := range next.Workspaces {
		nextWS[w.ID] = w
	}
	for id, w := range nextWS {
		old, ok := baseWS[id]
		if !ok {
			d.Changes = append(d.Changes, Change{Kind: "workspace", Name: id, Change: "added"})
		} else if !sameJSON(old, w) {
			d.Changes = append(d.Changes, Change{Kind: "workspace", Name: id, Change: "changed"})
		}
	}
	for id := range baseWS {
		if _, ok := nextWS[id]; !ok {
			d.Changes = append(d.Changes, Change{Kind: "workspace", Name: id, Change: "removed"})
		}
	}
	baseContracts := map[string]kernel.DataContract{}
	for _, c := range base.DataContracts {
		baseContracts[c.ID] = c
	}
	nextContracts := map[string]kernel.DataContract{}
	for _, c := range next.DataContracts {
		nextContracts[c.ID] = c
	}
	for id, c := range nextContracts {
		old, ok := baseContracts[id]
		if !ok {
			d.Changes = append(d.Changes, Change{Kind: "data_contract", Name: id, Change: "added"})
			continue
		}
		if !sameJSON(old, c) {
			d.Changes = append(d.Changes, Change{Kind: "data_contract", Name: id, Change: "changed"})
			d.Changes = append(d.Changes, diffDataFields(id, old, c)...)
		}
	}
	for id := range baseContracts {
		if _, ok := nextContracts[id]; !ok {
			d.Changes = append(d.Changes, Change{Kind: "data_contract", Name: id, Change: "removed"})
		}
	}

	baseAgents := map[string]kernel.AgentProfile{}
	for _, a := range base.Agents {
		baseAgents[a.ID] = a
	}
	nextAgents := map[string]kernel.AgentProfile{}
	for _, a := range next.Agents {
		nextAgents[a.ID] = a
	}
	for id, a := range nextAgents {
		old, ok := baseAgents[id]
		if !ok {
			d.Changes = append(d.Changes, Change{Kind: "agent", Name: id, Change: "added"})
		} else if !sameJSON(old, a) {
			d.Changes = append(d.Changes, Change{Kind: "agent", Name: id, Change: "changed"})
		}
	}
	for id := range baseAgents {
		if _, ok := nextAgents[id]; !ok {
			d.Changes = append(d.Changes, Change{Kind: "agent", Name: id, Change: "removed"})
		}
	}

	basePolicies := map[string]kernel.Policy{}
	for _, p := range base.Policies {
		basePolicies[p.ID] = p
	}
	nextPolicies := map[string]kernel.Policy{}
	for _, p := range next.Policies {
		nextPolicies[p.ID] = p
	}
	for id, p := range nextPolicies {
		old, ok := basePolicies[id]
		if !ok {
			d.Changes = append(d.Changes, Change{Kind: "policy", Name: id, Change: "added"})
		} else if !sameJSON(old, p) {
			d.Changes = append(d.Changes, Change{Kind: "policy", Name: id, Change: "changed"})
		}
	}
	for id := range basePolicies {
		if _, ok := nextPolicies[id]; !ok {
			d.Changes = append(d.Changes, Change{Kind: "policy", Name: id, Change: "removed"})
		}
	}
	sort.Slice(d.Changes, func(i, j int) bool {
		if d.Changes[i].Kind != d.Changes[j].Kind {
			return d.Changes[i].Kind < d.Changes[j].Kind
		}
		return d.Changes[i].Name < d.Changes[j].Name
	})
	return d
}

// Impact lists the assets affected by changes in the next package. It is a
// conservative dependency closure: changed entities pull commands, workspaces
// and capabilities; changed capabilities pull commands and catalog entries.
func ImpactOf(base, next kernel.Package, diff Diff) Impact {
	impact := Impact{Version: next.Version, Entities: []string{}, Commands: []string{}, Workspaces: []string{}, Capabilities: []string{}}
	changedEntities := map[string]bool{}
	changedCaps := map[string]bool{}
	changedCommands := map[string]bool{}
	changedGoals := map[string]bool{}
	changedWorkspaces := map[string]bool{}
	for _, c := range diff.Changes {
		switch c.Kind {
		case "entity", "entity_field":
			changedEntities[c.Name] = true
			if i := strings.IndexByte(c.Name, '.'); i > 0 {
				changedEntities[c.Name[:i]] = true
				delete(changedEntities, c.Name)
			}
		case "capability", "capability_catalog":
			changedCaps[c.Name] = true
		case "command":
			changedCommands[c.Name] = true
		case "workspace":
			changedWorkspaces[c.Name] = true
		case "goal":
			changedGoals[c.Name] = true
		}
	}
	for _, g := range next.Goals {
		if changedGoals[g.ID] && g.Capability != "" {
			changedCaps[g.Capability] = true
		}
	}
	for name := range changedEntities {
		impact.Entities = append(impact.Entities, name)
	}
	for _, c := range next.Commands {
		if changedEntities[c.Entity] || changedCaps[c.Capability] || changedCommands[c.Name] {
			impact.Commands = append(impact.Commands, c.Name)
			changedCommands[c.Name] = true
			if c.Capability != "" {
				changedCaps[c.Capability] = true
			}
			if changedCommands[c.Name] {
				impact.Entities = append(impact.Entities, c.Entity)
			}
		}
	}
	for _, w := range next.Workspaces {
		if changedEntities[w.Entity] || changedWorkspaces[w.ID] {
			impact.Workspaces = append(impact.Workspaces, w.ID)
		}
		for _, a := range w.Actions {
			if changedCommands[a.Name] {
				impact.Workspaces = append(impact.Workspaces, w.ID)
			}
		}
	}
	for id := range changedCaps {
		impact.Capabilities = append(impact.Capabilities, id)
	}
	impact.Entities = uniqueStrings(impact.Entities)
	impact.Commands = uniqueStrings(impact.Commands)
	impact.Workspaces = uniqueStrings(impact.Workspaces)
	impact.Capabilities = uniqueStrings(impact.Capabilities)
	impact.Capabilities = uniqueStrings(impact.Capabilities)
	return impact
}

func sameJSON(a, b any) bool {
	left, err := json.Marshal(a)
	if err != nil {
		return false
	}
	right, err := json.Marshal(b)
	if err != nil {
		return false
	}
	return string(left) == string(right)
}

func uniqueStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}
