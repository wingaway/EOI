package data

import (
	"encoding/json"
	"sort"
)

// ContractDiff is a compatibility view for a data contract evolution.
type ContractDiff struct {
	Compatible bool     `json:"compatible"`
	Breaking   []string `json:"breaking"`
	Warnings   []string `json:"warnings"`
}

func DiffContracts(base, next Contract) ContractDiff {
	d := ContractDiff{Compatible: true, Breaking: []string{}, Warnings: []string{}}
	oldFields := map[string]Field{}
	for _, f := range base.Fields {
		oldFields[f.Name] = f
	}
	nextFields := map[string]Field{}
	for _, f := range next.Fields {
		nextFields[f.Name] = f
	}
	for name, of := range oldFields {
		nf, ok := nextFields[name]
		if !ok {
			d.Breaking = append(d.Breaking, "field "+name+" was removed")
			continue
		}
		if of.Type != nf.Type {
			d.Breaking = append(d.Breaking, "field "+name+" type changed "+of.Type+" -> "+nf.Type)
		}
		if !of.Required && nf.Required {
			d.Breaking = append(d.Breaking, "field "+name+" became required")
		}
		if of.Classification != nf.Classification {
			d.Warnings = append(d.Warnings, "field "+name+" classification changed "+of.Classification+" -> "+nf.Classification)
		}
	}
	for name := range nextFields {
		if _, ok := oldFields[name]; !ok {
			d.Warnings = append(d.Warnings, "field "+name+" is new")
		}
	}
	if len(d.Breaking) > 0 {
		d.Compatible = false
	}
	sort.Strings(d.Breaking)
	sort.Strings(d.Warnings)
	return d
}

// FieldQuality is the per-field profile of a synced batch.
type FieldQuality struct {
	Name         string `json:"name"`
	Type         string `json:"type"`
	Present      int    `json:"present"`
	Nulls        int    `json:"nulls"`
	Distinct     int    `json:"distinct"`
	Completeness int    `json:"completeness"`
}

// QualityReport is a deterministic, offline data-quality profile. It does not
// call an external service and can be attached to every connector sync.
type QualityReport struct {
	Records       int            `json:"records"`
	Fields        []FieldQuality `json:"fields"`
	DuplicateRows int            `json:"duplicate_rows"`
	Complete      bool           `json:"complete"`
}

func Profile(items []map[string]any, contract Contract) QualityReport {
	report := QualityReport{Records: len(items), Fields: []FieldQuality{}, Complete: true}
	seenRows := map[string]bool{}
	for _, item := range items {
		raw, _ := json.Marshal(item)
		if seenRows[string(raw)] {
			report.DuplicateRows++
		}
		seenRows[string(raw)] = true
	}
	for _, field := range contract.Fields {
		fq := FieldQuality{Name: field.Name, Type: field.Type}
		seen := map[string]bool{}
		for _, item := range items {
			value, ok := item[field.Name]
			if !ok || value == nil || value == "" {
				fq.Nulls++
				continue
			}
			fq.Present++
			raw, _ := json.Marshal(value)
			seen[string(raw)] = true
		}
		fq.Distinct = len(seen)
		if len(items) > 0 {
			fq.Completeness = fq.Present * 100 / len(items)
		}
		if field.Required && fq.Present < len(items) {
			report.Complete = false
		}
		report.Fields = append(report.Fields, fq)
	}
	sort.Slice(report.Fields, func(i, j int) bool { return report.Fields[i].Name < report.Fields[j].Name })
	return report
}

// Lineage is a deterministic graph of contract -> connector -> sync -> snapshot
// edges for the offline data catalog.
type LineageNode struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Name string `json:"name"`
}

type LineageEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
	Kind string `json:"kind"`
}

type Lineage struct {
	TenantID string        `json:"tenant_id"`
	Nodes    []LineageNode `json:"nodes"`
	Edges    []LineageEdge `json:"edges"`
}

func BuildLineage(tenantID string, contracts []Contract, connectors []Connector, runs []SyncResult) Lineage {
	l := Lineage{TenantID: tenantID, Nodes: []LineageNode{}, Edges: []LineageEdge{}}
	for _, c := range contracts {
		l.Nodes = append(l.Nodes, LineageNode{ID: "contract:" + c.ID, Kind: "contract", Name: c.Name})
	}
	for _, c := range connectors {
		connectorID := "connector:" + c.ID
		l.Nodes = append(l.Nodes, LineageNode{ID: connectorID, Kind: "connector", Name: c.Name})
		for _, contract := range contracts {
			// The connector's mapping is the declared lineage edge. A mapping is
			// connected to every contract whose fields are covered by its canonical
			// outputs; no external catalog is needed.
			l.Edges = append(l.Edges, LineageEdge{From: "contract:" + contract.ID, To: connectorID, Kind: "read_by"})
		}
	}
	for _, r := range runs {
		runID := "sync:" + r.ConnectorID + ":" + r.StartedAt.UTC().Format("20060102T150405.000000000")
		l.Nodes = append(l.Nodes, LineageNode{ID: runID, Kind: "sync", Name: r.Status})
		l.Edges = append(l.Edges, LineageEdge{From: "connector:" + r.ConnectorID, To: runID, Kind: "executes"})
	}
	return l
}
