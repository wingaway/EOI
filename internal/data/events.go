package data

import (
	"fmt"
	"sort"
	"sync"
	"time"
)

// ChangeEvent is the unit of event-driven ingestion. It is append-only:
// replaying the log in sequence must reproduce the same snapshots.
type ChangeEvent struct {
	ID         string         `json:"id"`
	TenantID   string         `json:"tenant_id"`
	ContractID string         `json:"contract_id"`
	Operation  string         `json:"operation"`
	Payload    map[string]any `json:"payload"`
	Sequence   int64          `json:"sequence"`
	OccurredAt time.Time      `json:"occurred_at"`
	Source     string         `json:"source,omitempty"`
}

type EventLog struct {
	mu     sync.Mutex
	next   int64
	events []ChangeEvent
}

func NewEventLog() *EventLog { return &EventLog{} }

func (l *EventLog) Append(e ChangeEvent) (ChangeEvent, error) {
	if e.TenantID == "" || e.ContractID == "" || e.ID == "" {
		return ChangeEvent{}, fmt.Errorf("%w: tenant, contract and event id are required", ErrInvalid)
	}
	switch e.Operation {
	case "upsert", "delete", "snapshot":
	default:
		return ChangeEvent{}, fmt.Errorf("%w: unsupported operation %s", ErrInvalid, e.Operation)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.next++
	e.Sequence = l.next
	if e.OccurredAt.IsZero() {
		e.OccurredAt = time.Now().UTC()
	}
	l.events = append(l.events, e)
	return e, nil
}

func (l *EventLog) List(tenantID, contractID string, after int64) []ChangeEvent {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := []ChangeEvent{}
	for _, e := range l.events {
		if e.TenantID != tenantID || e.Sequence <= after {
			continue
		}
		if contractID != "" && e.ContractID != contractID {
			continue
		}
		out = append(out, e)
	}
	return out
}

// Replay returns the deterministic payload sequence for a tenant/contract.
func (l *EventLog) Replay(tenantID, contractID string) []map[string]any {
	events := l.List(tenantID, contractID, 0)
	out := make([]map[string]any, 0, len(events))
	for _, e := range events {
		copy := map[string]any{"sequence": e.Sequence, "operation": e.Operation}
		for k, v := range e.Payload {
			copy[k] = v
		}
		out = append(out, copy)
	}
	return out
}

type FieldLineage struct {
	ContractID     string `json:"contract_id"`
	ExternalField  string `json:"external_field"`
	CanonicalField string `json:"canonical_field"`
	Type           string `json:"type"`
	Classification string `json:"classification"`
	Required       bool   `json:"required"`
}

// BuildFieldLineage turns a connector mapping into field-level lineage. It is
// intentionally conservative: a mapping to a field absent from the contract is
// still listed, but marked with an empty type so the gap is visible.
func BuildFieldLineage(tenantID string, c Contract, m Mapping) []FieldLineage {
	out := []FieldLineage{}
	byName := map[string]Field{}
	for _, f := range c.Fields {
		byName[f.Name] = f
	}
	reverse := map[string][]string{}
	for external, canonical := range m.Fields {
		reverse[canonical] = append(reverse[canonical], external)
	}
	// Stable order makes the lineage diffable across syncs.
	for _, field := range c.Fields {
		externals := append([]string(nil), reverse[field.Name]...)
		sort.Strings(externals)
		for _, external := range externals {
			out = append(out, FieldLineage{
				ContractID: c.ID, ExternalField: external, CanonicalField: field.Name,
				Type: field.Type, Classification: field.Classification, Required: field.Required,
			})
		}
	}
	keys := make([]string, 0, len(m.Fields))
	for external := range m.Fields {
		keys = append(keys, external)
	}
	sort.Strings(keys)
	for _, external := range keys {
		canonical := m.Fields[external]
		if _, ok := byName[canonical]; ok {
			continue
		}
		out = append(out, FieldLineage{ContractID: c.ID, ExternalField: external, CanonicalField: canonical})
	}
	return out
}
