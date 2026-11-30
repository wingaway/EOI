-- P4-C: execution sessions, evidence, adapter registry and unknown-result queue.
-- Additive migration: execution remains compatible with request_result.

CREATE TABLE IF NOT EXISTS eoi_core.eep_session (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  session_id text NOT NULL,
  request_id text NOT NULL,
  grant_id text NOT NULL DEFAULT '',
  actor_id text NOT NULL,
  owner_id text NOT NULL DEFAULT '',
  adapter_kind text NOT NULL DEFAULT 'software',
  capability text NOT NULL DEFAULT '',
  entity_type text NOT NULL DEFAULT '',
  entity_id text NOT NULL DEFAULT '',
  command text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'requested',
  state text NOT NULL DEFAULT '',
  result_json jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, session_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.eep_event (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  session_id text NOT NULL,
  seq integer NOT NULL,
  type text NOT NULL,
  detail text NOT NULL DEFAULT '',
  at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, session_id, seq)
);

CREATE TABLE IF NOT EXISTS eoi_core.eep_evidence (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  evidence_id text NOT NULL,
  session_id text NOT NULL,
  kind text NOT NULL,
  uri text NOT NULL DEFAULT '',
  sha256 text NOT NULL DEFAULT '',
  detail jsonb NOT NULL DEFAULT '{}'::jsonb,
  at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, evidence_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.eep_unknown_result (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  unknown_id text NOT NULL,
  session_id text NOT NULL,
  request_id text NOT NULL,
  status text NOT NULL DEFAULT 'open',
  payload jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  resolved_at timestamptz,
  resolved_by text NOT NULL DEFAULT '',
  PRIMARY KEY (tenant_id, unknown_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.eep_adapter (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  adapter_id text NOT NULL,
  kind text NOT NULL,
  endpoint text NOT NULL DEFAULT '',
  enabled boolean NOT NULL DEFAULT true,
  config jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, adapter_id)
);

CREATE INDEX IF NOT EXISTS eep_session_request_idx
  ON eoi_core.eep_session (tenant_id, request_id);
CREATE INDEX IF NOT EXISTS eep_unknown_status_idx
  ON eoi_core.eep_unknown_result (tenant_id, status, created_at DESC);

DO $$
DECLARE
  table_name text;
BEGIN
  FOREACH table_name IN ARRAY ARRAY['eep_session', 'eep_event', 'eep_evidence', 'eep_unknown_result', 'eep_adapter'] LOOP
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
