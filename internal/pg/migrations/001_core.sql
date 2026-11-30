-- EOI Core production schema.
-- All tenant tables are protected by RLS. The application must call
-- eoi_core.set_tenant() inside each transaction before reading or writing.

CREATE SCHEMA IF NOT EXISTS eoi_core;

CREATE OR REPLACE FUNCTION eoi_core.current_tenant() RETURNS text
LANGUAGE sql STABLE AS $$
  SELECT nullif(current_setting('app.tenant_id', true), '')
$$;

CREATE OR REPLACE FUNCTION eoi_core.set_tenant(p_tenant text) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
  IF p_tenant IS NULL OR length(trim(p_tenant)) = 0 THEN
    RAISE EXCEPTION 'tenant id is required';
  END IF;
  PERFORM set_config('app.tenant_id', p_tenant, true);
END $$;

CREATE TABLE IF NOT EXISTS eoi_core.tenant (
  tenant_id text PRIMARY KEY,
  name text NOT NULL,
  status text NOT NULL DEFAULT 'active',
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS eoi_core.model_package (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  version text NOT NULL,
  digest text NOT NULL,
  package_json jsonb NOT NULL,
  status text NOT NULL DEFAULT 'active',
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, version)
);

CREATE TABLE IF NOT EXISTS eoi_core.active_model (
  tenant_id text PRIMARY KEY REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  version text NOT NULL,
  digest text NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (tenant_id, version) REFERENCES eoi_core.model_package(tenant_id, version) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS eoi_core.entity_instance (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  type_name text NOT NULL,
  instance_id text NOT NULL,
  model_version text NOT NULL,
  state text NOT NULL,
  attributes jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, type_name, instance_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.entity_event (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  seq bigint NOT NULL,
  event_id text NOT NULL,
  type_name text NOT NULL,
  instance_id text NOT NULL,
  command text NOT NULL,
  from_state text NOT NULL,
  to_state text NOT NULL,
  actor_id text NOT NULL,
  actor_kind text NOT NULL,
  at timestamptz NOT NULL,
  prev_hash text NOT NULL DEFAULT '',
  hash text NOT NULL,
  PRIMARY KEY (tenant_id, seq)
);

CREATE TABLE IF NOT EXISTS eoi_core.grant_record (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  grant_id text NOT NULL,
  owner_id text NOT NULL,
  owner_kind text NOT NULL,
  actor_id text NOT NULL,
  capability text NOT NULL,
  entity_type text NOT NULL,
  entity_id text NOT NULL,
  permission text NOT NULL,
  risk text NOT NULL DEFAULT '',
  max_calls integer NOT NULL CHECK (max_calls > 0),
  used integer NOT NULL DEFAULT 0 CHECK (used >= 0),
  expires_at timestamptz NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  revoked_at timestamptz,
  PRIMARY KEY (tenant_id, grant_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.request_result (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  request_id text NOT NULL,
  grant_id text NOT NULL,
  entity_type text NOT NULL,
  entity_id text NOT NULL,
  state text NOT NULL,
  result_json jsonb NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, request_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.provider_manifest (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  provider_id text NOT NULL,
  kind text NOT NULL,
  capabilities jsonb NOT NULL DEFAULT '[]'::jsonb,
  environments jsonb NOT NULL DEFAULT '[]'::jsonb,
  permissions jsonb NOT NULL DEFAULT '[]'::jsonb,
  risk text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, provider_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.role_permission (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  role text NOT NULL,
  permission text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, role, permission)
);

CREATE TABLE IF NOT EXISTS eoi_core.approval_record (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  approval_id text NOT NULL,
  subject text NOT NULL,
  permission text NOT NULL,
  approver_id text NOT NULL,
  approved boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, approval_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.delegation_record (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  delegation_id text NOT NULL,
  from_actor text NOT NULL,
  to_actor text NOT NULL,
  permissions jsonb NOT NULL DEFAULT '[]'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, delegation_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.event_chain (
  tenant_id text PRIMARY KEY REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  last_seq bigint NOT NULL DEFAULT 0,
  last_hash text NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS eoi_core.audit_chain (
  tenant_id text PRIMARY KEY REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  last_seq bigint NOT NULL DEFAULT 0,
  last_hash text NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS eoi_core.audit_entry (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  seq bigint NOT NULL,
  actor_id text NOT NULL,
  action text NOT NULL,
  subject text NOT NULL,
  result text NOT NULL,
  prev_hash text NOT NULL,
  hash text NOT NULL,
  at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, seq)
);

CREATE INDEX IF NOT EXISTS entity_instance_state_idx
  ON eoi_core.entity_instance (tenant_id, type_name, state);
CREATE INDEX IF NOT EXISTS entity_event_instance_idx
  ON eoi_core.entity_event (tenant_id, type_name, instance_id, seq);
CREATE INDEX IF NOT EXISTS grant_record_actor_idx
  ON eoi_core.grant_record (tenant_id, actor_id, expires_at);
CREATE INDEX IF NOT EXISTS audit_entry_action_idx
  ON eoi_core.audit_entry (tenant_id, at);

DO $$
DECLARE
  table_name text;
BEGIN
  FOREACH table_name IN ARRAY ARRAY[
    'tenant', 'model_package', 'active_model', 'entity_instance', 'entity_event',
    'event_chain', 'grant_record', 'request_result', 'provider_manifest', 'role_permission',
    'approval_record', 'delegation_record', 'audit_chain', 'audit_entry'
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

