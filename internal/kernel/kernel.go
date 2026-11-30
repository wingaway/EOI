package kernel

import (
	"fmt"
	"strings"

	"eoi/internal/erl"
)

type Attribute struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Required bool   `json:"required"`
}

type Entity struct {
	Name        string      `json:"name"`
	Attributes  []Attribute `json:"attributes"`
	States      []string    `json:"states"`
	Initial     string      `json:"initial"`
	Constraints []string    `json:"constraints,omitempty"`
}

type Command struct {
	Name             string   `json:"name"`
	Entity           string   `json:"entity"`
	From             []string `json:"from"`
	To               string   `json:"to"`
	Permission       string   `json:"permission"`
	Capability       string   `json:"capability"`
	Risk             string   `json:"risk"`
	RequiresApproval bool     `json:"requires_approval"`
	Preconditions    []string `json:"preconditions,omitempty"`
}

// Rule is a deterministic model rule evaluated by the runtime. Kind controls
// where it is enforced; Effect controls what a true expression means:
// deny => violation when true, allow/require => violation when false.
type Rule struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Entity     string `json:"entity,omitempty"`
	Command    string `json:"command,omitempty"`
	Expression string `json:"expression"`
	Effect     string `json:"effect,omitempty"`
	Message    string `json:"message,omitempty"`
	Priority   int    `json:"priority,omitempty"`
}

// EventContract makes the event emitted by a command part of the model, not an
// informal convention. The runtime rejects execution when required fields are
// missing from the command attributes or when evidence is required and absent.
type EventContract struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Entity           string   `json:"entity,omitempty"`
	Command          string   `json:"command,omitempty"`
	Type             string   `json:"type"`
	RequiredFields   []string `json:"required_fields,omitempty"`
	EvidenceRequired bool     `json:"evidence_required,omitempty"`
}

// Activity is an executable unit in a model-defined operating plan. The
// operating runtime consumes these instead of inventing a single activity for
// every objective.
type Activity struct {
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	Goal       string         `json:"goal"`
	Capability string         `json:"capability"`
	DependsOn  []string       `json:"depends_on,omitempty"`
	Condition  string         `json:"condition,omitempty"`
	Tasks      []ActivityTask `json:"tasks,omitempty"`
}

type ActivityTask struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Capability string   `json:"capability"`
	DependsOn  []string `json:"depends_on,omitempty"`
}

// Orchestration groups activities into a deterministic execution shape.
type Orchestration struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Goal       string   `json:"goal"`
	Mode       string   `json:"mode"`
	Activities []string `json:"activities"`
}

type Capability struct {
	ID           string   `json:"id"`
	Environments []string `json:"environments"`
}

type Relation struct {
	Name        string `json:"name"`
	From        string `json:"from"`
	To          string `json:"to"`
	Cardinality string `json:"cardinality"`
}

type Metric struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Unit   string  `json:"unit"`
	Target float64 `json:"target"`
}

type CapabilityDefinition struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Category     string   `json:"category"`
	Description  string   `json:"description"`
	Risk         string   `json:"risk"`
	Environments []string `json:"environments"`
	TargetLevel  int      `json:"target_level"`
}

type DataField struct {
	Name           string `json:"name"`
	Type           string `json:"type"`
	Classification string `json:"classification"`
	Required       bool   `json:"required"`
}

type DataContract struct {
	ID             string      `json:"id"`
	Name           string      `json:"name"`
	SystemOfRecord string      `json:"system_of_record"`
	Classification string      `json:"classification"`
	Fields         []DataField `json:"fields"`
}

type AgentProfile struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Model       string   `json:"model"`
	Tools       []string `json:"tools"`
	MaxSteps    int      `json:"max_steps"`
	BudgetCents int64    `json:"budget_cents"`
	Risk        string   `json:"risk"`
}

