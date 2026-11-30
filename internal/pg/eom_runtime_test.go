package pg

import (
	"testing"

	"eoi/internal/kernel"
	"eoi/internal/operating"
)

func eomTestPackage() kernel.Package {
	return kernel.Package{
		ID: "clinic.pilot", Version: "1.0.1",
		Commands: []kernel.Command{
			{Name: "ConfirmVisit", Entity: "ClinicVisit", Capability: "clinic.visit"},
			{Name: "ScheduleFollowUp", Entity: "ClinicVisit", Capability: "clinic.followup"},
		},
		EOM: &kernel.EnterpriseModel{
			ID: "eom.clinic.pilot", Version: "1.0.0",
			ValueCreationModel: []kernel.EOMElement{
				{ID: "activity.clinic.visit", Name: "Confirm and complete visits", Refs: []string{"command:ConfirmVisit"}},
				{ID: "activity.clinic.followup", Name: "Follow-up scheduling", Refs: []string{"command:ScheduleFollowUp", "capability:clinic.followup"}},
			},
			OperatingStructure: []kernel.EOMElement{
				{ID: "org.clinic.frontdesk", Name: "Clinic Front Desk and Operations"},
			},
			PerformanceEvolution: []kernel.EOMElement{
				{ID: "metric.clinic.visit_completion", Name: "Visit Completion Rate", Refs: []string{"metric:visit_completion"}},
			},
			Links: []kernel.EOMLink{
				{From: "activity.clinic.followup", To: "activity.clinic.visit", Kind: "DependsOn"},
				{From: "org.clinic.frontdesk", To: "capability:clinic.visit", Kind: "Provides"},
			},
		},
	}
}

func TestEOMDerivesPlanGraph(t *testing.T) {
	pkg := eomTestPackage()
	obj := operating.Objective{
		ID: "obj-eom", Metric: "visit_completion", Direction: "increase", Target: 90,
		Needs: []operating.CapabilityNeed{
			{Capability: "clinic.visit"},
			{Capability: "clinic.followup", DependsOn: []string{"clinic.visit"}},
		},
	}
	blueprint, derivation := eomBlueprintFor(pkg, obj)
	if blueprint == nil {
		t.Fatal("EOM did not derive a blueprint for capabilities it declares")
	}
	if derivation != "eom:eom.clinic.pilot@1.0.0/value_creation_model" {
		t.Fatalf("derivation = %q", derivation)
	}
	if len(blueprint.Activities) != 2 {
		t.Fatalf("activities = %+v", blueprint.Activities)
	}
	if blueprint.Activities[0].ID != "clinic.visit" || blueprint.Activities[0].Tasks[0].Capability != "clinic.visit" {
		t.Fatalf("first activity = %+v", blueprint.Activities[0])
	}
	if deps := blueprint.Activities[1].DependsOn; len(deps) != 1 || deps[0] != "clinic.visit" {
		t.Fatalf("followup depends on %v, want [clinic.visit]", deps)
	}

	activities := []operating.Activity{{ID: "a", Tasks: []operating.Task{
		{Capability: "clinic.visit", Owner: "inferred"},
		{Capability: "unknown.cap", Owner: "inferred"},
	}}}
	withEOMOwners(pkg, activities, "fallback-owner")
	if activities[0].Tasks[0].Owner != "Clinic Front Desk and Operations" {
		t.Fatalf("EOM operating_structure owner not applied: %s", activities[0].Tasks[0].Owner)
	}
	if activities[0].Tasks[1].Owner != "fallback-owner" {
		t.Fatalf("non-EOM capability owner = %s, want fallback", activities[0].Tasks[1].Owner)
	}
}

func TestEOMAbsentFallsBackToNeeds(t *testing.T) {
	pkg := kernel.Package{ID: "demo", Version: "1.2.1"}
	if blueprint, derivation := eomBlueprintFor(pkg, operating.Objective{ID: "o"}); blueprint != nil || derivation != "" {
		t.Fatalf("package without EOM derived %+v / %q", blueprint, derivation)
	}
	pkg.EOM = &kernel.EnterpriseModel{ID: "e", Version: "1"}
	obj := operating.Objective{ID: "o", Needs: []operating.CapabilityNeed{{Capability: "sales.confirm"}}}
	if blueprint, _ := eomBlueprintFor(pkg, obj); blueprint != nil {
		t.Fatalf("EOM without matching capability should not derive a plan: %+v", blueprint)
	}
}
