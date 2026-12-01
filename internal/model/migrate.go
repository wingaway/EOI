package model

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"eoi/internal/kernel"
)

// MigrationSteps compares two packages at entity-field granularity. The
// generated steps are deliberately data-oriented: they can be shown to an
// operator and executed by MigrateInstance without a second, hidden migration
// language.
func MigrationSteps(base, next kernel.Package) []MigrationStep {
	steps := []MigrationStep{}
	baseEntities := entityMap(base)
	nextEntities := entityMap(next)
	for name, before := range baseEntities {
		after, ok := nextEntities[name]
		if !ok {
			steps = append(steps, MigrationStep{Kind: "entity_removed", Name: name, Entity: name, Detail: "entity and its instances are no longer declared"})
			continue
		}
		beforeFields := fieldMap(before)
		afterFields := fieldMap(after)
		for field, old := range beforeFields {
			now, exists := afterFields[field]
			if !exists {
				steps = append(steps, MigrationStep{Kind: "field_removed", Name: field, Entity: name, Field: field, FromType: old.Type, Detail: "field is no longer declared"})
				continue
			}
			if !strings.EqualFold(strings.TrimSpace(old.Type), strings.TrimSpace(now.Type)) {
				steps = append(steps, MigrationStep{
					Kind: "field_type_changed", Name: field, Entity: name, Field: field,
					FromType: old.Type, ToType: now.Type, Detail: "field type changed; replay converts or reports the value",
				})
			}
			if old.Required != now.Required {
				steps = append(steps, MigrationStep{
					Kind: "required_changed", Name: field, Entity: name, Field: field,
					Required: now.Required, Detail: fmt.Sprintf("required changed from %t to %t", old.Required, now.Required),
				})
			}
		}
		for field, now := range afterFields {
			if _, exists := beforeFields[field]; exists {
				continue
			}
			steps = append(steps, MigrationStep{
				Kind: "field_added", Name: field, Entity: name, Field: field, ToType: now.Type,
				Required: now.Required, Default: defaultValue(now.Type, now.Required),
				Detail: "new field; replay fills a declared default or reports a required-field error",
			})
		}
		if before.Initial != after.Initial {
			steps = append(steps, MigrationStep{Kind: "initial_state_changed", Entity: name, Field: "initial", Detail: before.Initial + " -> " + after.Initial})
		}
		beforeStates := stringSet(before.States)
		afterStates := stringSet(after.States)
		for state := range beforeStates {
			if !afterStates[state] {
				steps = append(steps, MigrationStep{Kind: "state_removed", Entity: name, Field: state, Detail: "state is no longer declared"})
			}
		}
	}
	for name := range nextEntities {
		if _, ok := baseEntities[name]; !ok {
			steps = append(steps, MigrationStep{Kind: "entity_added", Entity: name, Detail: "new entity; no historical instances to replay"})
		}
	}
	steps = append(steps, commandMigrationSteps(base, next)...)
	return steps
}

// MigrateInstance applies the data-affecting steps to one historical instance.
// It never invents a value for a newly required field: the operator must supply
// a default in the package step or fix the source data first.
func MigrateInstance(entity string, attributes map[string]any, steps []MigrationStep) (map[string]any, error) {
	out := cloneMap(attributes)
	for _, step := range steps {
		if step.Entity != "" && step.Entity != entity {
			continue
		}
		switch step.Kind {
		case "entity_removed":
			return nil, fmt.Errorf("entity %s was removed; explicit archival or rewrite is required", entity)
		case "field_removed":
			delete(out, step.Field)
		case "field_added":
			if _, ok := out[step.Field]; ok {
				continue
			}
			if step.Required && step.Default == nil {
				return nil, fmt.Errorf("required field %s.%s has no default", entity, step.Field)
			}
			if step.Default != nil {
				out[step.Field] = step.Default
			}
		case "field_type_changed":
			value, ok := out[step.Field]
			if !ok {
				continue
			}
			converted, err := coerceValue(value, step.ToType)
			if err != nil {
				return nil, fmt.Errorf("%s.%s: %w", entity, step.Field, err)
			}
			out[step.Field] = converted
		case "required_changed":
			if step.Required {
				if _, ok := out[step.Field]; !ok {
					return nil, fmt.Errorf("required field %s.%s is missing", entity, step.Field)
				}
			}
		}
	}
	return out, nil
}

func commandMigrationSteps(base, next kernel.Package) []MigrationStep {
	steps := []MigrationStep{}
	before := commandMap(base)
	after := commandMap(next)
	for name, old := range before {
		now, ok := after[name]
		if !ok {
			steps = append(steps, MigrationStep{Kind: "command_removed", Name: name, Entity: old.Entity, Detail: "command is no longer declared"})
			continue
		}
		if old.Entity != now.Entity || old.To != now.To || !reflect.DeepEqual(old.From, now.From) || old.Permission != now.Permission {
			steps = append(steps, MigrationStep{Kind: "command_changed", Name: name, Entity: now.Entity, Detail: "command contract changed; recompile and review dependent activities"})
		}
	}
	return steps
}

func entityMap(pkg kernel.Package) map[string]kernel.Entity {
	out := map[string]kernel.Entity{}
	for _, entity := range pkg.Entities {
		out[entity.Name] = entity
	}
	return out
}

func fieldMap(entity kernel.Entity) map[string]kernel.Attribute {
	out := map[string]kernel.Attribute{}
	for _, attr := range entity.Attributes {
		out[attr.Name] = attr
	}
	return out
}

func commandMap(pkg kernel.Package) map[string]kernel.Command {
	out := map[string]kernel.Command{}
	for _, cmd := range pkg.Commands {
		out[cmd.Name] = cmd
	}
	return out
}

func stringSet(values []string) map[string]bool {
	out := map[string]bool{}
	for _, value := range values {
		out[value] = true
	}
	return out
}

func cloneMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func defaultValue(typ string, required bool) any {
	if !required {
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(typ)) {
	case "string", "text", "reference", "enum", "date", "datetime":
		return ""
	case "integer", "int", "long":
		return int64(0)
	case "decimal", "number", "float", "double":
		return float64(0)
	case "boolean", "bool":
		return false
	case "array", "json", "object":
		return []any{}
	default:
		return nil
	}
}

func coerceValue(value any, typ string) (any, error) {
	switch strings.ToLower(strings.TrimSpace(typ)) {
	case "string", "text", "reference", "enum", "date", "datetime":
		if value == nil {
			return "", nil
		}
		return fmt.Sprint(value), nil
	case "integer", "int", "long":
		switch v := value.(type) {
		case int:
			return int64(v), nil
		case int64:
			return v, nil
		case float64:
			return int64(v), nil
		case json.Number:
			return v.Int64()
		case string:
			return strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		default:
			return nil, fmt.Errorf("cannot convert %T to integer", value)
		}
	case "decimal", "number", "float", "double":
		switch v := value.(type) {
		case int:
			return float64(v), nil
		case int64:
			return float64(v), nil
		case float64:
			return v, nil
		case json.Number:
			return v.Float64()
		case string:
			return strconv.ParseFloat(strings.TrimSpace(v), 64)
		default:
			return nil, fmt.Errorf("cannot convert %T to decimal", value)
		}
	case "boolean", "bool":
		switch v := value.(type) {
		case bool:
			return v, nil
		case string:
			return strconv.ParseBool(strings.TrimSpace(v))
		default:
			return nil, fmt.Errorf("cannot convert %T to boolean", value)
		}
	case "array", "json", "object":
		return value, nil
	default:
		return value, nil
	}
}
