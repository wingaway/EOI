// Package projection is the universal head of EOI: it turns any valid model
// into a role-scoped surface without hand-written industry pages. The renderer
// is intentionally generic; list, detail, form, metric, timeline and action
// components are selected by the model, not by a vertical template.
package projection

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"strings"

	"eoi/internal/kernel"
)

type Field struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Required bool   `json:"required"`
}

type Action struct {
	Name             string   `json:"name"`
	Permission       string   `json:"permission"`
	Capability       string   `json:"capability"`
	Risk             string   `json:"risk"`
	RequiresApproval bool     `json:"requires_approval"`
	Entity           string   `json:"entity,omitempty"`
	From             []string `json:"from,omitempty"`
	To               string   `json:"to,omitempty"`
	RequiredFields   []string `json:"required_fields,omitempty"`
	EvidenceRequired bool     `json:"evidence_required,omitempty"`
}

type Section struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Type    string   `json:"type"`
	Fields  []Field  `json:"fields,omitempty"`
	Actions []Action `json:"actions,omitempty"`
}

type Surface struct {
	WorkspaceID string    `json:"workspace_id"`
	Name        string    `json:"name"`
	Kind        string    `json:"kind,omitempty"`
	Entity      string    `json:"entity"`
	Roles       []string  `json:"roles"`
	Fields      []Field   `json:"fields"`
	Actions     []Action  `json:"actions"`
	Sections    []Section `json:"sections"`
}

type Model struct {
	PackageID string    `json:"package_id"`
	Version   string    `json:"version"`
	Role      string    `json:"role,omitempty"`
	Surfaces  []Surface `json:"surfaces"`
}

func Project(pkg kernel.Package, role string) (Model, error) {
	if err := pkg.Validate(); err != nil {
		return Model{}, fmt.Errorf("projection: invalid package: %w", err)
	}
	out := Model{PackageID: pkg.ID, Version: pkg.Version, Role: role}
	for _, workspace := range pkg.Workspaces {
		if role != "" && !contains(workspace.Roles, role) {
			continue
		}
		entity, ok := pkg.Entity(workspace.Entity)
		if !ok {
			return Model{}, fmt.Errorf("projection: workspace %s references unknown entity %s", workspace.ID, workspace.Entity)
		}
		surface := Surface{
			WorkspaceID: workspace.ID, Name: workspace.Name, Kind: workspace.Kind,
			Entity: workspace.Entity, Roles: append([]string(nil), workspace.Roles...),
		}
		fieldSet := map[string]Field{"state": {Name: "state", Type: "string", Required: true}}
		for _, attr := range entity.Attributes {
			fieldSet[attr.Name] = Field{Name: attr.Name, Type: attr.Type, Required: attr.Required}
		}
		for _, name := range workspace.Fields {
			field, ok := fieldSet[name]
			if !ok {
				return Model{}, fmt.Errorf("projection: workspace %s references unknown field %s", workspace.ID, name)
			}
			surface.Fields = append(surface.Fields, field)
		}
		for _, wa := range workspace.Actions {
			cmd, ok := pkg.Command(workspace.Entity, wa.Name)
			if !ok {
				return Model{}, fmt.Errorf("projection: workspace %s references unknown action %s", workspace.ID, wa.Name)
			}
			permission := wa.Permission
			if permission == "" {
				permission = cmd.Permission
			}
			action := Action{
				Name: cmd.Name, Permission: permission, Capability: cmd.Capability,
				Risk: cmd.Risk, RequiresApproval: cmd.RequiresApproval,
				Entity: workspace.Entity, From: append([]string(nil), cmd.From...), To: cmd.To,
			}
			if contract, ok := pkg.EventContractFor(workspace.Entity, cmd.Name); ok {
				action.RequiredFields = append([]string(nil), contract.RequiredFields...)
				action.EvidenceRequired = contract.EvidenceRequired
			}
			surface.Actions = append(surface.Actions, action)
		}
		if len(workspace.Sections) == 0 {
			surface.Sections = synthesizedSections(surface)
		} else {
			for _, section := range workspace.Sections {
				view := Section{ID: section.ID, Title: section.Title, Type: section.Type}
				for _, name := range section.Fields {
					field, ok := fieldSet[name]
					if !ok {
						return Model{}, fmt.Errorf("projection: workspace %s section %s references unknown field %s", workspace.ID, section.ID, name)
					}
					view.Fields = append(view.Fields, field)
				}
				for _, actionName := range section.Actions {
					for _, action := range surface.Actions {
						if action.Name == actionName {
							view.Actions = append(view.Actions, action)
							break
						}
					}
				}
				surface.Sections = append(surface.Sections, view)
			}
		}
		out.Surfaces = append(out.Surfaces, surface)
	}
	if role != "" && len(out.Surfaces) == 0 {
		return Model{}, fmt.Errorf("projection: role %q has no workspace", role)
	}
	return out, nil
}

