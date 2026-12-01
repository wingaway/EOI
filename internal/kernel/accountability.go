package kernel

import (
	"fmt"
	"strings"
	"time"
)

// AccountabilityAssignment is the explicit responsibility matrix for one
// capability. A single "owner" string is not enough: quality, change approval,
// outcome and authorization can sit with different people, and the person who
// executes is deliberately not allowed to be the only accountable party.
type AccountabilityAssignment struct {
	ID                 string    `json:"id"`
	TenantID           string    `json:"tenant_id,omitempty"`
	Capability         string    `json:"capability"`
	OwnerID            string    `json:"owner_id"`
	QualityOwner       string    `json:"quality_owner,omitempty"`
	ChangeApprover     string    `json:"change_approver,omitempty"`
	OutcomeOwner       string    `json:"outcome_owner,omitempty"`
	AuthorizationOwner string    `json:"authorization_owner,omitempty"`
	EffectiveFrom      time.Time `json:"effective_from,omitempty"`
	EffectiveTo        time.Time `json:"effective_to,omitempty"`
	Source             string    `json:"source,omitempty"`
}

func (a AccountabilityAssignment) Validate() error {
	if strings.TrimSpace(a.ID) == "" || strings.TrimSpace(a.Capability) == "" {
		return fmt.Errorf("accountability: id and capability are required")
	}
	if err := validateHumanAccountable("owner", a.OwnerID); err != nil {
		return err
	}
	for _, item := range []struct {
		name  string
		value string
	}{
		{"quality_owner", a.QualityOwner},
		{"change_approver", a.ChangeApprover},
		{"outcome_owner", a.OutcomeOwner},
		{"authorization_owner", a.AuthorizationOwner},
	} {
		if strings.TrimSpace(item.value) == "" {
			continue
		}
		if err := validateHumanAccountable(item.name, item.value); err != nil {
			return err
		}
	}
	if !a.EffectiveFrom.IsZero() && !a.EffectiveTo.IsZero() && a.EffectiveTo.Before(a.EffectiveFrom) {
		return fmt.Errorf("accountability: effective_to precedes effective_from")
	}
	return nil
}

// ActiveAt is used by portfolio and execution views so an expired assignment is
// visible as missing responsibility rather than silently reused.
func (a AccountabilityAssignment) ActiveAt(at time.Time) bool {
	if !a.EffectiveFrom.IsZero() && at.Before(a.EffectiveFrom) {
		return false
	}
	if !a.EffectiveTo.IsZero() && at.After(a.EffectiveTo) {
		return false
	}
	return true
}

func validateHumanAccountable(field, value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return fmt.Errorf("accountability: %s is required", field)
	}
	lower := strings.ToLower(value)
	for _, prefix := range []string{"agent:", "bot:", "service:", "system:", "llm:"} {
		if strings.HasPrefix(lower, prefix) {
			return fmt.Errorf("accountability: %s must be a natural person, not %s", field, value)
		}
	}
	if strings.HasPrefix(lower, "human:") && strings.TrimSpace(value[len("human:"):]) == "" {
		return fmt.Errorf("accountability: %s human id is empty", field)
	}
	return nil
}
