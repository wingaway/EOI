package model

import "testing"

func TestSelfModelCompiles(t *testing.T) {
	compiled, err := Load("../../spec/self-model.json")
	if err != nil {
		t.Fatal(err)
	}
	if compiled.Package.ID != "eoi.self" {
		t.Fatalf("package id = %s", compiled.Package.ID)
	}
	if compiled.Digest == "" {
		t.Fatal("self model has no digest")
	}
	if len(compiled.Package.Entities) < 6 || len(compiled.Package.Commands) < 10 {
		t.Fatalf("self model is too small: %d entities, %d commands", len(compiled.Package.Entities), len(compiled.Package.Commands))
	}
}

func TestSelfModelDescribesItsOwnVerification(t *testing.T) {
	compiled, err := Load("../../spec/self-model.json")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		"eoi.compile": false, "eoi.execute": false, "eoi.evolve": false,
		"eoi.verify": false, "eoi.audit": false,
	}
	for _, capability := range compiled.Package.Capabilities {
		if _, ok := want[capability.ID]; ok {
			want[capability.ID] = true
		}
	}
	for id, found := range want {
		if !found {
			t.Fatalf("self model does not declare capability %s", id)
		}
	}
	for _, activity := range compiled.Package.Activities {
		if activity.ID == "self_verification" {
			return
		}
	}
	t.Fatal("self model does not contain the self_verification activity")
}
