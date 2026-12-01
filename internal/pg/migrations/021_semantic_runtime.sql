-- P12: make the semantic primitives part of the production path.
--
-- 1. Accountability is persisted per capability with named humans, so an
--    EOM/blocking check can resolve an owner without a JSON-only artifact.
-- 2. Capability portfolio assessments are stored as immutable evidence; the
--    current map remains queryable, while history survives a model change.
-- 3. Every model derivation stores its field-level migration plan, and every
--    replay reports what was migrated, skipped or rejected.

CREATE TABLE IF NOT EXISTS eoi_core.accountability_assignment (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  assignment_id text NOT NULL,
  capability text NOT NULL,
  owner_id text NOT NULL,
  quality_owner text NOT NULL DEFAULT '',
  change_approver text NOT NULL DEFAULT '',
  outcome_owner text NOT NULL DEFAULT '',
  authorization_owner text NOT NULL DEFAULT '',
  effective_from timestamptz NOT NULL DEFAULT now(),
  effective_to timestamptz,
  source text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, assignment_id)
);
CREATE INDEX IF NOT EXISTS accountability_assignment_capability_idx
  ON eoi_core.accountability_assignment (tenant_id, capability, effective_from DESC);

CREATE TABLE IF NOT EXISTS eoi_core.capability_portfolio_record (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  record_id text NOT NULL,
  assessment jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, record_id)
);
CREATE INDEX IF NOT EXISTS capability_portfolio_record_created_idx
  ON eoi_core.capability_portfolio_record (tenant_id, created_at DESC);

CREATE TABLE IF NOT EXISTS eoi_core.model_migration_run (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  run_id text NOT NULL,
  from_version text NOT NULL,
  to_version text NOT NULL,
  mode text NOT NULL DEFAULT 'preview',
  percent integer NOT NULL DEFAULT 100,
  status text NOT NULL DEFAULT 'planned',
  plan jsonb NOT NULL DEFAULT '{}'::jsonb,
  migrated bigint NOT NULL DEFAULT 0,
  skipped bigint NOT NULL DEFAULT 0,
  errors jsonb NOT NULL DEFAULT '[]'::jsonb,
  actor text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  completed_at timestamptz,
  PRIMARY KEY (tenant_id, run_id)
);
CREATE INDEX IF NOT EXISTS model_migration_run_version_idx
  ON eoi_core.model_migration_run (tenant_id, to_version, created_at DESC);

DO $$
DECLARE
  table_name text;
BEGIN
  FOREACH table_name IN ARRAY ARRAY[
    'accountability_assignment', 'capability_portfolio_record', 'model_migration_run'
  ] LOOP
    EXECUTE format('ALTER TABLE eoi_core.%I ENABLE ROW LEVEL SECURITY', table_name);
    EXECUTE format('ALTER TABLE eoi_core.%I FORCE ROW LEVEL SECURITY', table_name);
    IF NOT EXISTS (
      SELECT 1 FROM pg_policies
      WHERE schemaname = 'eoi_core' AND tablename = table_name AND policyname = 'tenant_isolation'
    ) THEN
      EXECUTE format(
        'CREATE POLICY tenant_isolation ON eoi_core.%I USING (tenant_id = eoi_core.current_tenant()) WITH CHECK (tenant_id = eoi_core.current_tenant())',
        table_name
      );
    END IF;
  END LOOP;
END $$;

DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'eoi_app') THEN
    GRANT SELECT, INSERT, UPDATE, DELETE ON
      eoi_core.accountability_assignment,
      eoi_core.capability_portfolio_record,
      eoi_core.model_migration_run
    TO eoi_app;
  END IF;
END $$;
