package pg

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"eoi/internal/data"
)

type postgresAuth struct {
	User     string `json:"user"`
	Password string `json:"password"`
	Query    string `json:"query"`
}

// syncPostgresConnector executes a read-only SELECT against a separate
// PostgreSQL source. Credentials live in the encrypted connector auth field;
// the persisted connector URL never contains a password.
func (s *Service) syncPostgresConnector(ctx context.Context, c data.Connector) ([]map[string]any, data.SyncResult, error) {
	result := data.SyncResult{ConnectorID: c.ID, StartedAt: time.Now().UTC(), Status: "failed"}
	fail := func(err error) ([]map[string]any, data.SyncResult, error) {
		result.Error = err.Error()
		result.FinishedAt = time.Now().UTC()
		return nil, result, err
	}
	var auth postgresAuth
	if strings.TrimSpace(c.Auth) == "" {
		return fail(fmt.Errorf("postgres connector %s has no encrypted auth", c.ID))
	}
	if err := json.Unmarshal([]byte(c.Auth), &auth); err != nil {
		return fail(fmt.Errorf("postgres connector auth: %w", err))
	}
	query := strings.TrimSpace(auth.Query)
	if query == "" {
		return fail(fmt.Errorf("postgres connector query is required"))
	}
	upper := strings.ToUpper(query)
	if !strings.HasPrefix(upper, "SELECT ") && !strings.HasPrefix(upper, "WITH ") {
		return fail(fmt.Errorf("postgres connector query must be read-only SELECT"))
	}
	if strings.Contains(strings.TrimSuffix(query, ";"), ";") {
		return fail(fmt.Errorf("postgres connector query must be a single statement"))
	}
	u, err := url.Parse(c.URL)
	if err != nil {
		return fail(err)
	}
	if auth.User != "" || auth.Password != "" {
		u.User = url.UserPassword(auth.User, auth.Password)
	}
	connectCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	conn, err := connectSource(connectCtx, u.String())
	if err != nil {
		return fail(fmt.Errorf("postgres connector connect: %w", err))
	}
	defer conn.Close(context.Background())
	rows, err := conn.Query(connectCtx, query)
	if err != nil {
		return fail(fmt.Errorf("postgres connector query: %w", err))
	}
	defer rows.Close()
	fields := rows.FieldDescriptions()
	items := []map[string]any{}
	for rows.Next() {
		values, err := rows.Values()
		if err != nil {
			return fail(err)
		}
		raw := map[string]any{}
		for i, field := range fields {
			raw[string(field.Name)] = normalizePostgresValue(values[i])
		}
		mapped, err := c.Mapping.Translate(raw, nil)
		if err != nil {
			return fail(err)
		}
		items = append(items, mapped)
	}
	if err := rows.Err(); err != nil {
		return fail(err)
	}
	result.Status = "completed"
	result.Records = len(items)
	result.FinishedAt = time.Now().UTC()
	return items, result, nil
}

func connectSource(ctx context.Context, dsn string) (*pgx.Conn, error) {
	return pgx.Connect(ctx, dsn)
}

func normalizePostgresValue(value any) any {
	switch v := value.(type) {
	case nil:
		return nil
	case []byte:
		return string(v)
	case time.Time:
		return v.Format(time.RFC3339)
	default:
		return v
	}
}
