-- P5: AI proposals must name a natural-person accountable owner.
ALTER TABLE eoi_core.agent_proposal
    ADD COLUMN IF NOT EXISTS accountable_owner text NOT NULL DEFAULT '';

COMMENT ON COLUMN eoi_core.agent_proposal.accountable_owner IS
    'Natural person responsible for the AI proposal; empty is allowed only for legacy/human rows.';
