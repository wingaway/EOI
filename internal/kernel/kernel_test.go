package kernel

import (
	"strings"
	"testing"
)

func validPackage() Package {
	return Package{
		ID:      "demo",
		Version: "1.0.0",
		Entities: []Entity{
			{Name: "Widget", Attributes: []Attribute{{Name: "name", Type: "string", Required: true}}, States: []string{"new", "active"}, Initial: "new"},
		},
		Commands: []Command{
			{Name: "ActivateWidget", Entity: "Widget", From: []string{"new"}, To: "active", Permission: "widget.activate", Risk: "R1"},
		},
		Capabilities: []Capability{{ID: "widget.activate", Environments: []string{"business", "human"}}},
		Workspaces: []Workspace{{
			ID: "widget_workspace", Name: "Widget Workspace", Entity: "Widget", Roles: []string{"operator"},
			Fields:  []string{"name", "state"},
			Actions: []WorkspaceAction{{Name: "ActivateWidget", Permission: "widget.activate"}},
		}},
	}
}

func TestPackageIdentityRequired(t *testing.T) {
	pkg := validPackage()
	pkg.ID = ""
	if err := pkg.Validate(); err == nil || !strings.Contains(err.Error(), "id") {
		t.Fatalf("empty id error = %v", err)
	}
	pkg = validPackage()
	pkg.Version = ""
	if err := pkg.Validate(); err == nil || !strings.Contains(err.Error(), "version") {
		t.Fatalf("empty version error = %v", err)
	}
}

func TestDuplicateEntityRejected(t *testing.T) {
	pkg := validPackage()
	pkg.Entities = append(pkg.Entities, pkg.Entities[0])
	if err := pkg.Validate(); err == nil || !strings.Contains(err.Error(), "duplicate entity") {
		t.Fatalf("duplicate entity error = %v", err)
	}
}

func TestCommandReferences(t *testing.T) {
	pkg := validPackage()
	pkg.Commands[0].Entity = "Missing"
	if err := pkg.Validate(); err == nil || !strings.Contains(err.Error(), "unknown entity") {
		t.Fatalf("unknown entity error = %v", err)
	}
	pkg = validPackage()
	pkg.Commands[0].From = []string{"missing"}
	if err := pkg.Validate(); err == nil || !strings.Contains(err.Error(), "unknown from state") {
		t.Fatalf("unknown state error = %v", err)
	}
}

func TestWorkspaceRoleRequired(t *testing.T) {
	pkg := validPackage()
	pkg.Workspaces[0].Roles = nil
	if err := pkg.Validate(); err == nil || !strings.Contains(err.Error(), "role") {
		t.Fatalf("workspace role error = %v", err)
	}
}

func TestFullModelPrimitives(t *testing.T) {
	pkg := validPackage()
	pkg.Workspaces[0].Kind = "employee"
	pkg.Relations = []Relation{{Name: "owns", From: "Widget", To: "Widget", Cardinality: "many"}}
	pkg.Metrics = []Metric{{ID: "throughput", Name: "Throughput", Unit: "count"}}
	pkg.CapabilityCatalog = []CapabilityDefinition{{ID: "widget.activate", Name: "Activate widget", Category: "operation", TargetLevel: 3}}
	pkg.DataContracts = []DataContract{{ID: "widget.v1", Name: "Widget", SystemOfRecord: "core", Fields: []DataField{{Name: "name", Type: "string", Required: true}}}}
	pkg.Agents = []AgentProfile{{ID: "agent.ops", Name: "Ops Agent", Tools: []string{"widget.read"}, MaxSteps: 8}}
	pkg.Policies = []Policy{{ID: "deny-risky", Name: "Deny risky", Effect: "deny", Permissions: []string{"widget.activate"}, Risk: "R4"}}
	if err := pkg.Validate(); err != nil {
		t.Fatalf("full model validate: %v", err)
	}
	pkg.Policies[0].Effect = "maybe"
	if err := pkg.Validate(); err == nil || !strings.Contains(err.Error(), "effect") {
		t.Fatalf("bad policy effect error = %v", err)
	}
	pkg = validPackage()
	pkg.Workspaces[0].Kind = "unknown"
	if err := pkg.Validate(); err == nil || !strings.Contains(err.Error(), "kind") {
		t.Fatalf("bad workspace kind error = %v", err)
	}
}
