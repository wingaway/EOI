-- Commercial control plane: plans, usage, invoices, sessions, API keys,
-- provider connections/jobs, platform directory, and shared rate counters.

CREATE SCHEMA IF NOT EXISTS eoi_auth;

CREATE TABLE IF NOT EXISTS eoi_core.plan_catalog (
  plan_code text PRIMARY KEY,
  name text NOT NULL,
  monthly_price_cents bigint NOT NULL DEFAULT 0 CHECK (monthly_price_cents >= 0),
  execution_quota bigint NOT NULL DEFAULT 0,
  seat_quota integer NOT NULL DEFAULT 1 CHECK (seat_quota > 0),
  rate_limit integer NOT NULL DEFAULT 10 CHECK (rate_limit > 0),
  rate_burst integer NOT NULL DEFAULT 20 CHECK (rate_burst > 0),
  features jsonb NOT NULL DEFAULT '{}'::jsonb,
  active boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO eoi_core.plan_catalog
  (plan_code, name, monthly_price_cents, execution_quota, seat_quota, rate_limit, rate_burst, features)
VALUES
  ('free', 'Free', 0, 1000, 3, 10, 20, '{"sso":false,"api_keys":true}'::jsonb),
  ('team', 'Team', 29900, 25000, 25, 50, 100, '{"sso":true,"api_keys":true}'::jsonb),
  ('enterprise', 'Enterprise', 0, -1, 100, 200, 400, '{"sso":true,"api_keys":true,"custom_provider":true}'::jsonb)
ON CONFLICT (plan_code) DO NOTHING;

CREATE TABLE IF NOT EXISTS eoi_core.tenant_plan (
  tenant_id text PRIMARY KEY REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  plan_code text NOT NULL REFERENCES eoi_core.plan_catalog(plan_code),
  status text NOT NULL DEFAULT 'active',
  execution_quota bigint NOT NULL DEFAULT 1000,
  seat_quota integer NOT NULL DEFAULT 3,
  rate_limit integer NOT NULL DEFAULT 10,
  rate_burst integer NOT NULL DEFAULT 20,
  period_start date NOT NULL DEFAULT date_trunc('month', now())::date,
  period_end date NOT NULL DEFAULT (date_trunc('month', now()) + interval '1 month')::date,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS eoi_core.tenant_usage (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  period_start date NOT NULL,
  executions bigint NOT NULL DEFAULT 0 CHECK (executions >= 0),
  grants bigint NOT NULL DEFAULT 0 CHECK (grants >= 0),
  provider_calls bigint NOT NULL DEFAULT 0 CHECK (provider_calls >= 0),
  api_requests bigint NOT NULL DEFAULT 0 CHECK (api_requests >= 0),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, period_start)
);

CREATE TABLE IF NOT EXISTS eoi_core.invoice (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  invoice_id text NOT NULL,
  period_start date NOT NULL,
  period_end date NOT NULL,
  amount_cents bigint NOT NULL CHECK (amount_cents >= 0),
  currency text NOT NULL DEFAULT 'USD',
  status text NOT NULL DEFAULT 'draft',
  due_at timestamptz,
  paid_at timestamptz,
  description text NOT NULL DEFAULT '',
  stripe_session_id text,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, invoice_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.provider_connection (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  provider_id text NOT NULL,
  kind text NOT NULL DEFAULT 'http',
  endpoint text NOT NULL,
  capabilities jsonb NOT NULL DEFAULT '[]'::jsonb,
  auth_ciphertext text NOT NULL DEFAULT '',
  auth_key_id text NOT NULL DEFAULT '',
  hmac_ciphertext text NOT NULL DEFAULT '',
  hmac_key_id text NOT NULL DEFAULT '',
  enabled boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, provider_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.provider_job (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  job_id text NOT NULL,
  request_id text NOT NULL,
  provider_id text NOT NULL,
  capability text NOT NULL,
  payload jsonb NOT NULL,
  status text NOT NULL DEFAULT 'pending',
  attempts integer NOT NULL DEFAULT 0,
  max_attempts integer NOT NULL DEFAULT 8,
  next_attempt_at timestamptz NOT NULL DEFAULT now(),
  last_error text NOT NULL DEFAULT '',
  response_status integer,
  response_body text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  finished_at timestamptz,
  PRIMARY KEY (tenant_id, job_id),
  UNIQUE (tenant_id, request_id, provider_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.platform_directory (
  tenant_id text PRIMARY KEY,
  name text NOT NULL,
  status text NOT NULL DEFAULT 'active',
  plan_code text NOT NULL DEFAULT 'free',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS eoi_core.platform_audit (
  seq bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  actor_id text NOT NULL,
  action text NOT NULL,
  subject text NOT NULL,
  result text NOT NULL,
  prev_hash text NOT NULL DEFAULT '',
  hash text NOT NULL,
  at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS eoi_core.rate_limit_counter (
  bucket text NOT NULL,
  window_start timestamptz NOT NULL,
  count integer NOT NULL DEFAULT 1,
  PRIMARY KEY (bucket, window_start)
);

CREATE TABLE IF NOT EXISTS eoi_auth.auth_session (
  token_hash text PRIMARY KEY,
  tenant_id text NOT NULL,
  actor_id text NOT NULL,
  actor_type text NOT NULL DEFAULT 'human',
  roles jsonb NOT NULL DEFAULT '[]'::jsonb,
  permissions jsonb NOT NULL DEFAULT '[]'::jsonb,
  issuer text NOT NULL DEFAULT '',
  subject text NOT NULL DEFAULT '',
  csrf text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL,
  revoked_at timestamptz
);

CREATE TABLE IF NOT EXISTS eoi_auth.api_key (
  key_hash text PRIMARY KEY,
  tenant_id text NOT NULL,
  actor_id text NOT NULL,
  actor_type text NOT NULL DEFAULT 'software',
  roles jsonb NOT NULL DEFAULT '[]'::jsonb,
  permissions jsonb NOT NULL DEFAULT '[]'::jsonb,
  prefix text NOT NULL,
  name text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz,
  revoked_at timestamptz
);

CREATE INDEX IF NOT EXISTS invoice_tenant_status_idx ON eoi_core.invoice (tenant_id, status, due_at);
CREATE INDEX IF NOT EXISTS provider_job_due_idx ON eoi_core.provider_job (status, next_attempt_at);
CREATE INDEX IF NOT EXISTS auth_session_expiry_idx ON eoi_auth.auth_session (expires_at);

DO $$
DECLARE
  table_name text;
BEGIN
  FOREACH table_name IN ARRAY ARRAY[
    'tenant_plan', 'tenant_usage', 'invoice', 'provider_connection', 'provider_job'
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
    GRANT USAGE ON SCHEMA eoi_core, eoi_auth TO eoi_app;
    GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA eoi_core TO eoi_app;
    GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA eoi_auth TO eoi_app;
    GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA eoi_core TO eoi_app;
    ALTER DEFAULT PRIVILEGES IN SCHEMA eoi_core
      GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO eoi_app;
    ALTER DEFAULT PRIVILEGES IN SCHEMA eoi_auth
      GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO eoi_app;
  END IF;
END $$;
