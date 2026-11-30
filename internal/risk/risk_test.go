package risk

import "testing"

func TestClassifyRaisesRiskFromFacts(t *testing.T) {
	a := Classify("R2", 2_500_000, "human", nil, false)
	if a.Class != R4 {
		t.Fatalf("class = %s, want R4", a.Class)
	}
	if !a.RequiresApproval {
		t.Fatal("R4 must require approval")
	}
}

func TestClassifyAgentRaisesOneLevel(t *testing.T) {
	a := Classify("R2", 0, "agent", nil, false)
	if a.Class != R3 {
		t.Fatalf("class = %s, want R3", a.Class)
	}
}

func TestClassifyRestrictedDataIsR4(t *testing.T) {
	a := Classify("R1", 0, "human", []string{"restricted"}, false)
	if a.Class != R4 {
		t.Fatalf("class = %s, want R4", a.Class)
	}
}

func TestAtLeast(t *testing.T) {
	if !AtLeast("R4", "R3") {
		t.Fatal("R4 must be at least R3")
	}
	if AtLeast("R2", "R3") {
		t.Fatal("R2 must not be at least R3")
	}
}
