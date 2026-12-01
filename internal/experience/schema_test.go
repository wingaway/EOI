package experience

import (
	"testing"

	"eoi/internal/model"
)

func TestModelSchemaGeneratesRolesAndProjectsFields(t *testing.T) {
	compiled, err := model.Load("../../domainpacks/sales_order.json")
	if err != nil {
		t.Fatal(err)
	}
	schema := GenerateModelSchema(compiled.Package, map[string][]string{
		"sales":  {"sales.order.create"},
		"viewer": {"sales.order.read"},
	})
	if len(schema.Roles) == 0 {
		t.Fatal("expected generated role schemas")
	}
	var role RoleSchema
	for _, candidate := range schema.Roles {
		if candidate.Role == "sales" {
			role = candidate
			break
		}
	}
	if role.Role == "" {
		t.Fatal("manager schema not generated")
	}
	projected, _, err := schema.Project("t1", role.EntityType, "sales", map[string]any{"unexpected": "x"})
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := projected["unexpected"]; exists {
		t.Fatal("projection must drop fields not in the model schema")
	}
}
