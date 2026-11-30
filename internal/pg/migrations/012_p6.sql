-- P6/D2: Task is plan-only; execution facts live in operating_execution.
-- Backfill is intentionally not inferred: historical task columns were
-- denormalized copies and are dropped so no new code can read them.
ALTER TABLE eoi_core.operating_task
  DROP COLUMN IF EXISTS assignee,
  DROP COLUMN IF EXISTS provider_id,
  DROP COLUMN IF EXISTS provider_kind,
  DROP COLUMN IF EXISTS outcome,
  DROP COLUMN IF EXISTS attempts;

CREATE INDEX IF NOT EXISTS operating_execution_request_idx
  ON eoi_core.operating_execution (tenant_id, request_id);

-- M3: provider jobs carry the EEP session and operating execution that
-- produced them, so a terminal failure can be recorded as an open unknown and
-- reflected back onto the execution fact.
ALTER TABLE eoi_core.provider_job
  ADD COLUMN IF NOT EXISTS session_id text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS execution_id text NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS provider_job_execution_idx
  ON eoi_core.provider_job (tenant_id, execution_id);

-- M5: the change-event log is durable and tenant-scoped. A global sequence is
-- fine because List is always filtered by tenant/contract and ordered by seq.
CREATE TABLE IF NOT EXISTS eoi_core.data_change_event (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  event_id text NOT NULL,
  contract_id text NOT NULL,
  operation text NOT NULL,
  payload jsonb NOT NULL DEFAULT '{}'::jsonb,
  sequence bigserial NOT NULL,
  occurred_at timestamptz NOT NULL DEFAULT now(),
  source text NOT NULL DEFAULT '',
  PRIMARY KEY (tenant_id, event_id)
);

CREATE INDEX IF NOT EXISTS data_change_event_sequence_idx
  ON eoi_core.data_change_event (tenant_id, contract_id, sequence);

-- M5: role schemas are tenant data, not process state, and the UI reads them
-- through the full API.
CREATE TABLE IF NOT EXISTS eoi_core.role_schema (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  entity_type text NOT NULL,
  role text NOT NULL,
  fields jsonb NOT NULL DEFAULT '[]'::jsonb,
  actions jsonb NOT NULL DEFAULT '[]'::jsonb,
  hidden_fields jsonb NOT NULL DEFAULT '[]'::jsonb,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, entity_type, role)
);

-- M9: SCIM-provisioned users and groups are tenant data. Roles are carried as
-- group names so the existing role_permission table can authorize them.
CREATE TABLE IF NOT EXISTS eoi_core.scim_user (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  user_id text NOT NULL,
  external_id text NOT NULL DEFAULT '',
  user_name text NOT NULL,
  active boolean NOT NULL DEFAULT true,
  emails jsonb NOT NULL DEFAULT '[]'::jsonb,
  groups jsonb NOT NULL DEFAULT '[]'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, user_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.scim_group (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  group_id text NOT NULL,
  name text NOT NULL,
  members jsonb NOT NULL DEFAULT '[]'::jsonb,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, group_id)
);

DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'eoi_app') THEN
    GRANT USAGE, SELECT ON SEQUENCE eoi_core.data_change_event_sequence_seq TO eoi_app;
    GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA eoi_core TO eoi_app;
  END IF;
END $$;


