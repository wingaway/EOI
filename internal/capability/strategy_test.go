package capability

import "testing"

func TestPortfolioAssessmentGivesEveryCapabilityADisposition(t *testing.T) {
	defs := []Definition{
		{ID: "strategic.plan", Name: "Strategic planning", TargetLevel: 4, Maturity: 2, Level: 1},
		{ID: "delivery.execute", Name: "Delivery", TargetLevel: 2, Maturity: 3, Level: 2, Contract: &Contract{Version: "1"}},
		{ID: "commodity.print", Name: "Printing", TargetLevel: 1, Maturity: 1, Level: 3},
	}
	providers := []Manifest{
		{ID: "p1", TenantID: "t1", Kind: KindHuman, Capabilities: []string{"delivery.execute"}, Enabled: true, Quality: 80, Risk: "low"},
		{ID: "p2", TenantID: "t1", Kind: KindAgent, Capabilities: []string{"commodity.print"}, Enabled: true, Quality: 50, Risk: "low"},
	}
	assessment := AssessPortfolio("t1", defs, providers, map[string]int{"strategic.plan": 1, "delivery.execute": 2}, []Composition{
		{ID: "c1", Name: "deliver", Mode: ComposeSerial, Members: []string{"strategic.plan", "delivery.execute"}},
	})
	if len(assessment.Records) != 3 {
		t.Fatalf("expected three records, got %d", len(assessment.Records))
	}
	for _, record := range assessment.Records {
		if record.Disposition == "" {
			t.Fatalf("capability %s has no disposition", record.Capability)
		}
		if record.Dimensions.StrategicFit == 0 {
			t.Fatalf("missing dimensions for %s", record.Capability)
		}
	}
	if assessment.CriticalGaps == 0 {
		t.Fatal("expected a critical gap for strategic.plan")
	}
	if len(assessment.Waves) != 2 {
		t.Fatalf("serial composition should produce two waves, got %+v", assessment.Waves)
	}
}

func TestConditionalCompositionNeedsCondition(t *testing.T) {
	if _, err := PlanCompositions([]Composition{{ID: "c", Mode: ComposeConditional, Members: []string{"a"}}}); err == nil {
		t.Fatal("expected missing condition to fail")
	}
}
