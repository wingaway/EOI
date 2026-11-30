-- P5 runtime state that must survive a process restart and be visible from
-- every API instance. Organization and device tables stay tenant-scoped and
-- use the same tenant isolation policy as the rest of eoi_core. Capability
-- network offers/shares are intentionally cross-tenant, so they are protected
-- by API authorization and explicit share edges rather than tenant RLS.
CREATE TABLE IF NOT EXISTS eoi_core.organization_node (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  node_id text NOT NULL,
  name text NOT NULL,
  parent_id text NOT NULL DEFAULT '',
  kind text NOT NULL DEFAULT 'business_unit',
  model_package_id text NOT NULL DEFAULT '',
  capabilities jsonb NOT NULL DEFAULT '[]'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, node_id)
);

CREATE INDEX IF NOT EXISTS organization_node_parent_idx
  ON eoi_core.organization_node (tenant_id, parent_id);

CREATE TABLE IF NOT EXISTS eoi_core.device_registry (
  tenant_id text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  device_id text NOT NULL,
  name text NOT NULL,
  kind text NOT NULL DEFAULT 'edge_agent',
  public_key text NOT NULL,
  fingerprint text NOT NULL,
  trusted boolean NOT NULL DEFAULT false,
  status text NOT NULL DEFAULT 'registered',
  last_heartbeat timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, device_id)
);

CREATE TABLE IF NOT EXISTS eoi_core.capability_network_offer (
  offer_id text PRIMARY KEY,
  owner_tenant text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  owner_node_id text NOT NULL DEFAULT '',
  capability text NOT NULL,
  name text NOT NULL DEFAULT '',
  environments jsonb NOT NULL DEFAULT '[]'::jsonb,
  visibility text NOT NULL DEFAULT 'private',
  quality integer NOT NULL DEFAULT 0,
  price_cents bigint NOT NULL DEFAULT 0,
  currency text NOT NULL DEFAULT '',
  contract_id text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'published',
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS capability_network_offer_owner_idx
  ON eoi_core.capability_network_offer (owner_tenant, capability);

CREATE TABLE IF NOT EXISTS eoi_core.capability_network_share (
  offer_id text NOT NULL REFERENCES eoi_core.capability_network_offer(offer_id) ON DELETE CASCADE,
  to_tenant text NOT NULL REFERENCES eoi_core.tenant(tenant_id) ON DELETE CASCADE,
  granted_by text NOT NULL,
  expires_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (offer_id, to_tenant)
);

CREATE INDEX IF NOT EXISTS capability_network_share_viewer_idx
  ON eoi_core.capability_network_share (to_tenant, expires_at);

DO $$
DECLARE
  table_name text;
BEGIN
  FOREACH table_name IN ARRAY ARRAY['organization_node', 'device_registry'] LOOP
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
    GRANT SELECT, INSERT, UPDATE, DELETE ON eoi_core.organization_node TO eoi_app;
    GRANT SELECT, INSERT, UPDATE, DELETE ON eoi_core.device_registry TO eoi_app;
    GRANT SELECT, INSERT, UPDATE, DELETE ON eoi_core.capability_network_offer TO eoi_app;
    GRANT SELECT, INSERT, UPDATE, DELETE ON eoi_core.capability_network_share TO eoi_app;
  END IF;
END $$;
