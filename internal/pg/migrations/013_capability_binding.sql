-- P6 binding persistence: a selected provider is a dated decision, not just a
-- transient view. Keeping it in PostgreSQL makes the choice auditable after a
-- restart or a provider fleet change.
CREATE TABLE IF NOT EXISTS eoi_core.capability_binding (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  capability_id text NOT NULL,
  providers jsonb NOT NULL DEFAULT '[]'::jsonb,
  selected jsonb NOT NULL DEFAULT '{}'::jsonb,
  reason text NOT NULL DEFAULT '',
  contract_version text NOT NULL DEFAULT '',
  score integer NOT NULL DEFAULT 0,
  selected_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL,
  PRIMARY KEY (tenant_id, capability_id)
);

CREATE INDEX IF NOT EXISTS capability_binding_expiry_idx
  ON eoi_core.capability_binding (tenant_id, expires_at);

ALTER TABLE eoi_core.capability_binding ENABLE ROW LEVEL SECURITY;
ALTER TABLE eoi_core.capability_binding FORCE ROW LEVEL SECURITY;
DROP POLICY IF EXISTS tenant_isolation ON eoi_core.capability_binding;
CREATE POLICY tenant_isolation ON eoi_core.capability_binding
  USING (tenant_id = eoi_core.current_tenant())
  WITH CHECK (tenant_id = eoi_core.current_tenant());

DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'eoi_app') THEN
    GRANT SELECT, INSERT, UPDATE, DELETE ON eoi_core.capability_binding TO eoi_app;
  END IF;
END $$;
