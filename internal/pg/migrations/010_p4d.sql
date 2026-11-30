-- P4-D: capability contracts are part of each capability definition.
ALTER TABLE eoi_core.capability_definition
  ADD COLUMN IF NOT EXISTS contract jsonb NOT NULL DEFAULT '{}'::jsonb;
