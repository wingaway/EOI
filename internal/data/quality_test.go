package data

import "testing"

func TestProfileReportsCompletenessDuplicatesAndDistinct(t *testing.T) {
	contract := Contract{ID: "c", Name: "C", Fields: []Field{
		{Name: "id", Type: "string", Required: true},
		{Name: "amount", Type: "decimal", Required: false},
	}}
	items := []map[string]any{
		{"id": "1", "amount": 10},
		{"id": "2", "amount": nil},
		{"id": "2", "amount": nil},
	}
	report := Profile(items, contract)
	if report.Records != 3 || report.DuplicateRows != 1 || !report.Complete {
		t.Fatalf("report = %+v", report)
	}
	if len(report.Fields) != 2 {
		t.Fatalf("fields = %+v", report.Fields)
	}
	if report.Fields[0].Name != "amount" || report.Fields[0].Present != 1 || report.Fields[0].Completeness != 33 {
		t.Fatalf("amount profile = %+v", report.Fields[0])
	}
	if report.Fields[1].Name != "id" || report.Fields[1].Distinct != 2 || report.Fields[1].Completeness != 100 {
		t.Fatalf("id profile = %+v", report.Fields[1])
	}

	contract.Fields[0].Required = true
	bad := Profile([]map[string]any{{"amount": 1}}, contract)
	if bad.Complete {
		t.Fatalf("missing required field must be incomplete: %+v", bad)
	}
}

func TestDiffContractsBlocksBreakingChanges(t *testing.T) {
	base := Contract{ID: "c", Fields: []Field{
		{Name: "id", Type: "string", Required: true},
		{Name: "amount", Type: "decimal"},
	}}
	next := Contract{ID: "c", Fields: []Field{
		{Name: "id", Type: "string", Required: true},
		{Name: "amount", Type: "money"},
		{Name: "priority", Type: "string"},
	}}
	diff := DiffContracts(base, next)
	if diff.Compatible || len(diff.Breaking) == 0 {
		t.Fatalf("diff = %+v", diff)
	}
	if len(diff.Warnings) == 0 {
		t.Fatalf("expected new-field warning: %+v", diff)
	}

	next.Fields[1].Type = "decimal"
	deleteField(&next, "priority")
	if got := DiffContracts(base, next); !got.Compatible {
		t.Fatalf("identical contract should be compatible: %+v", got)
	}
}

func TestBuildLineageConnectsContractsConnectorsAndRuns(t *testing.T) {
	contracts := []Contract{{ID: "c1", Name: "C1"}}
	connectors := []Connector{{ID: "x1", Name: "X1"}}
	runs := []SyncResult{{ConnectorID: "x1", Status: "completed", Records: 2}}
	lineage := BuildLineage("t1", contracts, connectors, runs)
	if len(lineage.Nodes) == 0 || len(lineage.Edges) == 0 {
		t.Fatalf("lineage = %+v", lineage)
	}
	foundContract, foundSync := false, false
	for _, node := range lineage.Nodes {
		if node.ID == "contract:c1" {
			foundContract = true
		}
		if node.Kind == "sync" {
			foundSync = true
		}
	}
	if !foundContract || !foundSync {
		t.Fatalf("nodes = %+v", lineage.Nodes)
	}
}

func deleteField(c *Contract, name string) {
	out := c.Fields[:0]
	for _, f := range c.Fields {
		if f.Name != name {
			out = append(out, f)
		}
	}
	c.Fields = out
}
