-- Cluster-wide operator interlock. No TTL: a restart, lost CLI reply or
-- long maintenance window must not silently authorize automatic releases.
SET LOCAL lock_timeout = '3s';
CREATE TABLE billing_hold_recovery_pauses (
    operation_id uuid PRIMARY KEY,
    paused_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    paused_by text NOT NULL DEFAULT session_user,
    resumed_at timestamptz,
    resumed_by text,
    CHECK ((resumed_at IS NULL) = (resumed_by IS NULL))
);
CREATE UNIQUE INDEX billing_hold_one_recovery_pause ON billing_hold_recovery_pauses ((true)) WHERE resumed_at IS NULL;

-- Synchronize the operator commit with in-flight decisions, including callers
-- of the old apply function. Readers do not block each other. Check the pause
-- in a fresh statement AFTER obtaining the shared transaction lock.
CREATE FUNCTION modurelay_guard_hold_recovery() RETURNS trigger LANGUAGE plpgsql VOLATILE AS $$
BEGIN
    IF NOT pg_try_advisory_xact_lock_shared(hashtextextended('hold-recovery-control',0)) THEN
        RAISE EXCEPTION 'hold recovery mode changing' USING ERRCODE='55P03';
    END IF;
    IF EXISTS (SELECT 1 FROM billing_hold_recovery_pauses WHERE resumed_at IS NULL) THEN
        RAISE EXCEPTION 'hold recovery in patrol-only mode' USING ERRCODE='23514', CONSTRAINT='billing_hold_recovery_paused';
    END IF;
    RETURN NEW;
END $$;
-- Do not block proof INSERT, patrol, normal monetary settlement, or manual review.
CREATE TRIGGER hold_recovery_interlock BEFORE UPDATE OF outcome,conflict_at,claims ON billing_balance_release_proofs
    FOR EACH ROW WHEN (OLD.completed_at IS NULL AND OLD.conflict_at IS NULL)
    EXECUTE FUNCTION modurelay_guard_hold_recovery();
