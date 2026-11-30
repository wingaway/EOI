-- P10: organization membership. The org tree previously described units only;
-- no table bound people (OIDC/SCIM users) to a node with a role. Membership is
-- tenant data and gets the same RLS enforcement as every other tenant table.

CREATE TABLE IF NOT EXISTS eoi_core.organization_member (
  tenant_id  text        NOT NULL,
  member_id  text        NOT NULL,
  node_id    text        NOT NULL,
  user_id    text        NOT NULL,
  name       text        NOT NULL,
  role       text        NOT NULL DEFAULT 'member',
  title      text        NOT NULL DEFAULT '',
  active     boolean     NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, member_id)
);

CREATE INDEX IF NOT EXISTS organization_member_node_idx
  ON eoi_core.organization_member (tenant_id, node_id);
CREATE UNIQUE INDEX IF NOT EXISTS organization_member_user_idx
  ON eoi_core.organization_member (tenant_id, user_id);

ALTER TABLE eoi_core.organization_member ENABLE ROW LEVEL SECURITY;
ALTER TABLE eoi_core.organization_member FORCE ROW LEVEL SECURITY;
DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_policies
    WHERE schemaname = 'eoi_core' AND tablename = 'organization_member' AND policyname = 'tenant_isolation'
  ) THEN
    CREATE POLICY tenant_isolation ON eoi_core.organization_member
      USING (tenant_id = eoi_core.current_tenant())
      WITH CHECK (tenant_id = eoi_core.current_tenant());
  END IF;
END $$;
