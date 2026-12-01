package pg

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"eoi/internal/experience"
)

func (s *Service) PutRoleSchema(ctx context.Context, tenantID string, schema experience.RoleSchema) (*experience.RoleSchema, error) {
	if schema.TenantID == "" {
		schema.TenantID = tenantID
	}
	if schema.TenantID != tenantID || schema.EntityType == "" || schema.Role == "" {
		return nil, fmt.Errorf("experience: tenant, entity and role are required")
	}
	if err := s.EnsureTenant(ctx, tenantID, ""); err != nil {
		return nil, err
	}
	fields, _ := json.Marshal(schema.Fields)
	actions, _ := json.Marshal(schema.Actions)
	hidden, _ := json.Marshal(schema.HiddenFields)
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.role_schema
			(tenant_id, entity_type, role, fields, actions, hidden_fields)
			VALUES ($1,$2,$3,$4::jsonb,$5::jsonb,$6::jsonb)
			ON CONFLICT (tenant_id, entity_type, role) DO UPDATE SET
			fields=EXCLUDED.fields, actions=EXCLUDED.actions, hidden_fields=EXCLUDED.hidden_fields, updated_at=now()`,
			tenantID, schema.EntityType, schema.Role, fields, actions, hidden)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &schema, nil
}

func (s *Service) ListRoleSchemas(ctx context.Context, tenantID string) ([]experience.RoleSchema, error) {
	out := []experience.RoleSchema{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT entity_type, role, fields, actions, hidden_fields
			FROM eoi_core.role_schema WHERE tenant_id=$1 ORDER BY entity_type, role`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var schema experience.RoleSchema
			schema.TenantID = tenantID
			var fields, actions, hidden []byte
			if err := rows.Scan(&schema.EntityType, &schema.Role, &fields, &actions, &hidden); err != nil {
				return err
			}
			_ = json.Unmarshal(fields, &schema.Fields)
			_ = json.Unmarshal(actions, &schema.Actions)
			_ = json.Unmarshal(hidden, &schema.HiddenFields)
			out = append(out, schema)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	// A fresh tenant has no stored role schemas. Deriving them from the active
	// model is the default experience contract; a stored row only overrides it.
	if len(out) == 0 {
		if generated, genErr := s.GenerateExperienceSchema(ctx, tenantID, false); genErr == nil && generated != nil {
			out = generated.Roles
		}
	}
	return out, nil
}

func (s *Service) RoleSchema(ctx context.Context, tenantID, entityType, role string) (*experience.RoleSchema, error) {
	schemas, err := s.ListRoleSchemas(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	for i := range schemas {
		if schemas[i].EntityType == entityType && schemas[i].Role == role {
			return &schemas[i], nil
		}
	}
	return nil, errors.New("role schema not found")
}
