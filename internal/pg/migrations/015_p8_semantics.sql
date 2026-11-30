-- P8 semantic closure: signed models, authorization-chain grants, full EEP
-- session lifecycle, operating facts and model-change proposals.

ALTER TABLE eoi_core.model_package
  ADD COLUMN IF NOT EXISTS signature jsonb;

ALTER TABLE eoi_core.grant_record
  ADD COLUMN IF NOT EXISTS issuer_id text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS authorizer_id text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS actor_kind text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS scope jsonb NOT NULL DEFAULT '{}'::jsonb,
  ADD COLUMN IF NOT EXISTS limits jsonb NOT NULL DEFAULT '{}'::jsonb,
  ADD COLUMN IF NOT EXISTS risk_class text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS risk_reasons jsonb NOT NULL DEFAULT '[]'::jsonb,
  ADD COLUMN IF NOT EXISTS not_before timestamptz,
  ADD COLUMN IF NOT EXISTS approval_id text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS decision_id text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS policy_version text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS delegated_from text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS signature text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS signature_key_id text NOT NULL DEFAULT '';

ALTER TABLE eoi_core.eep_session
  ADD COLUMN IF NOT EXISTS requester_id text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS authorizer_id text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS execution_status text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS business_result text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS verification_status text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS confidence integer NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS error_code text NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS eoi_core.operating_fact (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  fact_id text NOT NULL,
  metric_id text NOT NULL,
  goal_id text NOT NULL DEFAULT '',
  value numeric NOT NULL,
  unit text NOT NULL DEFAULT '',
  source text NOT NULL DEFAULT '',
  evidence text NOT NULL DEFAULT '',
  recorded_at timestamptz NOT NULL DEFAULT now(),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, fact_id)
);
CREATE INDEX IF NOT EXISTS operating_fact_metric_time
  ON eoi_core.operating_fact (tenant_id, metric_id, recorded_at DESC);

CREATE TABLE IF NOT EXISTS eoi_core.model_change_proposal (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  proposal_id text NOT NULL,
  objective_id text NOT NULL DEFAULT '',
  goal_id text NOT NULL DEFAULT '',
  metric_id text NOT NULL DEFAULT '',
  actual numeric NOT NULL DEFAULT 0,
  target numeric NOT NULL DEFAULT 0,
  variance numeric NOT NULL DEFAULT 0,
  status text NOT NULL DEFAULT 'proposed',
  recommendation text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, proposal_id)
);

DO $$
DECLARE
  table_name text;
BEGIN
  FOREACH table_name IN ARRAY ARRAY['operating_fact', 'model_change_proposal']
  LOOP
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
    GRANT SELECT, INSERT, UPDATE, DELETE ON eoi_core.operating_fact TO eoi_app;
    GRANT SELECT, INSERT, UPDATE, DELETE ON eoi_core.model_change_proposal TO eoi_app;
  END IF;
END $$;
