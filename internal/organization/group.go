package organization

import (
	"fmt"
	"strings"
	"time"
)

// LegalEntity is a separately incorporated entity. A group is not a tenant:
// it is a set of legal entities with ownership, consolidation method and
// jurisdiction, all inside one tenant boundary.
type LegalEntity struct {
	ID                  string  `json:"id"`
	TenantID            string  `json:"tenant_id"`
	Name                string  `json:"name"`
	Jurisdiction        string  `json:"jurisdiction,omitempty"`
	ParentID            string  `json:"parent_id,omitempty"`
	OwnershipPercent    float64 `json:"ownership_percent"`
	ConsolidationMethod string  `json:"consolidation_method,omitempty"`
	FunctionalCurrency  string  `json:"functional_currency,omitempty"`
}

type Group struct {
	ID       string        `json:"id"`
	TenantID string        `json:"tenant_id"`
	Name     string        `json:"name"`
	Entities []LegalEntity `json:"entities"`
}

// InternalTransaction is a cross-entity trade that must be eliminated on
// consolidation. ArmLength is a control flag, not a tax conclusion.
type InternalTransaction struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenant_id"`
	FromEntity  string    `json:"from_entity"`
	ToEntity    string    `json:"to_entity"`
	AmountCents int64     `json:"amount_cents"`
	Currency    string    `json:"currency"`
	ArmLength   bool      `json:"arm_length"`
	Eliminated  bool      `json:"eliminated"`
	OccurredAt  time.Time `json:"occurred_at"`
	EvidenceURI string    `json:"evidence_uri,omitempty"`
}

type ConsolidationLine struct {
	EntityID   string  `json:"entity_id"`
	Ownership  float64 `json:"ownership_percent"`
	Method     string  `json:"consolidation_method"`
	Eliminated int64   `json:"eliminated_cents"`
}

type ConsolidationReport struct {
	GroupID         string              `json:"group_id"`
	AsOf            time.Time           `json:"as_of"`
	Lines           []ConsolidationLine `json:"lines"`
	EliminatedCents int64               `json:"eliminated_cents"`
	Uneliminated    []string            `json:"uneliminated,omitempty"`
	ControlFailures []string            `json:"control_failures,omitempty"`
}

// CrossLegalIdentity binds a subject to a legal entity with an explicit scope.
// The same person can act in two entities, but never with one entity's grant
// silently used in another.
type CrossLegalIdentity struct {
	SubjectID string   `json:"subject_id"`
	EntityID  string   `json:"entity_id"`
	Role      string   `json:"role"`
	Scopes    []string `json:"scopes,omitempty"`
}

func (g Group) Validate() error {
	if strings.TrimSpace(g.ID) == "" || strings.TrimSpace(g.TenantID) == "" {
		return fmt.Errorf("%w: group id and tenant are required", ErrNode)
	}
	byID := map[string]LegalEntity{}
	for _, entity := range g.Entities {
		if entity.ID == "" || entity.TenantID != g.TenantID {
			return fmt.Errorf("%w: entity %s has wrong tenant", ErrCrossTree, entity.ID)
		}
		if _, exists := byID[entity.ID]; exists {
			return fmt.Errorf("%w: duplicate entity %s", ErrNode, entity.ID)
		}
		byID[entity.ID] = entity
	}
	for _, entity := range g.Entities {
		if entity.ParentID == "" {
			continue
		}
		if _, ok := byID[entity.ParentID]; !ok {
			return fmt.Errorf("%w: parent entity %s not found", ErrNode, entity.ParentID)
		}
		seen := map[string]bool{}
		for current := entity.ParentID; current != ""; {
			if current == entity.ID || seen[current] {
				return fmt.Errorf("%w: ownership cycle at %s", ErrNode, entity.ID)
			}
			seen[current] = true
			current = byID[current].ParentID
		}
	}
	return nil
}

// Consolidate eliminates internal transactions and reports control failures.
// It does not calculate statutory profit; it produces the evidence a human
// consolidation team needs before closing the books.
func (g Group) Consolidate(transactions []InternalTransaction, asOf time.Time) (ConsolidationReport, error) {
	if err := g.Validate(); err != nil {
		return ConsolidationReport{}, err
	}
	report := ConsolidationReport{GroupID: g.ID, AsOf: asOf, Lines: []ConsolidationLine{}}
	known := map[string]LegalEntity{}
	for _, entity := range g.Entities {
		known[entity.ID] = entity
	}
	eliminatedByEntity := map[string]int64{}
	for _, tx := range transactions {
		if tx.TenantID != "" && tx.TenantID != g.TenantID {
			report.ControlFailures = append(report.ControlFailures, "cross-tenant transaction "+tx.ID)
			continue
		}
		if _, ok := known[tx.FromEntity]; !ok {
			report.ControlFailures = append(report.ControlFailures, "unknown from entity "+tx.FromEntity)
			continue
		}
		if _, ok := known[tx.ToEntity]; !ok {
			report.ControlFailures = append(report.ControlFailures, "unknown to entity "+tx.ToEntity)
			continue
		}
		if !tx.ArmLength {
			report.ControlFailures = append(report.ControlFailures, "non-arm's-length transaction "+tx.ID)
		}
		if tx.Eliminated {
			eliminatedByEntity[tx.FromEntity] += tx.AmountCents
			report.EliminatedCents += tx.AmountCents
		} else {
			report.Uneliminated = append(report.Uneliminated, tx.ID)
		}
	}
	for _, entity := range g.Entities {
		report.Lines = append(report.Lines, ConsolidationLine{
			EntityID: entity.ID, Ownership: entity.OwnershipPercent,
			Method: entity.ConsolidationMethod, Eliminated: eliminatedByEntity[entity.ID],
		})
	}
	return report, nil
}
