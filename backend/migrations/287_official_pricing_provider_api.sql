-- Allow verified observations from an authenticated canonical provider API.
-- "provider_api" indicates a source observed at the provider endpoint, NOT
-- a guarantee of globally complete or contract-specific pricing.
ALTER TABLE official_pricing_quotes
  DROP CONSTRAINT IF EXISTS official_pricing_quotes_attestation_check;
ALTER TABLE official_pricing_quotes
  ADD CONSTRAINT official_pricing_quotes_attestation_check
  CHECK (attestation IN ('operator_reviewed', 'provider_api'));
CREATE INDEX IF NOT EXISTS idx_official_pricing_quote_source_attestation
  ON official_pricing_quotes(provider, attestation, source_snapshot_id DESC);