type Policy struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Effect       string   `json:"effect"`
	Roles        []string `json:"roles"`
	Permissions  []string `json:"permissions"`
	Risk         string   `json:"risk"`
	DataClasses  []string `json:"data_classes"`
	MinTrust     int      `json:"min_trust"`
	Environments []string `json:"environments"`
}

type Goal struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Owner      string  `json:"owner"`
	Capability string  `json:"capability"`
	Metric     string  `json:"metric"`
	Target     float64 `json:"target"`
}

type WorkspaceAction struct {
	Name       string `json:"name"`
	Permission string `json:"permission"`
}

// WorkspaceSection is an experience-schema v2 building block. A model package
// declares which list, detail, form, metric, timeline and action surfaces a
// workspace renders, so the console is generated from the model instead of
// hard-coded per workspace kind.
type WorkspaceSection struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Type    string   `json:"type"`
	Fields  []string `json:"fields,omitempty"`
	Actions []string `json:"actions,omitempty"`
}

type Workspace struct {
	ID       string             `json:"id"`
	Name     string             `json:"name"`
	Kind     string             `json:"kind,omitempty"`
	Entity   string             `json:"entity"`
	Roles    []string           `json:"roles"`
	Fields   []string           `json:"fields"`
	Actions  []WorkspaceAction  `json:"actions"`
	Sections []WorkspaceSection `json:"sections,omitempty"`
}

type Package struct {
	ID                string                 `json:"id"`
	Version           string                 `json:"version"`
	Description       string                 `json:"description"`
	Entities          []Entity               `json:"entities"`
	Commands          []Command              `json:"commands"`
	Capabilities      []Capability           `json:"capabilities"`
	Goals             []Goal                 `json:"goals"`
	Workspaces        []Workspace            `json:"workspaces"`
	Relations         []Relation             `json:"relations,omitempty"`
	Metrics           []Metric               `json:"metrics,omitempty"`
	CapabilityCatalog []CapabilityDefinition `json:"capability_catalog,omitempty"`
	DataContracts     []DataContract         `json:"data_contracts,omitempty"`
	Agents            []AgentProfile         `json:"agents,omitempty"`
	Policies          []Policy               `json:"policies,omitempty"`
	Rules             []Rule                 `json:"rules,omitempty"`
	Events            []EventContract        `json:"events,omitempty"`
	Activities        []Activity             `json:"activities,omitempty"`
	Orchestrations    []Orchestration        `json:"orchestrations,omitempty"`
	Requires          []string               `json:"requires,omitempty"`
	EOM               *EnterpriseModel       `json:"eom,omitempty"`
}

