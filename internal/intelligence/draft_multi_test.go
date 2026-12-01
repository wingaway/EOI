package intelligence

import "testing"

func TestDraftModelMultiBuildsSeveralEntities(t *testing.T) {
	u := validUnderstand(t)
	draft, err := DraftModelMulti(u, DraftOptions{ID: "draft-multi", AccountableOwner: "human:owner"}, []DraftEntitySpec{
		{Entity: "Clinic", MetricID: "clinic.activation", MetricName: "clinic activation"},
		{Entity: "Patient", MetricID: "patient.visit", MetricName: "patient visit"},
	})
	if err != nil {
		t.Fatalf("multi draft: %v", err)
	}
	if len(draft.Package.Entities) < 2 {
		t.Fatalf("expected at least two entities, got %d", len(draft.Package.Entities))
	}
	if len(draft.Package.EOM.ValueCreationModel) < 2 {
		t.Fatalf("expected value creation for each entity, got %d", len(draft.Package.EOM.ValueCreationModel))
	}
	if draft.Compilation == nil || draft.Digest == "" {
		t.Fatalf("multi draft must compile: %+v", draft.Compilation)
	}
}
