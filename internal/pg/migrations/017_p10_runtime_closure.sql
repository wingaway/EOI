-- P10: close the runtime loop.
-- 1. A task carries the business input its command needs, so a capability
--    contract can be validated before a provider is called.
-- 2. Provider jobs carry a lease so a crashed worker cannot leave a job in
--    "running" forever, and a fencing token so a late completion from a stale
--    worker cannot overwrite the current owner's result.
-- 3. Async EEP jobs carry the same fencing token.
-- 4. Operating objectives record which EOM/model derived them.

ALTER TABLE eoi_core.operating_task
  ADD COLUMN IF NOT EXISTS input jsonb NOT NULL DEFAULT '{}'::jsonb;

ALTER TABLE eoi_core.provider_job
  ADD COLUMN IF NOT EXISTS lease_until timestamptz,
  ADD COLUMN IF NOT EXISTS lease_owner text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS fencing_token bigint NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS provider_job_lease_idx
  ON eoi_core.provider_job (status, lease_until);

ALTER TABLE eoi_core.eep_async_job
  ADD COLUMN IF NOT EXISTS fencing_token bigint NOT NULL DEFAULT 0;

ALTER TABLE eoi_core.operating_objective
  ADD COLUMN IF NOT EXISTS eom_id text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS model_version text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS derivation text NOT NULL DEFAULT '';

-- Device challenges must be verifiable, single-use and time-bounded.
ALTER TABLE eoi_core.device_registry
  ADD COLUMN IF NOT EXISTS public_key text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS challenge_expires_at timestamptz,
  ADD COLUMN IF NOT EXISTS challenge_used boolean NOT NULL DEFAULT false;

-- An autonomous run must state why it stopped, not just that it stopped.
ALTER TABLE eoi_core.agent_run
  ADD COLUMN IF NOT EXISTS outcome text NOT NULL DEFAULT '';
