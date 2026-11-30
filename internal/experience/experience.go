package experience

import (
	"errors"
	"fmt"
	"sync"

	"eoi/internal/governance"
	"eoi/internal/kernel"
	"eoi/internal/runtime"
)

var ErrRole = errors.New("role not allowed")

type RoleSchema struct {
	TenantID     string   `json:"tenant_id"`
	EntityType   string   `json:"entity_type"`
	Role         string   `json:"role"`
	Fields       []string `json:"fields,omitempty"`
	Actions      []string `json:"actions,omitempty"`
	HiddenFields []string `json:"hidden_fields,omitempty"`
}

type SectionView struct {
	ID      string
	Title   string
	Type    string
	Fields  []string
	Actions []string
}

type View struct {
	WorkspaceID string
	EntityType  string
	Fields      []string
	Actions     []string
	Sections    []SectionView
	Values      map[string]any
}

type Projector struct {
	policy  *governance.Engine
	mu      sync.RWMutex
	schemas map[string]RoleSchema
}

func NewProjector(policy *governance.Engine) *Projector {
	return &Projector{policy: policy, schemas: map[string]RoleSchema{}}
}

func (p *Projector) PutRoleSchema(s RoleSchema) error {
	if s.TenantID == "" || s.EntityType == "" || s.Role == "" {
		return fmt.Errorf("experience: role schema tenant, entity and role are required")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.schemas[roleSchemaKey(s.TenantID, s.EntityType, s.Role)] = s
	return nil
}

func (p *Projector) RoleSchema(tenantID, entityType, role string) (RoleSchema, bool) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	s, ok := p.schemas[roleSchemaKey(tenantID, entityType, role)]
	return s, ok
}

func roleSchemaKey(tenantID, entityType, role string) string {
	return tenantID + "\x00" + entityType + "\x00" + role
}

func (p *Projector) Project(id governance.Identity, workspace kernel.Workspace, inst *runtime.Instance) (View, error) {
	if inst == nil || inst.TypeName != workspace.Entity {
		return View{}, fmt.Errorf("experience: entity mismatch")
	}
	if id.TenantID != inst.TenantID {
		return View{}, fmt.Errorf("experience: tenant mismatch")
	}
	if !roleAllowed(id.Roles, workspace.Roles) {
		return View{}, fmt.Errorf("%w: %v not in %v", ErrRole, id.Roles, workspace.Roles)
	}
	view := View{WorkspaceID: workspace.ID, EntityType: workspace.Entity, Values: map[string]any{}}
	for _, field := range workspace.Fields {
		if field == "state" {
			view.Fields = append(view.Fields, field)
			view.Values[field] = inst.State
			continue
		}
		if value, ok := inst.Attributes[field]; ok {
			view.Fields = append(view.Fields, field)
			view.Values[field] = value
		}
	}
	for _, action := range workspace.Actions {
		if p.policy.Decide(id, action.Permission).Allowed {
			view.Actions = append(view.Actions, action.Name)
		}
	}
	if schema, ok := p.schemaFor(id, workspace.Entity); ok {
		view.Fields = filterRoleFields(view.Fields, schema)
		for field := range view.Values {
			if !containsField(view.Fields, field) {
				delete(view.Values, field)
			}
		}
		if len(schema.Actions) > 0 {
			view.Actions = filterRoleActions(view.Actions, schema.Actions)
		}
	}
	for _, section := range workspace.Sections {
		sv := SectionView{ID: section.ID, Title: section.Title, Type: section.Type}
		for _, field := range section.Fields {
			if _, ok := view.Values[field]; ok {
				sv.Fields = append(sv.Fields, field)
			}
		}
		for _, action := range section.Actions {
			for _, allowed := range view.Actions {
				if action == allowed {
					sv.Actions = append(sv.Actions, action)
					break
				}
			}
		}
		view.Sections = append(view.Sections, sv)
	}
	return view, nil
}

func roleAllowed(roles, allowed []string) bool {
	for _, role := range roles {
		for _, a := range allowed {
			if role == a {
				return true
			}
		}
	}
	return false
}

func (p *Projector) schemaFor(id governance.Identity, entityType string) (RoleSchema, bool) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	for _, role := range id.Roles {
		if s, ok := p.schemas[roleSchemaKey(id.TenantID, entityType, role)]; ok {
			return s, true
		}
	}
	return RoleSchema{}, false
}

func filterRoleFields(fields []string, schema RoleSchema) []string {
	out := []string{}
	for _, field := range fields {
		if containsField(schema.HiddenFields, field) {
			continue
		}
		if len(schema.Fields) > 0 && !containsField(schema.Fields, field) {
			continue
		}
		out = append(out, field)
	}
	return out
}

func filterRoleActions(actions, allowed []string) []string {
	out := []string{}
	for _, action := range actions {
		if containsField(allowed, action) {
			out = append(out, action)
		}
	}
	return out
}

func containsField(items []string, value string) bool {
	for _, item := range items {
		if item == value {
			return true
		}
	}
	return false
}
