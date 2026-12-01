package generator

import (
	"encoding/json"
	"fmt"

	"eoi/internal/kernel"
)

type Mutation string

const (
	MutationDanglingCommand       Mutation = "dangling_command"
	MutationUnknownState          Mutation = "unknown_state"
	MutationDuplicateEntity       Mutation = "duplicate_entity"
	MutationDuplicateCommand      Mutation = "duplicate_command"
	MutationBadRule               Mutation = "bad_rule"
	MutationWorkspaceUnknownField Mutation = "workspace_unknown_field"
	MutationEventUnknownField     Mutation = "event_unknown_field"
)

var InvalidMutations = []Mutation{
	MutationDanglingCommand,
	MutationUnknownState,
	MutationDuplicateEntity,
	MutationDuplicateCommand,
	MutationBadRule,
	MutationWorkspaceUnknownField,
	MutationEventUnknownField,
}

// Mutate applies one deterministic, known-invalid mutation. The resulting
// package must be rejected by the kernel validator or compiler; this is the
// mutation side of the falsifier suite.
func Mutate(pkg kernel.Package, mutation Mutation) (kernel.Package, error) {
	next, err := clone(pkg)
	if err != nil {
		return kernel.Package{}, err
	}
	switch mutation {
	case MutationDanglingCommand:
		if len(next.Commands) == 0 {
			return kernel.Package{}, fmt.Errorf("mutation %s needs a command", mutation)
		}
		next.Commands[0].Entity = "MissingEntity"
	case MutationUnknownState:
		if len(next.Commands) == 0 {
			return kernel.Package{}, fmt.Errorf("mutation %s needs a command", mutation)
		}
		next.Commands[0].To = "missing_state"
	case MutationDuplicateEntity:
		if len(next.Entities) == 0 {
			return kernel.Package{}, fmt.Errorf("mutation %s needs an entity", mutation)
		}
		next.Entities = append(next.Entities, next.Entities[0])
	case MutationDuplicateCommand:
		if len(next.Commands) == 0 {
			return kernel.Package{}, fmt.Errorf("mutation %s needs a command", mutation)
		}
		next.Commands = append(next.Commands, next.Commands[0])
	case MutationBadRule:
		if len(next.Rules) == 0 {
			return kernel.Package{}, fmt.Errorf("mutation %s needs a rule", mutation)
		}
		next.Rules[0].Expression = "self.amount >"
	case MutationWorkspaceUnknownField:
		if len(next.Workspaces) == 0 {
			return kernel.Package{}, fmt.Errorf("mutation %s needs a workspace", mutation)
		}
		next.Workspaces[0].Fields = append(next.Workspaces[0].Fields, "missing_field")
	case MutationEventUnknownField:
		if len(next.Events) == 0 {
			return kernel.Package{}, fmt.Errorf("mutation %s needs an event", mutation)
		}
		next.Events[0].RequiredFields = append(next.Events[0].RequiredFields, "missing_field")
	default:
		return kernel.Package{}, fmt.Errorf("unknown mutation %q", mutation)
	}
	return next, nil
}

// AddOptionalAttribute is a valid, additive mutation used to prove the
// generator distinguishes invalid from valid evolution.
func AddOptionalAttribute(pkg kernel.Package, index int) (kernel.Package, error) {
	next, err := clone(pkg)
	if err != nil {
		return kernel.Package{}, err
	}
	if index < 0 || index >= len(next.Entities) {
		return kernel.Package{}, fmt.Errorf("entity index %d out of range", index)
	}
	next.Entities[index].Attributes = append(next.Entities[index].Attributes, kernel.Attribute{
		Name: "optional_note", Type: "string",
	})
	return next, nil
}

func clone(pkg kernel.Package) (kernel.Package, error) {
	raw, err := json.Marshal(pkg)
	if err != nil {
		return kernel.Package{}, err
	}
	var next kernel.Package
	if err := json.Unmarshal(raw, &next); err != nil {
		return kernel.Package{}, err
	}
	return next, nil
}
