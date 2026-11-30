-- Runtime role privileges. The role name is the compose default; change it if
-- your deployment uses a different least-privilege application role.
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'eoi_app') THEN
    GRANT USAGE ON SCHEMA eoi_core TO eoi_app;
    GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA eoi_core TO eoi_app;
    GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA eoi_core TO eoi_app;
    GRANT EXECUTE ON FUNCTION eoi_core.set_tenant(text) TO eoi_app;
    GRANT EXECUTE ON FUNCTION eoi_core.current_tenant() TO eoi_app;
    ALTER DEFAULT PRIVILEGES IN SCHEMA eoi_core
      GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO eoi_app;
  END IF;
END $$;
