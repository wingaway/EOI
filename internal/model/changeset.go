package model

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"eoi/internal/kernel"
)

// ChangeOp is one JSON-Pointer mutation against a compiled package. It is
// deliberately generic so a change can touch structure, behavior, operations
// or EOM provenance without adding a new bespoke "model edit" endpoint for
// every object type.
type ChangeOp struct {
	Op    string          `json:"op"`
	Path  string          `json:"path"`
	Value json.RawMessage `json:"value,omitempty"`
}

// ChangeSet is the unit of enterprise-model evolution. It carries intent,
// author and the complete set of package mutations; publishing still requires
// compilation, diff, migration plan and human approval.
type ChangeSet struct {
	ID            string     `json:"id"`
	Rationale     string     `json:"rationale,omitempty"`
	Author        string     `json:"author,omitempty"`
	TargetVersion string     `json:"target_version,omitempty"`
	Changes       []ChangeOp `json:"changes"`
}

// MigrationStep is one operator-visible action required to move instances from
// one model version to the next. It is intentionally conservative: a field
// type change or removal requires review even if the compiler accepts it.
type MigrationStep struct {
	Kind     string `json:"kind"`
	Name     string `json:"name,omitempty"`
	Entity   string `json:"entity,omitempty"`
	Field    string `json:"field,omitempty"`
	FromType string `json:"from_type,omitempty"`
	ToType   string `json:"to_type,omitempty"`
	Default  any    `json:"default,omitempty"`
	Required bool   `json:"required,omitempty"`
	Detail   string `json:"detail,omitempty"`
}

// MigrationPlan is produced before a ChangeSet is applied to production. It
// records what changed, what is breaking, and whether historical instances must
// be replayed or re-pinned.
type MigrationPlan struct {
	From           string          `json:"from"`
	To             string          `json:"to"`
	ReviewRequired bool            `json:"review_required"`
	ReplayRequired bool            `json:"replay_required"`
	Breaking       []string        `json:"breaking,omitempty"`
	Steps          []MigrationStep `json:"steps"`
	Impact         Impact          `json:"impact"`
}

// ChangeSetResult is the complete evidence bundle for one proposed evolution.
type ChangeSetResult struct {
	Package     kernel.Package `json:"package"`
	Compilation *Compilation   `json:"compilation,omitempty"`
	Diff        Diff           `json:"diff"`
	Migration   MigrationPlan  `json:"migration"`
}

// ApplyToPackage mutates a package through JSON Pointer operations and returns
// a new in-memory package. It does not compile; callers use ApplyChangeSet for
// the full gate.
func ApplyToPackage(base kernel.Package, changes ChangeSet) (kernel.Package, error) {
	if strings.TrimSpace(changes.ID) == "" {
		return kernel.Package{}, fmt.Errorf("change set id is required")
	}
	if len(changes.Changes) == 0 {
		return kernel.Package{}, fmt.Errorf("change set %s has no changes", changes.ID)
	}
	raw, err := json.Marshal(base)
	if err != nil {
		return kernel.Package{}, err
	}
	var root any
	if err := json.Unmarshal(raw, &root); err != nil {
		return kernel.Package{}, err
	}
	for _, change := range changes.Changes {
		if change.Op != "add" && change.Op != "replace" && change.Op != "remove" {
			return kernel.Package{}, fmt.Errorf("change %s: unsupported op %q", change.Path, change.Op)
		}
		var value any
		if change.Op != "remove" && len(change.Value) > 0 {
			if err := json.Unmarshal(change.Value, &value); err != nil {
				return kernel.Package{}, fmt.Errorf("change %s: invalid value: %w", change.Path, err)
			}
		}
		root, err = applyPointer(root, change.Op, change.Path, value)
		if err != nil {
			return kernel.Package{}, fmt.Errorf("change %s: %w", change.Path, err)
		}
	}
	encoded, err := json.Marshal(root)
	if err != nil {
		return kernel.Package{}, err
	}
	var next kernel.Package
	if err := json.Unmarshal(encoded, &next); err != nil {
		return kernel.Package{}, fmt.Errorf("decoded package is invalid: %w", err)
	}
	if strings.TrimSpace(changes.TargetVersion) != "" {
		next.Version = changes.TargetVersion
	}
	if next.Version == base.Version {
		next.Version = nextMinorVersion(base.Version)
	}
	if err := next.Validate(); err != nil {
		return kernel.Package{}, err
	}
	return next, nil
}

// ApplyChangeSet applies, compiles, diffs and produces a migration plan. A
// failed compile returns the report but no next package, so callers cannot
// accidentally persist an invalid model.
func ApplyChangeSet(base kernel.Package, changes ChangeSet) (ChangeSetResult, error) {
	result := ChangeSetResult{}
	next, err := ApplyToPackage(base, changes)
	if err != nil {
		return result, err
	}
	report, err := CompileDetailed(next)
	result.Compilation = report
	if err != nil {
		return result, err
	}
	result.Package = next
	result.Diff = DiffPackages(base, next)
	result.Migration = PlanMigration(base, next, result.Diff)
	return result, nil
}

