-- P11: make provider_connection the transport source of truth and project
-- every existing connection into the planner's capability catalog. New
-- connections are synchronized in CreateProvider/SetProviderEnabled; this
-- backfills rows created before that behavior existed. Existing catalog
-- metadata (quality, cost, risk) is preserved.
INSERT INTO eoi_core.capability_provider
  (tenant_id, provider_id, name, kind, capabilities, environments, risk, quality, cost_per_call, utilization, enabled)
SELECT c.tenant_id, c.provider_id, c.provider_id, 'software', c.capabilities,
       '[]'::jsonb, '', 80, 0, 0, c.enabled
FROM eoi_core.provider_connection c
ON CONFLICT (tenant_id, provider_id) DO NOTHING;

-- An "http" catalog entry without a connection has no endpoint and can never
-- be dispatched. Remove such orphan offers so planner and dispatcher agree.
DELETE FROM eoi_core.capability_provider p
WHERE p.kind = 'http'
  AND NOT EXISTS (
    SELECT 1 FROM eoi_core.provider_connection c
    WHERE c.tenant_id = p.tenant_id AND c.provider_id = p.provider_id
  );
