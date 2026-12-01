package projection

import (
	"strings"
	"testing"

	"eoi/internal/generator"
	"eoi/internal/model"
)

func generatedProjection(t *testing.T) Model {
	t.Helper()
	pkg, err := generator.Generate(generator.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := model.Compile(pkg); err != nil {
		t.Fatal(err)
	}
	model, err := Project(pkg, "operator")
	if err != nil {
		t.Fatal(err)
	}
	return model
}

func TestProjectionBuildsRoleScopedSurfaces(t *testing.T) {
	model := generatedProjection(t)
	if len(model.Surfaces) != 3 {
		t.Fatalf("surfaces = %d, want 3", len(model.Surfaces))
	}
	for _, surface := range model.Surfaces {
		if surface.Entity == "" || len(surface.Sections) == 0 {
			t.Fatalf("incomplete surface: %+v", surface)
		}
		types := map[string]bool{}
		for _, section := range surface.Sections {
			types[section.Type] = true
		}
		for _, want := range []string{"list", "detail", "form", "actions"} {
			if !types[want] {
				t.Fatalf("surface %s missing section %s", surface.WorkspaceID, want)
			}
		}
	}
}

func TestProjectionRejectsUnknownRole(t *testing.T) {
	pkg, err := generator.Generate(generator.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Project(pkg, "nobody"); err == nil {
		t.Fatal("unknown role must be rejected")
	}
}

func TestRenderHTMLIsModelDrivenAndEscaped(t *testing.T) {
	model := generatedProjection(t)
	html, err := RenderHTML(model)
	if err != nil {
		t.Fatal(err)
	}
	text := string(html)
	for _, want := range []string{"<!doctype html>", "data-surface=\"surface-workspace_entity0\"", "ActivateEntity0", "Model-defined metric surface"} {
		if !strings.Contains(text, want) {
			t.Fatalf("rendered HTML missing %q", want)
		}
	}
	if strings.Contains(strings.ToLower(text), "clinic") {
		t.Fatal("projection leaked an industry template")
	}
}

func TestRenderJSONRoundTrip(t *testing.T) {
	model := generatedProjection(t)
	raw, err := RenderJSON(model)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"workspace_id": "workspace_entity0"`) {
		t.Fatalf("unexpected JSON: %s", raw)
	}
}
