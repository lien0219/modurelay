-- In 323 PostgreSQL generated the name of this two-column CHECK. Keep
-- both IDs mandatory and positive; a receipt may now identify a self-release.
DO $$
DECLARE
    actor_check name;
BEGIN
    SELECT conname INTO STRICT actor_check
    FROM pg_constraint
    WHERE conrelid = 'billing_hold_waivers'::regclass
      AND contype = 'c'
      AND pg_get_constraintdef(oid) LIKE '%actor_id <> user_id%';
    EXECUTE format('ALTER TABLE billing_hold_waivers DROP CONSTRAINT %I', actor_check);
    ALTER TABLE billing_hold_waivers
        ADD CONSTRAINT billing_hold_waivers_actor_positive CHECK (actor_id > 0);
END $$;

-- Wallet history and the individual audit receipts remain indexed.
DROP INDEX billing_hold_waivers_budget;