func synthesizedSections(surface Surface) []Section {
	list := Section{ID: "list", Title: "Records", Type: "list", Fields: surface.Fields}
	detail := Section{ID: "detail", Title: "Record", Type: "detail", Fields: surface.Fields}
	formFields := make([]Field, 0, len(surface.Fields))
	for _, field := range surface.Fields {
		if field.Name != "state" {
			formFields = append(formFields, field)
		}
	}
	form := Section{ID: "form", Title: "Edit", Type: "form", Fields: formFields}
	actions := Section{ID: "actions", Title: "Actions", Type: "actions", Actions: surface.Actions}
	return []Section{list, detail, form, actions}
}

func RenderJSON(model Model) ([]byte, error) {
	return json.MarshalIndent(model, "", "  ")
}

func RenderHTML(model Model) ([]byte, error) {
	var buf bytes.Buffer
	if err := projectionTemplate.Execute(&buf, model); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func contains(items []string, value string) bool {
	for _, item := range items {
		if item == value {
			return true
		}
	}
	return false
}

func hasActionsSection(sections []Section) bool {
	for _, section := range sections {
		if section.Type == "actions" {
			return true
		}
	}
	return false
}

func inputType(t string) string {
	lower := strings.ToLower(t)
	switch {
	case strings.Contains(lower, "decimal"), strings.Contains(lower, "number"), strings.Contains(lower, "int"):
		return "number"
	case strings.Contains(lower, "bool"):
		return "checkbox"
	case strings.Contains(lower, "date"), strings.Contains(lower, "time"):
		return "datetime-local"
	default:
		return "text"
	}
}

var projectionTemplate = template.Must(template.New("projection").Funcs(template.FuncMap{
	"inputType":         inputType,
	"hasActionsSection": hasActionsSection,
	"join":              strings.Join,
}).Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.PackageID}} · model projection</title>
<style>
:root { --bg:#f5f7fb; --panel:#fff; --ink:#172033; --muted:#667085; --line:#dce3ef; --accent:#2457d6; --accent-soft:#eaf0ff; --warn:#9a5b00; }
* { box-sizing:border-box; }
body { margin:0; background:var(--bg); color:var(--ink); font:14px/1.5 -apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif; }
header { padding:28px 32px 18px; }
header h1 { margin:0; font-size:24px; }
header p { margin:6px 0 0; color:var(--muted); }
nav { display:flex; gap:8px; padding:0 32px 18px; flex-wrap:wrap; }
nav button { border:1px solid var(--line); background:var(--panel); color:var(--ink); padding:8px 12px; border-radius:999px; cursor:pointer; }
nav button.active { border-color:var(--accent); background:var(--accent-soft); color:var(--accent); }
main { padding:0 32px 48px; }
.surface { display:none; background:var(--panel); border:1px solid var(--line); border-radius:16px; padding:24px; max-width:1180px; }
.surface.active { display:block; }
.surface h2 { margin:0 0 4px; font-size:20px; }
.meta { color:var(--muted); margin-bottom:20px; }
.grid { display:grid; grid-template-columns:repeat(auto-fit,minmax(260px,1fr)); gap:16px; }
.card { border:1px solid var(--line); border-radius:12px; padding:16px; }
.card h3 { margin:0 0 10px; font-size:15px; }
table { width:100%; border-collapse:collapse; }
th, td { text-align:left; padding:10px 8px; border-bottom:1px solid var(--line); vertical-align:top; }
th { color:var(--muted); font-weight:600; }
label { display:block; color:var(--muted); margin:10px 0 4px; }
input { width:100%; border:1px solid var(--line); border-radius:8px; padding:9px 10px; font:inherit; }
button.action { border:1px solid var(--accent); color:var(--accent); background:#fff; border-radius:8px; padding:8px 12px; margin:4px 6px 0 0; cursor:pointer; }
button.action[data-approval="true"] { border-color:#c47a00; color:var(--warn); }
.pill { display:inline-block; border-radius:999px; background:var(--accent-soft); color:var(--accent); padding:2px 8px; font-size:12px; margin-left:6px; }
.timeline { list-style:none; padding:0; margin:0; }
.timeline li { border-left:2px solid var(--line); padding:0 0 14px 16px; color:var(--muted); }
dialog { border:0; border-radius:14px; padding:22px; max-width:460px; box-shadow:0 20px 60px rgba(15,23,42,.2); }
dialog::backdrop { background:rgba(15,23,42,.35); }
.empty { color:var(--muted); padding:12px 0; }
@media (max-width:640px) { header,nav,main { padding-left:16px; padding-right:16px; } .surface { padding:16px; } }
</style>
</head>
<body>
<header>
  <h1>{{.PackageID}}</h1>
  <p>Version {{.Version}}{{if .Role}} · role {{.Role}}{{end}} · generated from model, not from an industry template</p>
</header>
<nav>
  {{range $index, $surface := .Surfaces}}
  <button data-surface="surface-{{$surface.WorkspaceID}}"{{if eq $index 0}} class="active"{{end}}>{{$surface.Name}}</button>
  {{end}}
</nav>
<main>
  {{range $index, $surface := .Surfaces}}
  <section class="surface{{if eq $index 0}} active{{end}}" id="surface-{{$surface.WorkspaceID}}">
    <h2>{{$surface.Name}}</h2>
    <div class="meta">{{$surface.Entity}} · {{$surface.Kind}} · roles: {{range $i, $role := $surface.Roles}}{{if $i}}, {{end}}{{$role}}{{end}}</div>
    <div class="grid">
      {{range $surface.Sections}}
      <div class="card">
        <h3>{{.Title}} <span class="pill">{{.Type}}</span></h3>
        {{if eq .Type "list"}}
          <table><thead><tr>{{range .Fields}}<th>{{.Name}}</th>{{end}}</tr></thead>
          <tbody><tr>{{range .Fields}}<td class="empty">—</td>{{end}}</tr></tbody></table>
        {{else if eq .Type "detail"}}
          <table><tbody>{{range .Fields}}<tr><th>{{.Name}}</th><td class="empty">—</td></tr>{{end}}</tbody></table>
        {{else if eq .Type "form"}}
          <form onsubmit="return false">{{range .Fields}}<label>{{.Name}}{{if .Required}} *{{end}}</label><input type="{{inputType .Type}}" placeholder="{{.Type}}">{{end}}</form>
        {{else if eq .Type "metric"}}
          <div class="empty">Model-defined metric surface. No data is fabricated.</div>
        {{else if eq .Type "timeline"}}
          <ol class="timeline"><li>No events recorded.</li></ol>
        {{else if eq .Type "actions"}}
          {{range .Actions}}<button class="action" data-action="{{.Name}}" data-entity="{{.Entity}}" data-permission="{{.Permission}}" data-approval="{{.RequiresApproval}}" data-from="{{join .From ","}}" data-to="{{.To}}" data-required="{{join .RequiredFields ","}}" data-evidence="{{.EvidenceRequired}}">{{.Name}}</button>{{end}}
        {{else}}
          <div class="empty">Unknown section type: {{.Type}}</div>
        {{end}}
      </div>
      {{end}}
    </div>
    {{if not (hasActionsSection $surface.Sections)}}
      <div class="card"><h3>Actions</h3>{{range $surface.Actions}}<button class="action" data-action="{{.Name}}" data-entity="{{.Entity}}" data-permission="{{.Permission}}" data-approval="{{.RequiresApproval}}" data-from="{{join .From ","}}" data-to="{{.To}}" data-required="{{join .RequiredFields ","}}" data-evidence="{{.EvidenceRequired}}">{{.Name}}</button>{{end}}</div>
    {{end}}
  </section>
  {{end}}
</main>
<dialog id="actionDialog"><h3 id="actionTitle"></h3><p id="actionMeta"></p><p>This projection is bound to a model command. Execution requires a Grant and the deterministic runtime; a high-risk binding also requires an approval id. The same binding is executable through <code>eoi-core project -execute ... -approval &lt;id&gt;</code>.</p><button onclick="document.getElementById('actionDialog').close()">Close</button></dialog>
<script>
const buttons = [...document.querySelectorAll('nav button')];
for (const button of buttons) {
  button.addEventListener('click', () => {
    for (const other of buttons) other.classList.remove('active');
    for (const surface of document.querySelectorAll('.surface')) surface.classList.remove('active');
    button.classList.add('active');
    document.getElementById(button.dataset.surface).classList.add('active');
  });
}
for (const button of document.querySelectorAll('button.action')) {
  button.addEventListener('click', () => {
    document.getElementById('actionTitle').textContent = button.dataset.action;
    document.getElementById('actionMeta').textContent = 'entity ' + button.dataset.entity + ' · ' + button.dataset.from + ' → ' + button.dataset.to + ' · permission ' + button.dataset.permission + ' · approval ' + button.dataset.approval + ' · required ' + (button.dataset.required || 'none') + ' · evidence ' + button.dataset.evidence;
    document.getElementById('actionDialog').showModal();
  });
}
</script>
</body>
</html>`))
