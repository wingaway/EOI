package model

import (
	"fmt"
	"strings"

	"eoi/internal/erl"
	"eoi/internal/kernel"
)

// runModelTests executes deterministic structural tests. The compiler stage is
// only "passed" when every generated test actually returns passed; descriptors
// alone are not evidence.
func runModelTests(pkg kernel.Package) ([]TestResult, error) {
	tests := generateModelTests(pkg)
	results := make([]TestResult, 0, len(tests))
	for _, test := range tests {
		if err := runModelTest(pkg, test); err != nil {
			results = append(results, TestResult{TestID: test.ID, Kind: test.Kind, Target: test.Target, Status: "failed", Detail: err.Error()})
			return results, fmt.Errorf("%s: %w", test.ID, err)
		}
		results = append(results, TestResult{TestID: test.ID, Kind: test.Kind, Target: test.Target, Status: "passed", Detail: test.Description})
	}
	return results, nil
}

func runModelTest(pkg kernel.Package, test ModelTest) error {
	switch test.Kind {
	case "entity":
		return testEntity(pkg, test.Target)
	case "command":
		return testCommand(pkg, test.Target)
	case "metric":
		return testMetric(pkg, test.Target)
	case "policy":
		return testPolicy(pkg, test.Target)
	case "workspace":
		return testWorkspace(pkg, test.Target)
	case "rule":
		return testRule(pkg, test.Target)
	case "event":
		return testEvent(pkg, test.Target)
	case "activity":
		return testActivity(pkg, test.Target)
	case "orchestration":
		return testOrchestration(pkg, test.Target)
	case "eom":
		if pkg.EOM == nil {
			return fmt.Errorf("EOM test without an EOM")
		}
		return pkg.EOM.Validate(pkg)
	default:
		return fmt.Errorf("unknown test kind %s", test.Kind)
	}
}

func testEntity(pkg kernel.Package, name string) error {
	e, ok := pkg.Entity(name)
	if !ok {
		return fmt.Errorf("entity %s not found", name)
	}
	if e.Initial == "" {
		return fmt.Errorf("entity %s has no initial state", name)
	}
	stateSet := map[string]bool{}
	for _, s := range e.States {
		stateSet[s] = true
	}
	if !stateSet[e.Initial] {
		return fmt.Errorf("entity %s initial state %s is not declared", name, e.Initial)
	}
	// Execute the declared state machine as a graph. A state that cannot be
	// reached from the initial state is not a documentation issue: no command
	// can ever produce it, so a transition or a command is missing. Entities
	// without commands are master-data objects whose lifecycle is owned by an
	// external system; they are checked by the data-contract stage instead.
	hasCommand := false
	for _, cmd := range pkg.Commands {
		if cmd.Entity == name {
			hasCommand = true
			break
		}
	}
	if !hasCommand {
		return nil
	}
	reachable := map[string]bool{e.Initial: true}
	changed := true
	for changed {
		changed = false
		for _, cmd := range pkg.Commands {
			if cmd.Entity != name {
				continue
			}
			for _, from := range cmd.From {
				if reachable[from] && !reachable[cmd.To] {
					reachable[cmd.To] = true
					changed = true
				}
			}
		}
	}
	// A declared state with no inbound command may be a historical or
	// externally managed state; it is not automatically a failure. A command
	// whose source state can never be reached is a dead transition and is.
	for _, cmd := range pkg.Commands {
		if cmd.Entity != name {
			continue
		}
		for _, from := range cmd.From {
			if !reachable[from] {
				return fmt.Errorf("entity %s command %s starts from unreachable state %s", name, cmd.Name, from)
			}
		}
	}
	return nil
}

func testCommand(pkg kernel.Package, name string) error {
	for _, cmd := range pkg.Commands {
		if cmd.Name != name {
			continue
		}
		if cmd.Permission == "" {
			return fmt.Errorf("command %s has no permission", name)
		}
		e, ok := pkg.Entity(cmd.Entity)
		if !ok {
			return fmt.Errorf("command %s references unknown entity %s", name, cmd.Entity)
		}
		stateSet := map[string]bool{}
		for _, s := range e.States {
			stateSet[s] = true
		}
		if len(cmd.From) == 0 {
			return fmt.Errorf("command %s has no from state", name)
		}
		for _, from := range cmd.From {
			if !stateSet[from] {
				return fmt.Errorf("command %s has unknown from state %s", name, from)
			}
		}
		if !stateSet[cmd.To] {
			return fmt.Errorf("command %s has unknown to state %s", name, cmd.To)
		}
		if cmd.Risk != "" && !validRisk(cmd.Risk) {
			return fmt.Errorf("command %s has unknown risk %s", name, cmd.Risk)
		}
		return nil
	}
	return fmt.Errorf("command %s not found", name)
}

