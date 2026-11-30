-- P9 closure migration: close the remaining semantic/runtime gaps without
-- adding another public module shell.
--
-- 1. Grant cumulative limits, multi-approval, delegation accounting.
-- 2. Async EEP jobs and durable failure audit.
-- 3. Automatic operating facts and model-change decisions.
-- 4. Provider SLO, organization policy/quota, device offline state.
-- 5. Enterprise understanding and model drafts.

ALTER TABLE eoi_core.grant_record
  ADD COLUMN IF NOT EXISTS used_amount_cents bigint NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS approval_ids jsonb NOT NULL DEFAULT '[]'::jsonb,
  ADD COLUMN IF NOT EXISTS required_approvals integer NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS delegation_depth integer NOT NULL DEFAULT 0;

ALTER TABLE eoi_core.eep_session
  ADD COLUMN IF NOT EXISTS request_payload jsonb NOT NULL DEFAULT '{}'::jsonb,
  ADD COLUMN IF NOT EXISTS lease_until timestamptz,
  ADD COLUMN IF NOT EXISTS wait_reason text NOT NULL DEFAULT '';

ALTER TABLE eoi_core.device_registry
  ADD COLUMN IF NOT EXISTS capabilities jsonb NOT NULL DEFAULT '[]'::jsonb,
  ADD COLUMN IF NOT EXISTS challenge text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS challenge_at timestamptz;

ALTER TABLE eoi_core.operating_fact
  ADD COLUMN IF NOT EXISTS event_id text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS automatic boolean NOT NULL DEFAULT false;

CREATE UNIQUE INDEX IF NOT EXISTS operating_fact_event_unique
  ON eoi_core.operating_fact (tenant_id, metric_id, event_id)
  WHERE event_id <> '';

CREATE TABLE IF NOT EXISTS eoi_core.operating_metric_binding (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  metric_id text NOT NULL,
  event_type text NOT NULL,
  value_field text NOT NULL DEFAULT '',
  aggregation text NOT NULL DEFAULT 'latest',
  enabled boolean NOT NULL DEFAULT true,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, metric_id, event_type)
);

ALTER TABLE eoi_core.model_change_proposal
  ADD COLUMN IF NOT EXISTS decision text NOT NULL DEFAULT 'proposed',
  ADD COLUMN IF NOT EXISTS decided_by text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS decided_at timestamptz,
  ADD COLUMN IF NOT EXISTS applied_version text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS details jsonb NOT NULL DEFAULT '{}'::jsonb;

CREATE TABLE IF NOT EXISTS eoi_core.eep_async_job (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  job_id text NOT NULL,
  request_id text NOT NULL,
  grant_id text NOT NULL DEFAULT '',
  request_payload jsonb NOT NULL DEFAULT '{}'::jsonb,
  status text NOT NULL DEFAULT 'queued',
  attempts integer NOT NULL DEFAULT 0,
  lease_until timestamptz,
  last_error text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, job_id)
);
CREATE INDEX IF NOT EXISTS eep_async_job_claim_idx
  ON eoi_core.eep_async_job (status, created_at);

CREATE TABLE IF NOT EXISTS eoi_core.eep_failure_audit (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  audit_id text NOT NULL,
  session_id text NOT NULL DEFAULT '',
  request_id text NOT NULL DEFAULT '',
  grant_id text NOT NULL DEFAULT '',
  actor_id text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'failed',
  error_code text NOT NULL DEFAULT '',
  cause text NOT NULL DEFAULT '',
  payload jsonb NOT NULL DEFAULT '{}'::jsonb,
  recovered boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, audit_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.provider_metric (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  provider_id text NOT NULL,
  capability text NOT NULL,
  success boolean NOT NULL,
  latency_ms integer NOT NULL DEFAULT 0,
  observed_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS provider_metric_lookup_idx
  ON eoi_core.provider_metric (tenant_id, capability, observed_at DESC);

CREATE TABLE IF NOT EXISTS eoi_core.organization_policy (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  node_id text NOT NULL,
  allowed_capabilities jsonb NOT NULL DEFAULT '[]'::jsonb,
  denied_permissions jsonb NOT NULL DEFAULT '[]'::jsonb,
  max_concurrent_sessions integer NOT NULL DEFAULT 0,
  max_daily_calls integer NOT NULL DEFAULT 0,
  max_amount_cents bigint NOT NULL DEFAULT 0,
  allowed_data_classes jsonb NOT NULL DEFAULT '[]'::jsonb,
  environments jsonb NOT NULL DEFAULT '[]'::jsonb,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, node_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.device_offline_grant (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  device_id text NOT NULL,
  grant_id text NOT NULL,
  payload jsonb NOT NULL DEFAULT '{}'::jsonb,
  status text NOT NULL DEFAULT 'issued',
  expires_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, device_id, grant_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.device_outbox (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  device_id text NOT NULL,
  seq bigint NOT NULL,
  kind text NOT NULL,
  payload jsonb NOT NULL DEFAULT '{}'::jsonb,
  status text NOT NULL DEFAULT 'pending',
  attempts integer NOT NULL DEFAULT 0,
  last_error text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  delivered_at timestamptz,
  PRIMARY KEY (tenant_id, device_id, seq)
);

CREATE TABLE IF NOT EXISTS eoi_core.device_sync_state (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  device_id text NOT NULL,
  cursor bigint NOT NULL DEFAULT 0,
  last_sync timestamptz,
  PRIMARY KEY (tenant_id, device_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.enterprise_understanding (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  understanding_id text NOT NULL,
  subject text NOT NULL,
  payload jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, understanding_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.model_draft (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  draft_id text NOT NULL,
  package_json jsonb NOT NULL,
  status text NOT NULL DEFAULT 'draft',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, draft_id)
);

DO $$
DECLARE
  table_name text;
BEGIN
  FOREACH table_name IN ARRAY ARRAY[
    'operating_metric_binding', 'eep_async_job', 'eep_failure_audit',
    'provider_metric', 'organization_policy', 'device_offline_grant',
    'device_outbox', 'device_sync_state', 'enterprise_understanding',
    'model_draft'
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
      eoi_core.operating_metric_binding,
      eoi_core.eep_async_job,
      eoi_core.eep_failure_audit,
      eoi_core.provider_metric,
      eoi_core.organization_policy,
      eoi_core.device_offline_grant,
      eoi_core.device_outbox,
      eoi_core.device_sync_state,
      eoi_core.enterprise_understanding,
      eoi_core.model_draft
    TO eoi_app;
  END IF;
END $$;
