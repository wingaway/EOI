package capability

import "testing"

func TestBuildPortfolioSelectsBestProviderAndReportsGaps(t *testing.T) {
	defs := []Definition{
		{ID: "cap.a", Name: "A", Risk: "R1"},
		{ID: "cap.b", Name: "B", Risk: "R2"},
	}
	providers := []Manifest{
		{ID: "low", TenantID: "t1", Kind: KindHuman, Capabilities: []string{"cap.a"}, Enabled: true, Quality: 70, CostPerCall: 1, Risk: "R1"},
		{ID: "best", TenantID: "t1", Kind: KindAgent, Capabilities: []string{"cap.a"}, Enabled: true, Quality: 95, CostPerCall: 5, Risk: "R1"},
		{ID: "disabled", TenantID: "t1", Kind: KindSoftware, Capabilities: []string{"cap.a"}, Enabled: false, Quality: 99},
		{ID: "other-tenant", TenantID: "t2", Kind: KindHuman, Capabilities: []string{"cap.a"}, Enabled: true, Quality: 99},
	}
	portfolio := BuildPortfolio("t1", defs, providers)
	if len(portfolio.Bindings) != 2 {
		t.Fatalf("bindings = %+v", portfolio.Bindings)
	}
	if portfolio.Bindings[0].Selected == nil || portfolio.Bindings[0].Selected.ID != "best" {
		t.Fatalf("selected = %+v", portfolio.Bindings[0])
	}
	if len(portfolio.Gaps) != 1 || portfolio.Gaps[0] != "cap.b" {
		t.Fatalf("gaps = %+v", portfolio.Gaps)
	}
	if portfolio.TotalCost != 5 {
		t.Fatalf("total cost = %d", portfolio.TotalCost)
	}
}

func TestBuildPortfolioTieBreaksOnCostThenRisk(t *testing.T) {
	defs := []Definition{{ID: "cap.x", Name: "X"}}
	providers := []Manifest{
		{ID: "expensive", TenantID: "t", Kind: KindHuman, Capabilities: []string{"cap.x"}, Enabled: true, Quality: 90, CostPerCall: 9, Risk: "R1"},
		{ID: "cheap-risk", TenantID: "t", Kind: KindHuman, Capabilities: []string{"cap.x"}, Enabled: true, Quality: 90, CostPerCall: 2, Risk: "R3"},
		{ID: "cheap-safe", TenantID: "t", Kind: KindHuman, Capabilities: []string{"cap.x"}, Enabled: true, Quality: 90, CostPerCall: 2, Risk: "R1"},
	}
	p := BuildPortfolio("t", defs, providers)
	if p.Bindings[0].Selected == nil || p.Bindings[0].Selected.ID != "cheap-safe" {
		t.Fatalf("selected = %+v", p.Bindings[0])
	}
}
