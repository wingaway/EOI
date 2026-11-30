-- Shared, PostgreSQL-backed token bucket for multi-instance API deployments.
CREATE TABLE IF NOT EXISTS eoi_core.rate_limit_bucket (
  key text PRIMARY KEY,
  tokens double precision NOT NULL DEFAULT 0,
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE OR REPLACE FUNCTION eoi_core.take_rate_limit(p_key text, p_rate double precision, p_burst double precision)
RETURNS boolean
LANGUAGE plpgsql
AS $$
DECLARE
  v_tokens double precision;
BEGIN
  INSERT INTO eoi_core.rate_limit_bucket (key, tokens, updated_at)
  VALUES (p_key, p_burst - 1, now())
  ON CONFLICT (key) DO UPDATE
    SET tokens = LEAST(p_burst,
          GREATEST(0, eoi_core.rate_limit_bucket.tokens) +
          EXTRACT(EPOCH FROM (now() - eoi_core.rate_limit_bucket.updated_at)) * p_rate) - 1,
        updated_at = now()
  RETURNING tokens INTO v_tokens;
  RETURN v_tokens >= 0;
END;
$$;