func (p Package) Validate() error {
	if strings.TrimSpace(p.ID) == "" {
		return fmt.Errorf("package id is required")
	}
	if strings.TrimSpace(p.Version) == "" {
		return fmt.Errorf("package version is required")
	}
	if len(p.Entities) == 0 {
		return fmt.Errorf("package %s has no entities", p.ID)
	}

	entities := map[string]Entity{}
	for _, e := range p.Entities {
		if strings.TrimSpace(e.Name) == "" {
			return fmt.Errorf("entity name is required")
		}
		if _, ok := entities[e.Name]; ok {
			return fmt.Errorf("duplicate entity %s", e.Name)
		}
		if len(e.States) == 0 {
			return fmt.Errorf("entity %s has no states", e.Name)
		}
		stateSet := map[string]bool{}
		for _, s := range e.States {
			if strings.TrimSpace(s) == "" {
				return fmt.Errorf("entity %s has empty state", e.Name)
			}
			if stateSet[s] {
				return fmt.Errorf("entity %s has duplicate state %s", e.Name, s)
			}
			stateSet[s] = true
		}
		if !stateSet[e.Initial] {
			return fmt.Errorf("entity %s initial state %q is not declared", e.Name, e.Initial)
		}
		attrs := map[string]bool{}
		for _, a := range e.Attributes {
			if a.Name == "" {
				return fmt.Errorf("entity %s has unnamed attribute", e.Name)
			}
			if attrs[a.Name] {
				return fmt.Errorf("entity %s has duplicate attribute %s", e.Name, a.Name)
			}
			attrs[a.Name] = true
		}
		for _, constraint := range e.Constraints {
			if err := erl.Validate(constraint); err != nil {
				return fmt.Errorf("entity %s constraint: %w", e.Name, err)
			}
		}
		entities[e.Name] = e
	}

	caps := map[string]bool{}
	for _, c := range p.Capabilities {
		if strings.TrimSpace(c.ID) == "" {
			return fmt.Errorf("capability id is required")
		}
		if caps[c.ID] {
			return fmt.Errorf("duplicate capability %s", c.ID)
		}
		caps[c.ID] = true
	}

	goals := map[string]Goal{}
	for _, g := range p.Goals {
		if strings.TrimSpace(g.ID) == "" || strings.TrimSpace(g.Name) == "" {
			return fmt.Errorf("goal id and name are required")
		}
		if _, ok := goals[g.ID]; ok {
			return fmt.Errorf("duplicate goal %s", g.ID)
		}
		if g.Capability != "" && !caps[g.Capability] {
			return fmt.Errorf("goal %s references unknown capability %s", g.ID, g.Capability)
		}
		goals[g.ID] = g
	}

	relations := map[string]bool{}
	for _, r := range p.Relations {
		if strings.TrimSpace(r.Name) == "" || strings.TrimSpace(r.From) == "" || strings.TrimSpace(r.To) == "" {
			return fmt.Errorf("relation name, from and to are required")
		}
		if relations[r.Name] {
			return fmt.Errorf("duplicate relation %s", r.Name)
		}
		relations[r.Name] = true
		if _, ok := entities[r.From]; !ok {
			return fmt.Errorf("relation %s references unknown from entity %s", r.Name, r.From)
		}
		if _, ok := entities[r.To]; !ok {
			return fmt.Errorf("relation %s references unknown to entity %s", r.Name, r.To)
		}
		if r.Cardinality != "" && r.Cardinality != "one" && r.Cardinality != "many" {
			return fmt.Errorf("relation %s has invalid cardinality %q", r.Name, r.Cardinality)
		}
	}

	metrics := map[string]bool{}
	for _, m := range p.Metrics {
		if strings.TrimSpace(m.ID) == "" || strings.TrimSpace(m.Name) == "" {
			return fmt.Errorf("metric id and name are required")
		}
		if metrics[m.ID] {
			return fmt.Errorf("duplicate metric %s", m.ID)
		}
		metrics[m.ID] = true
	}

	catalog := map[string]bool{}
	for _, c := range p.CapabilityCatalog {
		if strings.TrimSpace(c.ID) == "" || strings.TrimSpace(c.Name) == "" {
			return fmt.Errorf("capability catalog id and name are required")
		}
		if catalog[c.ID] {
			return fmt.Errorf("duplicate capability catalog entry %s", c.ID)
		}
		catalog[c.ID] = true
		if c.TargetLevel < 0 || c.TargetLevel > 5 {
			return fmt.Errorf("capability catalog %s target_level must be 0..5", c.ID)
		}
	}

	contracts := map[string]bool{}
	for _, d := range p.DataContracts {
		if strings.TrimSpace(d.ID) == "" || strings.TrimSpace(d.Name) == "" || strings.TrimSpace(d.SystemOfRecord) == "" {
			return fmt.Errorf("data contract id, name and system_of_record are required")
		}
		if contracts[d.ID] {
			return fmt.Errorf("duplicate data contract %s", d.ID)
		}
		contracts[d.ID] = true
		fields := map[string]bool{}
		for _, f := range d.Fields {
			if strings.TrimSpace(f.Name) == "" || strings.TrimSpace(f.Type) == "" {
				return fmt.Errorf("data contract %s has a field without name or type", d.ID)
			}
			if fields[f.Name] {
				return fmt.Errorf("data contract %s has duplicate field %s", d.ID, f.Name)
			}
			fields[f.Name] = true
		}
	}

	agents := map[string]bool{}
	for _, a := range p.Agents {
		if strings.TrimSpace(a.ID) == "" || strings.TrimSpace(a.Name) == "" {
			return fmt.Errorf("agent id and name are required")
		}
		if agents[a.ID] {
			return fmt.Errorf("duplicate agent %s", a.ID)
		}
		agents[a.ID] = true
		if a.MaxSteps < 0 || a.BudgetCents < 0 {
			return fmt.Errorf("agent %s max_steps and budget_cents must be non-negative", a.ID)
		}
	}

	policies := map[string]bool{}
	for _, pol := range p.Policies {
		if strings.TrimSpace(pol.ID) == "" || strings.TrimSpace(pol.Name) == "" {
			return fmt.Errorf("policy id and name are required")
		}
		if policies[pol.ID] {
			return fmt.Errorf("duplicate policy %s", pol.ID)
		}
		policies[pol.ID] = true
		if pol.Effect != "allow" && pol.Effect != "deny" {
			return fmt.Errorf("policy %s effect must be allow or deny", pol.ID)
		}
		if pol.MinTrust < 0 || pol.MinTrust > 100 {
			return fmt.Errorf("policy %s min_trust must be 0..100", pol.ID)
		}
	}

	commands := map[string]Command{}
	for _, c := range p.Commands {
		if strings.TrimSpace(c.Name) == "" {
			return fmt.Errorf("command name is required")
		}
		if _, ok := commands[c.Name]; ok {
			return fmt.Errorf("duplicate command %s", c.Name)
		}
		e, ok := entities[c.Entity]
		if !ok {
			return fmt.Errorf("command %s references unknown entity %s", c.Name, c.Entity)
		}
		states := map[string]bool{}
		for _, s := range e.States {
			states[s] = true
		}
		if len(c.From) == 0 {
			return fmt.Errorf("command %s has no from state", c.Name)
		}
		for _, s := range c.From {
			if !states[s] {
				return fmt.Errorf("command %s has unknown from state %s", c.Name, s)
			}
		}
		if !states[c.To] {
			return fmt.Errorf("command %s has unknown to state %s", c.Name, c.To)
		}
		if c.Capability != "" && !caps[c.Capability] {
			return fmt.Errorf("command %s references unknown capability %s", c.Name, c.Capability)
		}
		for _, pre := range c.Preconditions {
			if err := erl.Validate(pre); err != nil {
				return fmt.Errorf("command %s precondition: %w", c.Name, err)
			}
		}
		commands[c.Name] = c
	}

	rules := map[string]bool{}
	ruleIDs := map[string]bool{}
	for _, r := range p.Rules {
		if strings.TrimSpace(r.ID) == "" || strings.TrimSpace(r.Name) == "" {
			return fmt.Errorf("rule id and name are required")
		}
		if rules[r.ID] {
			return fmt.Errorf("duplicate rule %s", r.ID)
		}
		rules[r.ID] = true
		switch r.Kind {
		case "constraint", "precondition", "guard":
		default:
			return fmt.Errorf("rule %s has unknown kind %q", r.ID, r.Kind)
		}
		effect := r.Effect
		if effect == "" {
			effect = "deny"
		}
		if effect != "allow" && effect != "deny" && effect != "require" {
			return fmt.Errorf("rule %s has unknown effect %q", r.ID, r.Effect)
		}
		if r.Entity != "" {
			if _, ok := entities[r.Entity]; !ok {
				return fmt.Errorf("rule %s references unknown entity %s", r.ID, r.Entity)
			}
		}
		if r.Command != "" {
			cmd, ok := commands[r.Command]
			if !ok {
				return fmt.Errorf("rule %s references unknown command %s", r.ID, r.Command)
			}
			if r.Entity != "" && cmd.Entity != r.Entity {
				return fmt.Errorf("rule %s entity %s does not match command entity %s", r.ID, r.Entity, cmd.Entity)
			}
		}
		if err := erl.Validate(r.Expression); err != nil {
			return fmt.Errorf("rule %s expression: %w", r.ID, err)
		}
		ruleIDs[r.ID] = true
	}

	events := map[string]bool{}
	for _, ev := range p.Events {
		if strings.TrimSpace(ev.ID) == "" || strings.TrimSpace(ev.Name) == "" || strings.TrimSpace(ev.Type) == "" {
			return fmt.Errorf("event id, name and type are required")
		}
		if events[ev.ID] {
			return fmt.Errorf("duplicate event contract %s", ev.ID)
		}
		events[ev.ID] = true
		entityName := ev.Entity
		if ev.Command != "" {
			cmd, ok := commands[ev.Command]
			if !ok {
				return fmt.Errorf("event %s references unknown command %s", ev.ID, ev.Command)
			}
			if entityName == "" {
				entityName = cmd.Entity
			} else if cmd.Entity != entityName {
				return fmt.Errorf("event %s entity %s does not match command entity %s", ev.ID, entityName, cmd.Entity)
			}
		}
		if entityName == "" {
			return fmt.Errorf("event %s has no entity or command", ev.ID)
		}
		e, ok := entities[entityName]
		if !ok {
			return fmt.Errorf("event %s references unknown entity %s", ev.ID, entityName)
		}
		attrSet := map[string]bool{}
		for _, a := range e.Attributes {
			attrSet[a.Name] = true
		}
		for _, field := range ev.RequiredFields {
			if !attrSet[field] {
				return fmt.Errorf("event %s required field %s is not an attribute of %s", ev.ID, field, entityName)
			}
		}
	}

	activities := map[string]bool{}
	for _, a := range p.Activities {
		if strings.TrimSpace(a.ID) == "" || strings.TrimSpace(a.Name) == "" {
			return fmt.Errorf("activity id and name are required")
		}
		if activities[a.ID] {
			return fmt.Errorf("duplicate activity %s", a.ID)
		}
		activities[a.ID] = true
		if a.Goal == "" {
			return fmt.Errorf("activity %s has no goal", a.ID)
		}
		if _, ok := goals[a.Goal]; !ok {
			return fmt.Errorf("activity %s references unknown goal %s", a.ID, a.Goal)
		}
		if a.Capability == "" || !caps[a.Capability] {
			return fmt.Errorf("activity %s references unknown capability %s", a.ID, a.Capability)
		}
		if a.Condition != "" {
			if err := erl.Validate(a.Condition); err != nil {
				return fmt.Errorf("activity %s condition: %w", a.ID, err)
			}
		}
		for _, dep := range a.DependsOn {
			if !activities[dep] {
				return fmt.Errorf("activity %s depends on unknown activity %s", a.ID, dep)
			}
		}
		taskIDs := map[string]bool{}
		for _, task := range a.Tasks {
			if strings.TrimSpace(task.ID) == "" || strings.TrimSpace(task.Name) == "" {
				return fmt.Errorf("activity %s has a task without id or name", a.ID)
			}
			if taskIDs[task.ID] {
				return fmt.Errorf("activity %s has duplicate task %s", a.ID, task.ID)
			}
			taskIDs[task.ID] = true
			if task.Capability == "" || !caps[task.Capability] {
				return fmt.Errorf("activity %s task %s references unknown capability %s", a.ID, task.ID, task.Capability)
			}
			for _, dep := range task.DependsOn {
				if !taskIDs[dep] {
					return fmt.Errorf("activity %s task %s depends on unknown task %s", a.ID, task.ID, dep)
				}
			}
		}
	}

	orchestrations := map[string]bool{}
	for _, o := range p.Orchestrations {
		if strings.TrimSpace(o.ID) == "" || strings.TrimSpace(o.Name) == "" {
			return fmt.Errorf("orchestration id and name are required")
		}
		if orchestrations[o.ID] {
			return fmt.Errorf("duplicate orchestration %s", o.ID)
		}
		orchestrations[o.ID] = true
		if _, ok := goals[o.Goal]; !ok {
			return fmt.Errorf("orchestration %s references unknown goal %s", o.ID, o.Goal)
		}
		switch o.Mode {
		case "sequential", "parallel", "conditional":
		default:
			return fmt.Errorf("orchestration %s has unknown mode %q", o.ID, o.Mode)
		}
		if len(o.Activities) == 0 {
			return fmt.Errorf("orchestration %s has no activities", o.ID)
		}
		for _, id := range o.Activities {
			if !activities[id] {
				return fmt.Errorf("orchestration %s references unknown activity %s", o.ID, id)
			}
		}
	}

	workspaces := map[string]bool{}
	for _, w := range p.Workspaces {
		if strings.TrimSpace(w.ID) == "" {
			return fmt.Errorf("workspace id is required")
		}
		if workspaces[w.ID] {
			return fmt.Errorf("duplicate workspace %s", w.ID)
		}
		workspaces[w.ID] = true
		e, ok := entities[w.Entity]
		if !ok {
			return fmt.Errorf("workspace %s references unknown entity %s", w.ID, w.Entity)
		}
		if len(w.Roles) == 0 {
			return fmt.Errorf("workspace %s has no role", w.ID)
		}
		if w.Kind != "" && !validWorkspaceKind(w.Kind) {
			return fmt.Errorf("workspace %s has unknown kind %s", w.ID, w.Kind)
		}
		attrSet := map[string]bool{"state": true}
		for _, a := range e.Attributes {
			attrSet[a.Name] = true
		}
		for _, f := range w.Fields {
			if !attrSet[f] {
				return fmt.Errorf("workspace %s references unknown field %s", w.ID, f)
			}
		}
		for _, a := range w.Actions {
			cmd, ok := commands[a.Name]
			if !ok || cmd.Entity != w.Entity {
				return fmt.Errorf("workspace %s references unknown action %s", w.ID, a.Name)
			}
		}
		sectionIDs := map[string]bool{}
		for _, s := range w.Sections {
			if strings.TrimSpace(s.ID) == "" || strings.TrimSpace(s.Title) == "" {
				return fmt.Errorf("workspace %s section id and title are required", w.ID)
			}
			if sectionIDs[s.ID] {
				return fmt.Errorf("workspace %s duplicate section %s", w.ID, s.ID)
			}
			sectionIDs[s.ID] = true
			switch s.Type {
			case "list", "detail", "form", "metric", "timeline", "actions":
			default:
				return fmt.Errorf("workspace %s section %s has unknown type %s", w.ID, s.ID, s.Type)
			}
			for _, f := range s.Fields {
				if !attrSet[f] {
					return fmt.Errorf("workspace %s section %s references unknown field %s", w.ID, s.ID, f)
				}
			}
			for _, action := range s.Actions {
				found := false
				for _, a := range w.Actions {
					if a.Name == action {
						found = true
						break
					}
				}
				if !found {
					return fmt.Errorf("workspace %s section %s references action %s outside the workspace", w.ID, s.ID, action)
				}
			}
		}
	}
	if p.EOM != nil {
		if err := p.EOM.Validate(p); err != nil {
			return err
		}
	}
	return nil
}

func (p Package) Entity(name string) (Entity, bool) {
	for _, e := range p.Entities {
		if e.Name == name {
			return e, true
		}
	}
	return Entity{}, false
}

func (p Package) Command(entity, name string) (Command, bool) {
	for _, c := range p.Commands {
		if c.Entity == entity && c.Name == name {
			return c, true
		}
	}
	return Command{}, false
}

func validWorkspaceKind(kind string) bool {
	switch kind {
	case "executive", "manager", "employee", "agent", "capability", "model_studio", "operations", "governance":
		return true
	}
	return false
}
