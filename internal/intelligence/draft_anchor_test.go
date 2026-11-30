package intelligence

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func understandWithFacts(t *testing.T, subject, strategy, market, performance string) *Understanding {
	t.Helper()
	u, err := Understand(UnderstandRequest{
		TenantID: "t1", Subject: subject,
		Sources: []Source{{ID: "s1", Title: subject, Text: "source"}},
		Facts: []FactInput{
			{Domain: "strategy_model", Statement: strategy, SourceIDs: []string{"s1"}, Confidence: 80},
			{Domain: "market_customer_model", Statement: market, SourceIDs: []string{"s1"}, Confidence: 70},
			{Domain: "performance_evolution_model", Statement: performance, SourceIDs: []string{"s1"}, Confidence: 60},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// A draft must carry the enterprise's own vocabulary. Two enterprises with
// different facts cannot end up with the same entity, metric or digest.
func TestDraftVariesWithEnterpriseFacts(t *testing.T) {
	clinic := understandWithFacts(t, "Clinic pilot", "Patient access is the strategy", "Outpatient visits", "Visit completion rate")
	seal := understandWithFacts(t, "Seal distribution", "Dealer coverage is the strategy", "Sealing components", "Dealer order fill rate")

	first, err := DraftModel(clinic, DraftOptions{ID: "draft-clinic", AccountableOwner: "human:owner"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := DraftModel(seal, DraftOptions{ID: "draft-seal", AccountableOwner: "human:owner"})
	if err != nil {
		t.Fatal(err)
	}
	if first.Package.Entities[0].Name == second.Package.Entities[0].Name {
		t.Fatalf("both drafts use entity %s", first.Package.Entities[0].Name)
	}
	if first.Package.Metrics[0].ID == second.Package.Metrics[0].ID {
		t.Fatalf("both drafts use metric %s", first.Package.Metrics[0].ID)
	}
	if first.Digest == second.Digest {
		t.Fatal("drafts with different facts produced the same digest")
	}
	if first.Package.Entities[0].Name == "Initiative" {
		t.Fatal("draft still hardcodes Initiative")
	}
	if first.Derivation != "deterministic" {
		t.Fatalf("derivation = %s", first.Derivation)
	}
}

type stubCompleter struct {
	payload json.RawMessage
	err     error
}

func (s stubCompleter) CompleteJSON(context.Context, string, string, string) (json.RawMessage, error) {
	return s.payload, s.err
}

func TestDraftUsesLLMProposalWhenAvailable(t *testing.T) {
	u := understandWithFacts(t, "Clinic pilot", "Patient access is the strategy", "Outpatient visits", "Visit completion rate")
	proposal := json.RawMessage(`{"entity":"ClinicVisit","open_command":"ConfirmVisit","close_command":"CompleteVisit","capability":"clinic.visit","metric_id":"visit_completion","metric_name":"Visit completion","goal":"Complete patient visits"}`)
	draft, err := DraftModelWithLLM(context.Background(), u, DraftOptions{ID: "draft-llm", AccountableOwner: "human:owner"}, stubCompleter{payload: proposal})
	if err != nil {
		t.Fatal(err)
	}
	if draft.Derivation != "llm" {
		t.Fatalf("derivation = %s", draft.Derivation)
	}
	if draft.Package.Entities[0].Name != "ClinicVisit" || draft.Package.Metrics[0].ID != "visit_completion" {
		t.Fatalf("LLM proposal not applied: %+v", draft.Package)
	}
	if draft.Status != "proposed" || draft.Digest == "" {
		t.Fatalf("LLM draft must still be compiled and proposed: %+v", draft)
	}
}

func TestDraftFallsBackWhenLLMFails(t *testing.T) {
	u := understandWithFacts(t, "Clinic pilot", "Patient access is the strategy", "Outpatient visits", "Visit completion rate")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()
	c, err := NewHTTPCompleter(srv.URL, "fake", "")
	if err != nil {
		t.Fatal(err)
	}
	draft, err := DraftModelWithLLM(context.Background(), u, DraftOptions{ID: "draft-fallback", AccountableOwner: "human:owner"}, c)
	if err != nil {
		t.Fatal(err)
	}
	if draft.Derivation != "deterministic:llm-failed" {
		t.Fatalf("derivation = %s", draft.Derivation)
	}
	if draft.Status != "proposed" {
		t.Fatalf("fallback draft status = %s", draft.Status)
	}
}
