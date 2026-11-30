package pg

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"eoi/internal/eep"
	"eoi/internal/operating"
)

func (s *Service) PutOperatingMetricBinding(ctx context.Context, tenantID string, b operating.MetricBinding) (*operating.MetricBinding, error) {
	if strings.TrimSpace(tenantID) == "" || strings.TrimSpace(b.Metric) == "" || strings.TrimSpace(b.EventType) == "" {
		return nil, fmt.Errorf("%w: tenant, metric and event_type are required", operating.ErrObjectiveInvalid)
	}
	switch b.Aggregation {
	case "", "latest":
		b.Aggregation = "latest"
	case "count", "sum":
	default:
		return nil, fmt.Errorf("aggregation must be latest, count or sum")
	}
	if b.Aggregation == "count" {
		b.ValueField = ""
	}
	b.TenantID = tenantID
	b.Enabled = true
	b.UpdatedAt = time.Now().UTC()
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO eoi_core.operating_metric_binding
			(tenant_id, metric_id, event_type, value_field, aggregation, enabled, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7)
			ON CONFLICT (tenant_id, metric_id, event_type) DO UPDATE SET
				value_field=EXCLUDED.value_field, aggregation=EXCLUDED.aggregation,
				enabled=EXCLUDED.enabled, updated_at=EXCLUDED.updated_at`,
			tenantID, b.Metric, b.EventType, b.ValueField, b.Aggregation, b.Enabled, b.UpdatedAt)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func (s *Service) ListOperatingMetricBindings(ctx context.Context, tenantID string) ([]operating.MetricBinding, error) {
	out := []operating.MetricBinding{}
	err := TenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT metric_id, event_type, value_field, aggregation, enabled, updated_at
			FROM eoi_core.operating_metric_binding WHERE tenant_id=$1 ORDER BY metric_id, event_type`, tenantID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var b operating.MetricBinding
			if err := rows.Scan(&b.Metric, &b.EventType, &b.ValueField, &b.Aggregation, &b.Enabled, &b.UpdatedAt); err != nil {
				return err
			}
			b.TenantID = tenantID
			out = append(out, b)
		}
		return rows.Err()
	})
	return out, err
}

func recordAutomaticFactsTx(ctx context.Context, tx pgx.Tx, req eep.Request, attrs map[string]any, state string) error {
	candidates := []string{
		req.Command,
		req.EntityType + "." + req.Command,
		req.EntityType + "." + state,
		"*",
	}
	rows, err := tx.Query(ctx, `SELECT metric_id, value_field, aggregation
		FROM eoi_core.operating_metric_binding
		WHERE tenant_id=$1 AND enabled=true AND event_type = ANY($2::text[])`,
		req.TenantID, candidates)
	if err != nil {
		return err
	}
	type binding struct {
		metric, field, aggregation string
	}
	bindings := []binding{}
	for rows.Next() {
		var b binding
		if err := rows.Scan(&b.metric, &b.field, &b.aggregation); err != nil {
			rows.Close()
			return err
		}
		bindings = append(bindings, b)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, b := range bindings {
		value := 1.0
		if b.field != "" {
			extracted, ok := lookupAttribute(attrs, b.field)
			if !ok {
				continue
			}
			value, ok = numericValue(extracted)
			if !ok {
				continue
			}
		}
		switch b.aggregation {
		case "count", "sum":
			var previous float64
			if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(value),0) FROM eoi_core.operating_fact
				WHERE tenant_id=$1 AND metric_id=$2 AND automatic=true`, req.TenantID, b.metric).Scan(&previous); err != nil {
				return err
			}
			value += previous
		}
		evidence, _ := json.Marshal(map[string]any{
			"request_id": req.ID, "command": req.Command, "entity_type": req.EntityType,
			"entity_id": req.EntityID, "state": state, "field": b.field,
		})
		if _, err := tx.Exec(ctx, `INSERT INTO eoi_core.operating_fact
			(tenant_id, fact_id, metric_id, value, unit, source, evidence, recorded_at, event_id, automatic)
			VALUES ($1,$2,$3,$4,'', 'runtime', $5, $6, $7, true)
			ON CONFLICT (tenant_id, metric_id, event_id) WHERE event_id <> '' DO NOTHING`,
			req.TenantID, "auto:"+req.ID+":"+b.metric, b.metric, value, string(evidence), time.Now().UTC(), req.ID); err != nil {
			return err
		}
	}
	return nil
}

func lookupAttribute(attrs map[string]any, path string) (any, bool) {
	var value any = attrs
	for _, part := range strings.Split(path, ".") {
		switch node := value.(type) {
		case map[string]any:
			next, ok := node[part]
			if !ok {
				return nil, false
			}
			value = next
		default:
			return nil, false
		}
	}
	return value, true
}

func numericValue(value any) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case json.Number:
		f, err := v.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(v, 64)
		return f, err == nil
	default:
		return 0, false
	}
}
