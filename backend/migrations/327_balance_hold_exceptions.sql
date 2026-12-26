-- Exceptional releases are explicit platform losses, never provider proof.
-- NULL means a legacy log/key is unavailable, not a synthetic error or API key.
ALTER TABLE billing_hold_waivers ADD COLUMN risk_reference text
    CHECK (risk_reference IS NULL OR (reason='legacy_holds' AND risk_reference ~ '^[a-zA-Z0-9][a-zA-Z0-9_.:-]{2,127}$'));
CREATE UNIQUE INDEX billing_hold_exception_reference ON billing_hold_waivers(risk_reference) WHERE risk_reference IS NOT NULL;
ALTER TABLE billing_balance_review_audit
    ALTER COLUMN error_id DROP NOT NULL,
    ALTER COLUMN api_key_id DROP NOT NULL,
    ADD COLUMN exception_kind text,
    ADD COLUMN exception_detail jsonb,
    ADD CONSTRAINT billing_hold_exception_identity CHECK (
        (exception_kind IS NULL AND error_id IS NOT NULL AND api_key_id IS NOT NULL) OR
        (exception_kind IS NOT NULL AND exception_kind IN ('zero_usage','orphan','upstream_uncertain')
         AND evidence_kind='platform_waiver' AND waiver_id IS NOT NULL AND evidence_snapshot IS NOT NULL
         AND exception_detail IS NOT NULL));
