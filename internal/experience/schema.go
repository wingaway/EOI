package experience

import (
	"fmt"
	"sort"
	"strings"

	"eoi/internal/kernel"
)

// ModelSchema is the model-derived experience contract. It is generated from a
// compiled package, not maintained by an administrator, so a model change
// cannot leave the UI describing yesterday's entity.
type ModelSchema struct {
	PackageID string                  `json:"package_id"`
	Version   string                  `json:"version"`
	Entities  map[string]EntitySchema `json:"entities"`
	Roles     []RoleSchema            `json:"roles"`
}

type EntitySchema struct {
	Name       string         `json:"name"`
	States     []string       `json:"states"`
	Fields     []FieldSchema  `json:"fields"`
	Actions    []ActionSchema `json:"actions"`
	Workspaces []string       `json:"workspaces,omitempty"`
}

type FieldSchema struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Required bool   `json:"required"`
	ReadOnly bool   `json:"read_only"`
}

type ActionSchema struct {
	Name       string   `json:"name"`
	Permission string   `json:"permission"`
	Risk       string   `json:"risk,omitempty"`
	From       []string `json:"from,omitempty"`
	To         string   `json:"to,omitempty"`
	Roles      []string `json:"roles,omitempty"`
}

// GenerateModelSchema projects the model into the experience layer. Role
// permissions are passed explicitly because authorization is governance data,
// not a UI guess; a role only sees actions its permission set allows.
func GenerateModelSchema(pkg kernel.Package, rolePermissions map[string][]string) ModelSchema {
	schema := ModelSchema{PackageID: pkg.ID, Version: pkg.Version, Entities: map[string]EntitySchema{}, Roles: []RoleSchema{}}
	for _, entity := range pkg.Entities {
		es := EntitySchema{Name: entity.Name, States: append([]string{}, entity.States...), Fields: []FieldSchema{}, Actions: []ActionSchema{}}
		for _, attr := range entity.Attributes {
			es.Fields = append(es.Fields, FieldSchema{Name: attr.Name, Type: attr.Type, Required: attr.Required})
		}
		for _, command := range pkg.Commands {
			if command.Entity != entity.Name {
				continue
			}
			es.Actions = append(es.Actions, ActionSchema{
				Name: command.Name, Permission: command.Permission, Risk: command.Risk,
				From: append([]string{}, command.From...), To: command.To,
			})
		}
		schema.Entities[entity.Name] = es
	}
	roleIndex := map[string]int{}
	for _, workspace := range pkg.Workspaces {
		entity := schema.Entities[workspace.Entity]
		entity.Workspaces = append(entity.Workspaces, workspace.ID)
		schema.Entities[workspace.Entity] = entity
		fields := append([]string{}, workspace.Fields...)
		if len(fields) == 0 {
			for _, field := range entity.Fields {
				fields = append(fields, field.Name)
			}
		}
		for _, role := range workspace.Roles {
			key := workspace.Entity + "\x00" + role
			idx, found := roleIndex[key]
			if !found {
				idx = len(schema.Roles)
				roleIndex[key] = idx
				schema.Roles = append(schema.Roles, RoleSchema{EntityType: workspace.Entity, Role: role})
			}
			s := &schema.Roles[idx]
			for _, field := range fields {
				if !contains(s.Fields, field) {
					s.Fields = append(s.Fields, field)
				}
			}
			permissions := rolePermissions[role]
			for _, action := range workspace.Actions {
				if contains(permissions, action.Permission) && !contains(s.Actions, action.Name) {
					s.Actions = append(s.Actions, action.Name)
				}
			}
		}
	}
	for i := range schema.Roles {
		entity := schema.Entities[schema.Roles[i].EntityType]
		schema.Roles[i].HiddenFields = []string{}
		for _, field := range entity.Fields {
			if !contains(schema.Roles[i].Fields, field.Name) {
				schema.Roles[i].HiddenFields = append(schema.Roles[i].HiddenFields, field.Name)
			}
		}
	}
	for name, entity := range schema.Entities {
		for i := range entity.Actions {
			entity.Actions[i].Roles = []string{}
			for _, role := range schema.Roles {
				if role.EntityType == name && contains(role.Actions, entity.Actions[i].Name) {
					entity.Actions[i].Roles = append(entity.Actions[i].Roles, role.Role)
				}
			}
		}
		schema.Entities[name] = entity
	}
	sort.Slice(schema.Roles, func(i, j int) bool {
		if schema.Roles[i].EntityType != schema.Roles[j].EntityType {
			return schema.Roles[i].EntityType < schema.Roles[j].EntityType
		}
		return schema.Roles[i].Role < schema.Roles[j].Role
	})
	return schema
}

// Install writes generated schemas into the projector. It refuses to replace a
// schema with a narrower one silently: the caller must explicitly remove the
// old role first, so a model edit cannot hide a field from an auditor.
func (s ModelSchema) Install(p *Projector, tenantID string) error {
	if p == nil {
		return fmt.Errorf("experience: projector is required")
	}
	for _, schema := range s.Roles {
		schema.TenantID = tenantID
		if err := p.PutRoleSchema(schema); err != nil {
			return err
		}
	}
	return nil
}

// Project returns the values a role may see for one entity. It is a real model
// projection, not a template switch: hidden fields are absent from the map.
func (s ModelSchema) Project(tenantID, entityType, role string, values map[string]any) (map[string]any, RoleSchema, error) {
	for _, schema := range s.Roles {
		if schema.EntityType != entityType || schema.Role != role {
			continue
		}
		out := map[string]any{}
		for _, field := range schema.Fields {
			if value, ok := values[field]; ok {
				out[field] = value
			}
		}
		return out, schema, nil
	}
	return nil, RoleSchema{}, fmt.Errorf("experience: no schema for %s/%s", entityType, role)
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if strings.TrimSpace(value) == want {
			return true
		}
	}
	return false
}
