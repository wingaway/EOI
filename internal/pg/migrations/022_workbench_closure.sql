-- Bind an authorization grant to the exact command and model version it was
-- issued for. Without these columns a grant is only an entity+permission
-- capability and can authorize a different command on the same entity.
ALTER TABLE eoi_core.grant_record
    ADD COLUMN IF NOT EXISTS command TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS model_version TEXT NOT NULL DEFAULT '';

ALTER TABLE eoi_core.eep_session
    ADD COLUMN IF NOT EXISTS model_version TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS verified_by TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS verified_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS verification_note TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS grant_record_entity_idx
    ON eoi_core.grant_record (tenant_id, entity_type, entity_id, created_at DESC);

CREATE INDEX IF NOT EXISTS eep_session_entity_idx
    ON eoi_core.eep_session (tenant_id, entity_type, entity_id, created_at DESC);

-- Verification is an independent accountability act. Existing admin roles get
-- the permission explicitly; new tenants receive it from ProvisionTenant.
INSERT INTO eoi_core.role_permission (tenant_id, role, permission)
SELECT tenant_id, 'admin', 'execution.verify'
FROM eoi_core.tenant
ON CONFLICT DO NOTHING;
