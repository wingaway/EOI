package capability

import (
	"testing"
)

func TestRegisterAllProviderKinds(t *testing.T) {
	r := NewRegistry()
	for _, kind := range []string{KindHuman, KindAgent, KindSoftware, KindDevice} {
		m := Manifest{ID: kind + "-1", TenantID: "t1", Kind: kind, Capabilities: []string{"cap"}, Environments: []string{"business"}}
		if err := r.Register(m); err != nil {
			t.Fatalf("register %s: %v", kind, err)
		}
	}
	if err := r.Register(Manifest{ID: "human-1", TenantID: "t1", Kind: KindHuman}); err == nil {
		t.Fatal("expected duplicate provider rejection")
	}
}

func TestContractValidationAndCompatibility(t *testing.T) {
	base := Contract{
		ID: "sales.confirm.v1", Capability: "sales.confirm", Version: "1.0.0",
		InputSchema:  map[string]any{"order_id": map[string]any{"required": true}},
		OutputSchema: map[string]any{"state": map[string]any{"type": "string"}},
		EvidenceSchema: []EvidenceRequirement{
			{ID: "confirmation", Kind: "human_confirmation", Required: true},
		},
		Cost:      CostModel{Currency: "CNY", PerCall: 10},
		Quality:   QualitySLA{MinSuccessRate: 0.9, MaxP95LatencyMS: 300},
		LatencyMS: 200, Availability: 0.99, MaxRetries: 2, BackwardCompatible: true,
	}
	if err := base.Validate(); err != nil {
		t.Fatal(err)
	}
	if _, err := CheckContractCompatibility(base, base); err != nil {
		t.Fatal(err)
	}
	next := base
	next.Version = "1.1.0"
	next.InputSchema = map[string]any{}
	if _, err := CheckContractCompatibility(base, next); err == nil {
		t.Fatal("removing an input in the same major must fail")
	}
	next.Version = "2.0.0"
	if _, err := CheckContractCompatibility(base, next); err != nil {
		t.Fatal("major bump may be breaking")
	}
	next.Version = "1.1.0"
	next.BackwardCompatible = false
	if _, err := CheckContractCompatibility(base, next); err == nil {
		t.Fatal("a same-major contract must be backward compatible")
	}
}

func TestMatchByCapabilityAndEnvironment(t *testing.T) {
	r := NewRegistry()
	_ = r.Register(Manifest{ID: "z-software", TenantID: "t1", Kind: KindSoftware, Capabilities: []string{"cap"}, Environments: []string{"business"}})
	_ = r.Register(Manifest{ID: "a-human", TenantID: "t1", Kind: KindHuman, Capabilities: []string{"cap"}, Environments: []string{"business", "human"}})
	_ = r.Register(Manifest{ID: "wrong-cap", TenantID: "t1", Kind: KindSoftware, Capabilities: []string{"other"}, Environments: []string{"business"}})
	_ = r.Register(Manifest{ID: "wrong-env", TenantID: "t1", Kind: KindSoftware, Capabilities: []string{"cap"}, Environments: []string{"device"}})
	_ = r.Register(Manifest{ID: "other-tenant", TenantID: "t2", Kind: KindSoftware, Capabilities: []string{"cap"}, Environments: []string{"business"}})

	got := r.Match(Requirement{TenantID: "t1", Capability: "cap", Environment: "business"})
	if len(got) != 2 || got[0].ID != "a-human" || got[1].ID != "z-software" {
		t.Fatalf("match = %+v", got)
	}
}

func TestRequirementValidation(t *testing.T) {
	if err := (Requirement{}).Validate(); err == nil {
		t.Fatal("expected tenant/capability validation")
	}
}

func TestCapabilityMapIdentifiesGaps(t *testing.T) {
	defs := []Definition{
		{ID: "sales.confirm", Name: "Confirm", TargetLevel: 3},
		{ID: "sales.fulfill", Name: "Fulfill", TargetLevel: 4},
	}
	providers := []Manifest{
		{TenantID: "t1", ID: "human-1", Kind: KindHuman, Capabilities: []string{"sales.confirm"}, Enabled: true},
		{TenantID: "t1", ID: "software-1", Kind: KindSoftware, Capabilities: []string{"sales.fulfill"}, Enabled: true},
	}
	m := BuildMap("t1", defs, providers, map[string]int{"sales.confirm": 3, "sales.fulfill": 1})
	if len(m.Scores) != 2 || m.Gaps != 1 {
		t.Fatalf("map = %+v", m)
	}
	var confirm Score
	for _, s := range m.Scores {
		if s.Capability == "sales.confirm" {
			confirm = s
		}
	}
	if confirm.Supply != 1 || confirm.Gap != 2 || confirm.Priority != "high" {
		t.Fatalf("confirm score = %+v", confirm)
	}
}
