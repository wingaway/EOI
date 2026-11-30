-- Full EOI platform: model releases, operating runtime, capability network,
-- data integration, agents, and governance. All tenant tables are RLS-guarded.

ALTER TABLE eoi_core.model_package
  ADD COLUMN IF NOT EXISTS release_status text NOT NULL DEFAULT 'active',
  ADD COLUMN IF NOT EXISTS rollout_percent integer NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS previous_version text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS approved_by text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS approved_at timestamptz,
  ADD COLUMN IF NOT EXISTS notes text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS updated_at timestamptz NOT NULL DEFAULT now();

ALTER TABLE eoi_core.active_model
  ADD COLUMN IF NOT EXISTS gray_version text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS gray_percent integer NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS eoi_core.model_release_event (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  seq bigint NOT NULL,
  version text NOT NULL,
  action text NOT NULL,
  actor_id text NOT NULL,
  detail jsonb NOT NULL DEFAULT '{}'::jsonb,
  at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, seq)
);

CREATE TABLE IF NOT EXISTS eoi_core.operating_goal (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  goal_id text NOT NULL,
  name text NOT NULL,
  owner text NOT NULL,
  capability text NOT NULL DEFAULT '',
  metric text NOT NULL DEFAULT '',
  target double precision NOT NULL DEFAULT 0,
  status text NOT NULL DEFAULT 'active',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, goal_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.operating_activity (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  activity_id text NOT NULL,
  goal_id text NOT NULL,
  status text NOT NULL DEFAULT 'pending',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, activity_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.operating_task (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  task_id text NOT NULL,
  activity_id text NOT NULL,
  name text NOT NULL,
  owner text NOT NULL,
  capability text NOT NULL,
  depends_on jsonb NOT NULL DEFAULT '[]'::jsonb,
  status text NOT NULL DEFAULT 'pending',
  priority integer NOT NULL DEFAULT 0,
  risk text NOT NULL DEFAULT '',
  assignee text NOT NULL DEFAULT '',
  provider_id text NOT NULL DEFAULT '',
  outcome text NOT NULL DEFAULT '',
  attempts integer NOT NULL DEFAULT 0,
  max_attempts integer NOT NULL DEFAULT 3,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, task_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.operating_outcome (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  activity_id text NOT NULL,
  total integer NOT NULL DEFAULT 0,
  completed integer NOT NULL DEFAULT 0,
  failed integer NOT NULL DEFAULT 0,
  blocked integer NOT NULL DEFAULT 0,
  goal_met boolean NOT NULL DEFAULT false,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, activity_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.capability_definition (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  capability_id text NOT NULL,
  name text NOT NULL,
  category text NOT NULL DEFAULT '',
  description text NOT NULL DEFAULT '',
  risk text NOT NULL DEFAULT '',
  environments jsonb NOT NULL DEFAULT '[]'::jsonb,
  target_level integer NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, capability_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.capability_provider (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  provider_id text NOT NULL,
  name text NOT NULL DEFAULT '',
  kind text NOT NULL DEFAULT 'human',
  capabilities jsonb NOT NULL DEFAULT '[]'::jsonb,
  environments jsonb NOT NULL DEFAULT '[]'::jsonb,
  risk text NOT NULL DEFAULT '',
  quality integer NOT NULL DEFAULT 0,
  cost_per_call bigint NOT NULL DEFAULT 0,
  utilization integer NOT NULL DEFAULT 0,
  enabled boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, provider_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.capability_score (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  capability_id text NOT NULL,
  score integer NOT NULL DEFAULT 0,
  evidence jsonb NOT NULL DEFAULT '{}'::jsonb,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, capability_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.data_contract (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  contract_id text NOT NULL,
  name text NOT NULL,
  system_of_record text NOT NULL,
  classification text NOT NULL DEFAULT 'internal',
  fields jsonb NOT NULL DEFAULT '[]'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, contract_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.data_connector (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  connector_id text NOT NULL,
  name text NOT NULL,
  kind text NOT NULL DEFAULT 'http_json',
  url text NOT NULL,
  method text NOT NULL DEFAULT 'GET',
  mapping jsonb NOT NULL DEFAULT '{}'::jsonb,
  direction text NOT NULL DEFAULT 'inbound',
  auth_ciphertext text NOT NULL DEFAULT '',
  auth_key_id text NOT NULL DEFAULT '',
  enabled boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, connector_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.data_sync_run (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  run_id text NOT NULL,
  connector_id text NOT NULL,
  status text NOT NULL,
  records integer NOT NULL DEFAULT 0,
  error text NOT NULL DEFAULT '',
  started_at timestamptz NOT NULL,
  finished_at timestamptz,
  PRIMARY KEY (tenant_id, run_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.data_snapshot (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  connector_id text NOT NULL,
  contract_id text NOT NULL DEFAULT '',
  row_no integer NOT NULL,
  payload jsonb NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, connector_id, row_no)
);

CREATE TABLE IF NOT EXISTS eoi_core.data_access_request (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  request_id text NOT NULL,
  actor_id text NOT NULL,
  purpose text NOT NULL,
  contract_id text NOT NULL,
  fields jsonb NOT NULL DEFAULT '[]'::jsonb,
  classification text NOT NULL DEFAULT '',
  allowed boolean NOT NULL DEFAULT false,
  reason text NOT NULL DEFAULT '',
  masked jsonb NOT NULL DEFAULT '[]'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, request_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.agent_profile (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  agent_id text NOT NULL,
  name text NOT NULL,
  model text NOT NULL DEFAULT '',
  tools jsonb NOT NULL DEFAULT '[]'::jsonb,
  max_steps integer NOT NULL DEFAULT 8,
  budget_cents bigint NOT NULL DEFAULT 0,
  risk text NOT NULL DEFAULT '',
  enabled boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, agent_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.agent_run (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  run_id text NOT NULL,
  agent_id text NOT NULL,
  goal text NOT NULL,
  status text NOT NULL DEFAULT 'running',
  steps jsonb NOT NULL DEFAULT '[]'::jsonb,
  cost_cents bigint NOT NULL DEFAULT 0,
  error text NOT NULL DEFAULT '',
  started_at timestamptz NOT NULL DEFAULT now(),
  finished_at timestamptz,
  PRIMARY KEY (tenant_id, run_id)
);
ALTER TABLE eoi_core.agent_run
  ADD COLUMN IF NOT EXISTS updated_at timestamptz NOT NULL DEFAULT now();

CREATE TABLE IF NOT EXISTS eoi_core.agent_proposal (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  proposal_id text NOT NULL,
  agent_id text NOT NULL DEFAULT '',
  actor_id text NOT NULL,
  actor_kind text NOT NULL DEFAULT 'agent',
  capability text NOT NULL,
  entity_type text NOT NULL,
  entity_id text NOT NULL,
  command text NOT NULL,
  rationale text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'proposed',
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, proposal_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.policy_rule (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  policy_id text NOT NULL,
  name text NOT NULL,
  effect text NOT NULL,
  roles jsonb NOT NULL DEFAULT '[]'::jsonb,
  permissions jsonb NOT NULL DEFAULT '[]'::jsonb,
  risk text NOT NULL DEFAULT '',
  data_classes jsonb NOT NULL DEFAULT '[]'::jsonb,
  min_trust integer NOT NULL DEFAULT 0,
  environments jsonb NOT NULL DEFAULT '[]'::jsonb,
  enabled boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, policy_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.policy_decision (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  seq bigint NOT NULL,
  actor_id text NOT NULL,
  permission text NOT NULL,
  resource text NOT NULL DEFAULT '',
  risk text NOT NULL DEFAULT '',
  allowed boolean NOT NULL,
  reason text NOT NULL DEFAULT '',
  policy_id text NOT NULL DEFAULT '',
  at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, seq)
);

CREATE TABLE IF NOT EXISTS eoi_core.risk_record (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  risk_id text NOT NULL,
  title text NOT NULL,
  category text NOT NULL DEFAULT '',
  level text NOT NULL DEFAULT 'R2',
  owner text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'open',
  mitigation text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, risk_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.trust_score (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  actor_id text NOT NULL,
  score integer NOT NULL DEFAULT 0 CHECK (score >= 0 AND score <= 100),
  evidence jsonb NOT NULL DEFAULT '{}'::jsonb,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, actor_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.delegation_grant (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  delegation_id text NOT NULL,
  from_actor text NOT NULL,
  to_actor text NOT NULL,
  permissions jsonb NOT NULL DEFAULT '[]'::jsonb,
  expires_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, delegation_id)
);

CREATE INDEX IF NOT EXISTS operating_task_status_idx
  ON eoi_core.operating_task (tenant_id, status, priority DESC);
CREATE INDEX IF NOT EXISTS capability_provider_kind_idx
  ON eoi_core.capability_provider (tenant_id, kind, enabled);
CREATE INDEX IF NOT EXISTS data_sync_connector_idx
  ON eoi_core.data_sync_run (tenant_id, connector_id, started_at DESC);
CREATE INDEX IF NOT EXISTS agent_run_agent_idx
  ON eoi_core.agent_run (tenant_id, agent_id, started_at DESC);

DO $$
DECLARE
  table_name text;
BEGIN
  FOREACH table_name IN ARRAY ARRAY[
    'model_release_event', 'operating_goal', 'operating_activity', 'operating_task',
    'operating_outcome', 'capability_definition', 'capability_provider',
    'capability_score', 'data_contract', 'data_connector', 'data_sync_run',
    'data_snapshot', 'data_access_request', 'agent_profile', 'agent_run',
    'agent_proposal', 'policy_rule', 'policy_decision', 'risk_record',
    'trust_score', 'delegation_grant'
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
    GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA eoi_core TO eoi_app;
  END IF;
END $$;
