package pg

import (
	"context"
	"embed"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrations embed.FS

func Open(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse postgres dsn: %w", err)
	}
	cfg.MaxConns = 20
	cfg.MinConns = 2
	cfg.MaxConnLifetime = time.Hour
	cfg.MaxConnIdleTime = 15 * time.Minute
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return pool, nil
}

func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		sql, err := migrations.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}
		if _, err := pool.Exec(ctx, string(sql)); err != nil {
			return fmt.Errorf("apply %s: %w", name, err)
		}
	}
	return nil
}

// MigrateRollback removes the EOI schemas in dependency order. This is the
// offline acceptance rollback: a fresh replay must then be able to recreate the
// complete schema from migration files.
func MigrateRollback(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, `
		DROP SCHEMA IF EXISTS eoi_auth CASCADE;
		DROP SCHEMA IF EXISTS eoi_core CASCADE;`); err != nil {
		return fmt.Errorf("rollback schemas: %w", err)
	}
	return nil
}

// MigrateReplay is the destructive offline acceptance path: rollback then apply
// every migration from zero.
func MigrateReplay(ctx context.Context, pool *pgxpool.Pool) error {
	if err := MigrateRollback(ctx, pool); err != nil {
		return err
	}
	return Migrate(ctx, pool)
}

// TenantTx opens one transaction and binds app.tenant_id with SET LOCAL.
// RLS policies on every core table read this setting.
func TenantTx(ctx context.Context, pool *pgxpool.Pool, tenantID string, fn func(pgx.Tx) error) error {
	if strings.TrimSpace(tenantID) == "" {
		return fmt.Errorf("tenant id is required")
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SELECT eoi_core.set_tenant($1)", tenantID); err != nil {
		return fmt.Errorf("bind tenant: %w", err)
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// VerifyTenantRLS fails closed if the connection role bypasses RLS and proves
// that the tenant GUC actually hides other tenants' rows on every sensitive
// table, not just on entity_instance.
func VerifyTenantRLS(ctx context.Context, pool *pgxpool.Pool, tenantID string) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	var user string
	var superuser, bypass bool
	if err := conn.QueryRow(ctx, `
		SELECT current_user, r.rolsuper, r.rolbypassrls
		  FROM pg_roles r
		 WHERE r.rolname = current_user`).Scan(&user, &superuser, &bypass); err != nil {
		return fmt.Errorf("read postgres role: %w", err)
	}
	if superuser || bypass {
		return fmt.Errorf("postgres role %s bypasses row-level security (superuser=%t bypassrls=%t)", user, superuser, bypass)
	}
	probes := []string{
		"entity_instance", "operating_task", "operating_outcome", "provider_job",
		"agent_run", "policy_decision", "audit_entry",
		"role_schema", "scim_user", "scim_group", "data_change_event", "organization_member",
	}
	return TenantTx(ctx, pool, tenantID, func(tx pgx.Tx) error {
		var got string
		if err := tx.QueryRow(ctx, "SELECT current_setting('app.tenant_id', true)").Scan(&got); err != nil {
			return err
		}
		if got != tenantID {
			return fmt.Errorf("tenant GUC is %q, want %q", got, tenantID)
		}
		for _, table := range probes {
			var leaked int
			query := fmt.Sprintf("SELECT count(*) FROM eoi_core.%s WHERE tenant_id <> $1", table)
			if err := tx.QueryRow(ctx, query, tenantID).Scan(&leaked); err != nil {
				return fmt.Errorf("RLS probe %s: %w", table, err)
			}
			if leaked > 0 {
				return fmt.Errorf("RLS probe %s: %d rows from other tenants are visible", table, leaked)
			}
		}
		return nil
	})
}
