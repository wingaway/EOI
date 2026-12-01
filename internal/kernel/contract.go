package kernel

import (
	"errors"
	"fmt"
	"strings"
)

// ErrContract marks an event-contract violation. It is separate from a rule
// violation: rules decide whether a transition is allowed, contracts decide
// whether the transition produced the evidence the model requires.
var ErrContract = errors.New("event contract violated")

type ContractViolation struct {
	ContractID string
	Entity     string
	Command    string
	Field      string
	Message    string
}

func (v *ContractViolation) Error() string {
	if v.Field != "" {
		return fmt.Sprintf("event contract %s: required field %s: %s", v.ContractID, v.Field, v.Message)
	}
	return fmt.Sprintf("event contract %s: %s", v.ContractID, v.Message)
}

func (v *ContractViolation) Unwrap() error { return ErrContract }

// ValidateEventContract applies the most specific event contract for an
// entity/command pair. fields is the union of instance attributes and command
// attributes; evidenceProvided says whether the execution produced evidence.
// A package without an event contract passes: contracts are opt-in model
// declarations, while verify reports missing contracts as a completeness gap.
func (p Package) ValidateEventContract(entity, command string, fields map[string]any, evidenceProvided bool) error {
	contract, ok := p.EventContractFor(entity, command)
	if !ok {
		return nil
	}
	for _, field := range contract.RequiredFields {
		value, exists := fields[field]
		if !exists || emptyValue(value) {
			return &ContractViolation{
				ContractID: contract.ID, Entity: entity, Command: command,
				Field: field, Message: "missing or empty in command attributes",
			}
		}
	}
	if contract.EvidenceRequired && !evidenceProvided {
		return &ContractViolation{
			ContractID: contract.ID, Entity: entity, Command: command,
			Message: "evidence is required",
		}
	}
	return nil
}

func emptyValue(value any) bool {
	switch v := value.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(v) == ""
	case []any:
		return len(v) == 0
	case []string:
		return len(v) == 0
	case map[string]any:
		return len(v) == 0
	default:
		return false
	}
}
