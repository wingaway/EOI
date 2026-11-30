package acceptance

import (
	"encoding/json"
	"os"
	"testing"
)

func TestCaseSpecCoversAllPhases(t *testing.T) {
	data, err := os.ReadFile("../../spec/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Phases []struct {
			ID string `json:"id"`
		} `json:"phases"`
		Cases []struct {
			ID    string `json:"id"`
			Phase string `json:"phase"`
			Title string `json:"title"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(data, &spec); err != nil {
		t.Fatal(err)
	}
	if len(spec.Phases) != 9 {
		t.Fatalf("phases = %d, want P0..P8", len(spec.Phases))
	}
	if len(spec.Cases) != 34 {
		t.Fatalf("cases = %d, want 34", len(spec.Cases))
	}
	seen := map[string]bool{}
	for _, c := range spec.Cases {
		if c.ID == "" || c.Phase == "" || c.Title == "" {
			t.Fatalf("incomplete case: %+v", c)
		}
		if seen[c.ID] {
			t.Fatalf("duplicate case id %s", c.ID)
		}
		seen[c.ID] = true
	}
}
