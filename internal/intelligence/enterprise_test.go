package intelligence

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"eoi/internal/operating"
)

func validUnderstand(t *testing.T) *Understanding {
	t.Helper()
	u, err := Understand(UnderstandRequest{
		TenantID: "t1", Subject: "Clinic growth",
		Sources:   []Source{{ID: "doc-1", Title: "strategy memo", Text: "We want recurring revenue from small clinics. Our capability is onboarding."}},
		Documents: []Document{{ID: "doc-1", Text: "Strategy is growing recurring revenue. Customers are small clinics. Our capability is rapid onboarding."}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestUnderstandRejectsUncitedFactAndReportsGaps(t *testing.T) {
	_, err := Understand(UnderstandRequest{
		TenantID: "t1", Subject: "bad",
		Sources: []Source{{ID: "s1", Title: "source"}},
		Facts:   []FactInput{{Domain: "strategy_model", Statement: "grow", SourceIDs: []string{"nope"}}},
	})
	if err == nil {
		t.Fatal("expected unknown source rejection")
	}
	u := validUnderstand(t)
	if len(u.Coverage) != 9 {
		t.Fatalf("coverage must include nine domains, got %d", len(u.Coverage))
	}
	if len(u.Gaps) == 0 {
		t.Fatal("expected explicit gaps for uncovered domains")
	}
}

func TestDraftModelCompilesButIsOnlyProposed(t *testing.T) {
	u := validUnderstand(t)
	d, err := DraftModel(u, DraftOptions{ID: "draft-1", AccountableOwner: "human:owner"})
	if err != nil {
		t.Fatal(err)
	}
	if d.Status != "proposed" || d.Compilation == nil || d.Digest == "" {
		t.Fatalf("draft must be a compiled proposal: %+v", d)
	}
	if _, err := DraftModel(u, DraftOptions{ID: "draft-2", AccountableOwner: "agent:bot"}); err == nil {
		t.Fatal("agent owner must be rejected")
	}
}

func TestAnalysisSeparatesTaskCompletionFromBusinessOutcome(t *testing.T) {
	obj := operating.Objective{ID: "o1", TenantID: "t1", Name: "Grow", Owner: "human:owner", Metric: "revenue", Target: 100, Direction: "increase"}
	act := &operating.Activity{ID: "a1", Tasks: []operating.Task{{ID: "t1", Status: "completed"}, {ID: "t2", Status: "completed"}}}
	a, err := AnalyzeBusiness(AnalysisRequest{TenantID: "t1", Objective: obj, Actual: 80, Activity: act})
	if err != nil {
		t.Fatal(err)
	}
	if a.GoalMet {
		t.Fatal("completed tasks must not make GoalMet true")
	}
	if len(a.Findings) == 0 || !strings.Contains(a.Findings[0].Evidence[0], "metric:revenue") {
		t.Fatalf("findings must cite the metric: %+v", a.Findings)
	}
}

func TestLLMGatewayParsesJSONAndRejectsUnsafeEndpoint(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": `{"facts":[]}`}}}})
	}))
	defer srv.Close()
	c, err := NewHTTPCompleter(srv.URL, "fake", "")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := c.CompleteJSON(context.Background(), "system", "user", "{}")
	if err != nil || string(raw) != `{"facts":[]}` {
		t.Fatalf("raw=%s err=%v", raw, err)
	}
	if _, err := NewHTTPCompleter("http://example.com/v1/chat/completions", "fake", ""); err == nil {
		t.Fatal("remote plain http must be rejected")
	}
}
