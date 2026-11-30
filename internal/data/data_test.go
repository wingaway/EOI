package data

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOneSystemOfRecordPerDataType(t *testing.T) {
	r := NewRegistry()
	if err := r.Declare(Authority{DataType: "party", System: "crm"}); err != nil {
		t.Fatal(err)
	}
	if err := r.Declare(Authority{DataType: "party", System: "erp"}); err == nil {
		t.Fatal("second authority must be rejected")
	}
	sys, err := r.SystemOfRecord("party")
	if err != nil || sys != "crm" {
		t.Fatalf("authority = %s, %v", sys, err)
	}
	if _, err := r.SystemOfRecord("unknown"); err == nil {
		t.Fatal("unknown data type must fail")
	}
}

func TestConnectorMappingTranslatesFields(t *testing.T) {
	m := Mapping{ConnectorID: "c1", Fields: map[string]string{"ext_id": "id", "ext_name": "name"}}
	out, err := m.Translate(map[string]any{"ext_id": "1", "ext_name": "A", "extra": "ignored"}, []string{"id", "name"})
	if err != nil {
		t.Fatal(err)
	}
	if out["id"] != "1" || out["name"] != "A" {
		t.Fatalf("out = %+v", out)
	}
	if _, ok := out["extra"]; ok {
		t.Fatal("unmapped field should not leak")
	}
	if _, err := m.Translate(map[string]any{"ext_id": "1"}, []string{"id", "name"}); err == nil {
		t.Fatal("missing required canonical field must fail")
	}
}

func TestContractAndPurposeBoundAccess(t *testing.T) {
	r := NewRegistry()
	c := Contract{ID: "party.v1", Name: "Party", SystemOfRecord: "crm", Fields: []Field{
		{Name: "id", Type: "string", Required: true},
		{Name: "pii.email", Type: "string", Classification: "pii"},
	}}
	if err := r.PutContract(c); err != nil {
		t.Fatal(err)
	}
	if err := c.Validate(map[string]any{"id": "p1"}); err != nil {
		t.Fatal(err)
	}
	if err := c.Validate(map[string]any{}); err == nil {
		t.Fatal("missing required field must fail")
	}
	d := Decide(AccessRequest{ID: "a1", Purpose: "support", Contract: "party.v1", Fields: []string{"pii.email"}, Classification: "restricted"}, true, []string{"support"}, false)
	if d.Allowed || len(d.Masked) != 1 {
		t.Fatalf("restricted access = %+v", d)
	}
	d = Decide(AccessRequest{ID: "a2", Purpose: "support", Contract: "party.v1", Fields: []string{"pii.email"}}, true, []string{"support"}, true)
	if !d.Allowed || len(d.Masked) != 1 {
		t.Fatalf("allowed access = %+v", d)
	}
}

func TestEventReplayAndFieldLineage(t *testing.T) {
	log := NewEventLog()
	if _, err := log.Append(ChangeEvent{ID: "e1", TenantID: "t1", ContractID: "party.v1", Operation: "upsert", Payload: map[string]any{"id": "1"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := log.Append(ChangeEvent{ID: "e2", TenantID: "t1", ContractID: "party.v1", Operation: "delete", Payload: map[string]any{"id": "1"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := log.Append(ChangeEvent{ID: "bad", TenantID: "t1", ContractID: "party.v1", Operation: "truncate"}); err == nil {
		t.Fatal("unsupported operation must be rejected")
	}
	events := log.List("t1", "party.v1", 1)
	if len(events) != 1 || events[0].ID != "e2" {
		t.Fatalf("events = %+v", events)
	}
	replay := log.Replay("t1", "party.v1")
	if len(replay) != 2 || replay[1]["operation"] != "delete" {
		t.Fatalf("replay = %+v", replay)
	}
	contract := Contract{ID: "party.v1", Name: "Party", SystemOfRecord: "crm", Fields: []Field{
		{Name: "id", Type: "string", Required: true, Classification: "internal"},
		{Name: "pii.email", Type: "string", Classification: "pii"},
	}}
	lineage := BuildFieldLineage("t1", contract, Mapping{ConnectorID: "crm1", Fields: map[string]string{"party_id": "id", "email": "pii.email", "legacy": "unknown"}})
	if len(lineage) != 3 {
		t.Fatalf("field lineage = %+v", lineage)
	}
	if lineage[0].CanonicalField != "id" || lineage[0].ExternalField != "party_id" || !lineage[0].Required {
		t.Fatalf("first lineage = %+v", lineage[0])
	}
	if lineage[2].Type != "" {
		t.Fatalf("unknown field must show a gap: %+v", lineage[2])
	}
}

func TestHTTPConnectorSyncAndMapping(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"records":[{"id":"1","name":"A"},{"id":"2","name":"B"}]}`))
	}))
	defer srv.Close()
	c := Connector{ID: "c1", TenantID: "t1", Name: "demo", Kind: "http_json", URL: srv.URL, Enabled: true,
		Mapping: Mapping{ConnectorID: "c1", Fields: map[string]string{"id": "id", "name": "name"}}}
	items, result, err := c.Sync(context.Background(), srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || result.Records != 2 || result.Status != "completed" {
		t.Fatalf("items=%+v result=%+v", items, result)
	}
	if items[0]["name"] != "A" {
		t.Fatalf("mapped item = %+v", items[0])
	}
}