// PlanMigration turns a package diff into an operator plan. It does not mutate
// data; the PostgreSQL runtime executes the re-pin step only after approval.
func PlanMigration(base, next kernel.Package, diff Diff) MigrationPlan {
	plan := MigrationPlan{
		From: base.Version, To: next.Version, Steps: MigrationSteps(base, next),
		Impact: ImpactOf(base, next, diff),
	}
	for _, step := range plan.Steps {
		switch step.Kind {
		case "entity_removed", "field_removed", "field_type_changed", "required_changed", "initial_state_changed":
			plan.ReplayRequired = true
			plan.Breaking = append(plan.Breaking, step.Kind+":"+step.Entity+":"+step.Field)
		case "command_changed", "state_removed":
			plan.ReviewRequired = true
		}
	}
	if len(plan.Steps) > 0 {
		plan.ReviewRequired = true
	}
	// Goals, metrics, workspaces and policies do not change instance data, but
	// a model change still needs an operator-visible step. Fall back to the
	// package diff when no entity-level step was produced.
	if len(plan.Steps) == 0 {
		for _, change := range diff.Changes {
			plan.Steps = append(plan.Steps, MigrationStep{
				Kind: change.Kind + "_changed", Name: change.Name, Detail: change.Change,
			})
		}
		plan.ReviewRequired = len(plan.Steps) > 0
	}
	plan.Breaking = uniqueValues(plan.Breaking)
	return plan
}

func nextMinorVersion(version string) string {
	parts := strings.Split(strings.TrimPrefix(strings.TrimSpace(version), "v"), ".")
	if len(parts) < 2 {
		return "0.1.0"
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return "0.1.0"
	}
	return fmt.Sprintf("%d.%d.0", major, minor+1)
}

func uniqueValues(values []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

func applyPointer(root any, op, path string, value any) (any, error) {
	if path == "" || path == "/" {
		switch op {
		case "replace", "add":
			return value, nil
		case "remove":
			return nil, fmt.Errorf("cannot remove document root")
		}
	}
	if !strings.HasPrefix(path, "/") {
		return nil, fmt.Errorf("path must start with /")
	}
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	for i := range parts {
		parts[i] = strings.ReplaceAll(strings.ReplaceAll(parts[i], "~1", "/"), "~0", "~")
	}
	return applyAt(root, op, parts, value)
}

func applyAt(node any, op string, parts []string, value any) (any, error) {
	if len(parts) == 0 {
		if op == "remove" {
			return nil, fmt.Errorf("cannot remove document root")
		}
		return value, nil
	}
	key := parts[0]
	switch container := node.(type) {
	case map[string]any:
		if len(parts) == 1 {
			switch op {
			case "add":
				container[key] = value
			case "replace":
				if _, ok := container[key]; !ok {
					return nil, fmt.Errorf("path key %s not found", key)
				}
				container[key] = value
			case "remove":
				if _, ok := container[key]; !ok {
					return nil, fmt.Errorf("path key %s not found", key)
				}
				delete(container, key)
			}
			return container, nil
		}
		child, ok := container[key]
		if !ok {
			if op == "add" {
				child = map[string]any{}
			} else {
				return nil, fmt.Errorf("path key %s not found", key)
			}
		}
		next, err := applyAt(child, op, parts[1:], value)
		if err != nil {
			return nil, err
		}
		container[key] = next
		return container, nil
	case []any:
		if key == "-" {
			if op != "add" {
				return nil, fmt.Errorf("'-' is only valid for add")
			}
			return append(container, value), nil
		}
		index, err := strconv.Atoi(key)
		if err != nil || index < 0 || index > len(container) {
			return nil, fmt.Errorf("invalid array index %s", key)
		}
		if len(parts) == 1 {
			switch op {
			case "add":
				if index == len(container) {
					return append(container, value), nil
				}
				container = append(container, nil)
				copy(container[index+1:], container[index:])
				container[index] = value
			case "replace":
				if index >= len(container) {
					return nil, fmt.Errorf("array index %d out of range", index)
				}
				container[index] = value
			case "remove":
				if index >= len(container) {
					return nil, fmt.Errorf("array index %d out of range", index)
				}
				container = append(container[:index], container[index+1:]...)
			}
			return container, nil
		}
		if index >= len(container) {
			return nil, fmt.Errorf("array index %d out of range", index)
		}
		next, err := applyAt(container[index], op, parts[1:], value)
		if err != nil {
			return nil, err
		}
		container[index] = next
		return container, nil
	default:
		return nil, fmt.Errorf("cannot traverse %T at %s", node, key)
	}
}
