-- P4-B: objective-driven operating runtime, execution records and measurable outcomes.
-- Additive migration: existing P2/P3 rows remain valid.

ALTER TABLE eoi_core.operating_task
  ADD COLUMN IF NOT EXISTS provider_kind text NOT NULL DEFAULT '';

ALTER TABLE eoi_core.operating_outcome
  ADD COLUMN IF NOT EXISTS metric text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS target double precision NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS actual double precision NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS variance double precision NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS direction text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS guardrails jsonb NOT NULL DEFAULT '[]'::jsonb,
  ADD COLUMN IF NOT EXISTS attribution jsonb NOT NULL DEFAULT '[]'::jsonb,
  ADD COLUMN IF NOT EXISTS evaluated_at timestamptz;

CREATE TABLE IF NOT EXISTS eoi_core.operating_objective (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  objective_id text NOT NULL,
  name text NOT NULL,
  owner text NOT NULL,
  metric text NOT NULL,
  target double precision NOT NULL DEFAULT 0,
  direction text NOT NULL DEFAULT 'increase',
  guardrails jsonb NOT NULL DEFAULT '[]'::jsonb,
  needs jsonb NOT NULL DEFAULT '[]'::jsonb,
  max_parallel integer NOT NULL DEFAULT 0,
  status text NOT NULL DEFAULT 'active',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, objective_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.operating_execution (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  execution_id text NOT NULL,
  task_id text NOT NULL,
  activity_id text NOT NULL DEFAULT '',
  provider_id text NOT NULL DEFAULT '',
  provider_kind text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'requested',
  request_id text NOT NULL DEFAULT '',
  grant_id text NOT NULL DEFAULT '',
  outcome text NOT NULL DEFAULT '',
  started_at timestamptz NOT NULL DEFAULT now(),
  finished_at timestamptz,
  evidence jsonb NOT NULL DEFAULT '[]'::jsonb,
  PRIMARY KEY (tenant_id, execution_id)
);

CREATE INDEX IF NOT EXISTS operating_objective_status_idx
  ON eoi_core.operating_objective (tenant_id, status, created_at DESC);
CREATE INDEX IF NOT EXISTS operating_execution_task_idx
  ON eoi_core.operating_execution (tenant_id, task_id, started_at DESC);

DO $$
DECLARE
  table_name text;
BEGIN
  FOREACH table_name IN ARRAY ARRAY['operating_objective', 'operating_execution'] LOOP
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
    GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA eoi_core TO eoi_app;
  END IF;
END $$;