func testMetric(pkg kernel.Package, id string) error {
	for _, m := range pkg.Metrics {
		if m.ID == id {
			if m.Name == "" {
				return fmt.Errorf("metric %s has no name", id)
			}
			return nil
		}
	}
	return fmt.Errorf("metric %s not found", id)
}

func testPolicy(pkg kernel.Package, id string) error {
	for _, p := range pkg.Policies {
		if p.ID != id {
			continue
		}
		if p.Effect != "allow" && p.Effect != "deny" {
			return fmt.Errorf("policy %s has invalid effect", id)
		}
		for _, perm := range p.Permissions {
			if perm == "*" || perm == "*:*" {
				return fmt.Errorf("policy %s uses wildcard permission", id)
			}
		}
		return nil
	}
	return fmt.Errorf("policy %s not found", id)
}

func testWorkspace(pkg kernel.Package, id string) error {
	for _, w := range pkg.Workspaces {
		if w.ID != id {
			continue
		}
		e, ok := pkg.Entity(w.Entity)
		if !ok {
			return fmt.Errorf("workspace %s references unknown entity %s", id, w.Entity)
		}
		fields := map[string]bool{"state": true}
		for _, a := range e.Attributes {
			fields[a.Name] = true
		}
		for _, f := range w.Fields {
			if !fields[f] {
				return fmt.Errorf("workspace %s references unknown field %s", id, f)
			}
		}
		for _, action := range w.Actions {
			cmd, ok := pkg.Command(e.Name, action.Name)
			if !ok {
				return fmt.Errorf("workspace %s references unknown action %s", id, action.Name)
			}
			if cmd.Entity != w.Entity {
				return fmt.Errorf("workspace %s action %s targets another entity", id, action.Name)
			}
		}
		return nil
	}
	return fmt.Errorf("workspace %s not found", id)
}

func testRule(pkg kernel.Package, id string) error {
	for _, r := range pkg.Rules {
		if r.ID != id {
			continue
		}
		if err := erl.Validate(r.Expression); err != nil {
			return err
		}
		if r.Entity != "" {
			if _, ok := pkg.Entity(r.Entity); !ok {
				return fmt.Errorf("rule %s unknown entity %s", id, r.Entity)
			}
		}
		if r.Command != "" {
			if _, ok := pkg.Command("", r.Command); !ok {
				// Command(entity, name) requires an entity; search by name.
				found := false
				for _, c := range pkg.Commands {
					if c.Name == r.Command {
						found = true
						break
					}
				}
				if !found {
					return fmt.Errorf("rule %s unknown command %s", id, r.Command)
				}
			}
		}
		return nil
	}
	return fmt.Errorf("rule %s not found", id)
}

func testEvent(pkg kernel.Package, id string) error {
	for _, ev := range pkg.Events {
		if ev.ID != id {
			continue
		}
		if ev.Type == "" {
			return fmt.Errorf("event %s has no type", id)
		}
		entity := ev.Entity
		if entity == "" && ev.Command != "" {
			for _, c := range pkg.Commands {
				if c.Name == ev.Command {
					entity = c.Entity
				}
			}
		}
		if entity == "" {
			return fmt.Errorf("event %s has no entity", id)
		}
		e, ok := pkg.Entity(entity)
		if !ok {
			return fmt.Errorf("event %s unknown entity %s", id, entity)
		}
		fields := map[string]bool{}
		for _, a := range e.Attributes {
			fields[a.Name] = true
		}
		for _, f := range ev.RequiredFields {
			if !fields[f] {
				return fmt.Errorf("event %s required field %s not in %s", id, f, entity)
			}
		}
		return nil
	}
	return fmt.Errorf("event %s not found", id)
}

func testActivity(pkg kernel.Package, id string) error {
	for _, a := range pkg.Activities {
		if a.ID != id {
			continue
		}
		if a.Goal == "" || a.Capability == "" {
			return fmt.Errorf("activity %s missing goal or capability", id)
		}
		if err := validateActivityDAG(pkg, a); err != nil {
			return err
		}
		return nil
	}
	return fmt.Errorf("activity %s not found", id)
}

func testOrchestration(pkg kernel.Package, id string) error {
	for _, o := range pkg.Orchestrations {
		if o.ID != id {
			continue
		}
		switch o.Mode {
		case "sequential", "parallel", "conditional":
		default:
			return fmt.Errorf("orchestration %s has unknown mode %q", id, o.Mode)
		}
		for _, aid := range o.Activities {
			found := false
			for _, a := range pkg.Activities {
				if a.ID == aid {
					found = true
				}
			}
			if !found {
				return fmt.Errorf("orchestration %s references unknown activity %s", id, aid)
			}
		}
		return nil
	}
	return fmt.Errorf("orchestration %s not found", id)
}

func exprSummary(expr string) string {
	return strings.TrimSpace(expr)
}
