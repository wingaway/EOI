package pg

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type rlsFixture struct {
	table string
	sql   string
}

// TestFullRLSMatrix exercises every 006 full-EOI table: structure (RLS + FORCE
// + tenant_isolation policy) and behavior (two tenants each with one row, each
// tenant sees exactly its own row through an unfiltered SELECT).
func TestFullRLSMatrix(t *testing.T) {
	dsn := testDSN(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	svc := New(pool)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	tenantA := "rls-a-" + suffix
	tenantB := "rls-b-" + suffix
	for _, tenant := range []string{tenantA, tenantB} {
		if err := svc.EnsureTenant(ctx, tenant, "RLS matrix"); err != nil {
			t.Fatal(err)
		}
		defer func(t string) { _ = svc.ResetTenant(ctx, t) }(tenant)
	}

	fixtures := []rlsFixture{
		{"model_release_event", `INSERT INTO eoi_core.model_release_event (tenant_id, seq, version, action, actor_id) VALUES ($1,1,'1.0.0','created','rls')`},
		{"operating_goal", `INSERT INTO eoi_core.operating_goal (tenant_id, goal_id, name, owner) VALUES ($1,'g','goal','rls')`},
		{"operating_activity", `INSERT INTO eoi_core.operating_activity (tenant_id, activity_id, goal_id) VALUES ($1,'a','g')`},
		{"operating_task", `INSERT INTO eoi_core.operating_task (tenant_id, task_id, activity_id, name, owner, capability) VALUES ($1,'t','a','task','rls','cap')`},
		{"operating_outcome", `INSERT INTO eoi_core.operating_outcome (tenant_id, activity_id, total) VALUES ($1,'a',1)`},
		{"capability_definition", `INSERT INTO eoi_core.capability_definition (tenant_id, capability_id, name) VALUES ($1,'cap','cap')`},
		{"organization_member", `INSERT INTO eoi_core.organization_member (tenant_id, member_id, node_id, user_id, name, role) VALUES ($1,'member','node','user','Member','manager')`},
		{"capability_provider", `INSERT INTO eoi_core.capability_provider (tenant_id, provider_id) VALUES ($1,'provider')`},
		{"capability_score", `INSERT INTO eoi_core.capability_score (tenant_id, capability_id, score) VALUES ($1,'cap',80)`},
		{"data_contract", `INSERT INTO eoi_core.data_contract (tenant_id, contract_id, name, system_of_record) VALUES ($1,'contract','contract','fixture')`},
		{"data_connector", `INSERT INTO eoi_core.data_connector (tenant_id, connector_id, name, kind, url) VALUES ($1,'connector','connector','fixture','fixture://demo/sales_orders')`},
		{"data_sync_run", `INSERT INTO eoi_core.data_sync_run (tenant_id, run_id, connector_id, status, started_at) VALUES ($1,'run','connector','completed',now())`},
		{"data_snapshot", `INSERT INTO eoi_core.data_snapshot (tenant_id, connector_id, contract_id, row_no, payload) VALUES ($1,'connector','contract',1,'{}'::jsonb)`},
		{"data_access_request", `INSERT INTO eoi_core.data_access_request (tenant_id, request_id, actor_id, purpose, contract_id) VALUES ($1,'request','rls','review','contract')`},
		{"agent_profile", `INSERT INTO eoi_core.agent_profile (tenant_id, agent_id, name) VALUES ($1,'agent','agent')`},
		{"agent_run", `INSERT INTO eoi_core.agent_run (tenant_id, run_id, agent_id, goal) VALUES ($1,'run','agent','goal')`},
		{"agent_proposal", `INSERT INTO eoi_core.agent_proposal (tenant_id, proposal_id, actor_id, capability, entity_type, entity_id, command) VALUES ($1,'proposal','agent','cap','SalesOrder','o1','ConfirmOrder')`},
		{"policy_rule", `INSERT INTO eoi_core.policy_rule (tenant_id, policy_id, name, effect) VALUES ($1,'policy','policy','allow')`},
		{"policy_decision", `INSERT INTO eoi_core.policy_decision (tenant_id, seq, actor_id, permission, allowed) VALUES ($1,1,'rls','data.read',true)`},
		{"risk_record", `INSERT INTO eoi_core.risk_record (tenant_id, risk_id, title) VALUES ($1,'risk','risk')`},
		{"trust_score", `INSERT INTO eoi_core.trust_score (tenant_id, actor_id, score) VALUES ($1,'rls',80)`},
		{"delegation_grant", `INSERT INTO eoi_core.delegation_grant (tenant_id, delegation_id, from_actor, to_actor, permissions) VALUES ($1,'delegation','rls','rls2','[]'::jsonb)`},
		// 018 closed these tenant-data tables that 006 left without RLS.
		{"role_schema", `INSERT INTO eoi_core.role_schema (tenant_id, entity_type, role, fields, actions, hidden_fields) VALUES ($1,'SalesOrder','manager','[]'::jsonb,'[]'::jsonb,'[]'::jsonb)`},
		{"scim_user", `INSERT INTO eoi_core.scim_user (tenant_id, user_id, user_name, active, emails, groups) VALUES ($1,'scim-1','rls@example.com',true,'[]'::jsonb,'[]'::jsonb)`},
		{"scim_group", `INSERT INTO eoi_core.scim_group (tenant_id, group_id, name, members) VALUES ($1,'group-1','rls group','[]'::jsonb)`},
		{"data_change_event", `INSERT INTO eoi_core.data_change_event (tenant_id, event_id, contract_id, operation, payload) VALUES ($1,'event-1','contract','upsert','{}'::jsonb)`},
	}

	for _, tenant := range []string{tenantA, tenantB} {
		for _, fixture := range fixtures {
			fixture := fixture
			err := TenantTx(ctx, pool, tenant, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, fixture.sql, tenant)
				return err
			})
			if err != nil {
				t.Fatalf("seed %s for %s: %v", fixture.table, tenant, err)
			}
		}
	}

	// Structural checks need an owner connection; behavioral checks need a
	// non-bypassing role, otherwise RLS is silently ignored by a superuser.
	behaviorPool := pool
	if appDSN := strings.TrimSpace(os.Getenv("EOI_PG_APP_DSN")); appDSN != "" {
		appPool, err := pgxpool.New(ctx, appDSN)
		if err != nil {
			t.Fatal(err)
		}
		defer appPool.Close()
		behaviorPool = appPool
	} else {
		var bypass bool
		if err := pool.QueryRow(ctx, `SELECT rolbypassrls OR rolsuper FROM pg_roles WHERE rolname=current_user`).Scan(&bypass); err == nil && bypass {
			t.Log("EOI_PG_APP_DSN not set and owner role bypasses RLS; structural checks only")
			behaviorPool = nil
		}
	}

	for _, fixture := range fixtures {
		var rls, force bool
		err := pool.QueryRow(ctx, `SELECT relrowsecurity, relforcerowsecurity
			FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
			WHERE n.nspname='eoi_core' AND c.relname=$1`, fixture.table).Scan(&rls, &force)
		if err != nil {
			t.Fatalf("inspect %s: %v", fixture.table, err)
		}
		if !rls || !force {
			t.Errorf("%s: rls=%v force=%v", fixture.table, rls, force)
		}
		var policies int
		err = pool.QueryRow(ctx, `SELECT count(*) FROM pg_policies
			WHERE schemaname='eoi_core' AND tablename=$1 AND policyname='tenant_isolation'`, fixture.table).Scan(&policies)
		if err != nil || policies != 1 {
			t.Errorf("%s: tenant_isolation policies=%d err=%v", fixture.table, policies, err)
		}
	}

	if behaviorPool == nil {
		return
	}
	for _, fixture := range fixtures {
		for _, tenant := range []string{tenantA, tenantB} {
			var count int
			err := TenantTx(ctx, behaviorPool, tenant, func(tx pgx.Tx) error {
				return tx.QueryRow(ctx, `SELECT count(*) FROM eoi_core.`+fixture.table).Scan(&count)
			})
			if err != nil {
				t.Fatalf("count %s as %s: %v", fixture.table, tenant, err)
			}
			if count != 1 {
				t.Errorf("%s as %s: count=%d, want 1 (RLS leak or missing seed)", fixture.table, tenant, count)
			}
		}
	}
	if err := VerifyTenantRLS(ctx, behaviorPool, tenantA); err != nil {
		t.Fatalf("VerifyTenantRLS: %v", err)
	}
}

func requireEnv(t *testing.T, key string) string {
	t.Helper()
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		t.Skip(key + " not set")
	}
	return value
}
