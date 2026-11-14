-- Opt-in billing override. Existing groups keep response-aware tier settlement.
ALTER TABLE groups
    ADD COLUMN IF NOT EXISTS force_openai_fast_billing BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN groups.force_openai_fast_billing IS
    'Force local OpenAI token billing to priority regardless of request or response tier; does not change upstream requests or historical usage';
