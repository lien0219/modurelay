-- Migration 317 gave this multi-column CHECK a generated name. Replace
-- only the separation-of-duties rule, retaining the positive actor check,
-- applied_at pairing, expiry and all existing preview/receipt identities.
DO $$
DECLARE
    actor_check name;
BEGIN
    SELECT conname INTO STRICT actor_check
    FROM pg_constraint
    WHERE conrelid = 'billing_balance_review_batches'::regclass
      AND contype = 'c'
      AND pg_get_constraintdef(oid) LIKE '%applied_by <> prepared_by%';
    EXECUTE format('ALTER TABLE billing_balance_review_batches DROP CONSTRAINT %I', actor_check);
    ALTER TABLE billing_balance_review_batches
        ADD CONSTRAINT billing_balance_review_batches_applied_by_positive CHECK (applied_by > 0);
END $$;
