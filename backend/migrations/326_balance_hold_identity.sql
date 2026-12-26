-- Nullable by design: never invent a request identity or backfill a release.
-- Only bounded request metadata, never headers, credentials or request bodies.
ALTER TABLE billing_balance_reservations
    ADD COLUMN hold_origin jsonb,
    ADD COLUMN review_event jsonb;
