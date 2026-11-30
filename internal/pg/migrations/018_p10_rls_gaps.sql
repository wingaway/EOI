-- P10: close tenant-isolation gaps.
-- These four tables hold tenant data but were created without RLS, so the app
-- role could read another tenant's SCIM directory, role schema and event log
-- by setting a different app.tenant_id. Network offers/shares are explicitly
-- cross-tenant and plan_catalog / platform_audit / rate_limit_bucket /
-- platform_directory are platform-global, so they are intentionally excluded
-- from tenant RLS (documented in the P10 report).

DO $$
DECLARE
  table_name text;
BEGIN
  FOREACH table_name IN ARRAY ARRAY[
    'role_schema', 'scim_user', 'scim_group', 'data_change_event'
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
