-- Opt-in, per-wallet maintenance, not a balance change or a release authority.
-- New holds only: allow settlement, resize and cleanup to drain existing work.
CREATE TABLE billing_hold_maintenance (
    operation_id uuid PRIMARY KEY,
    user_id bigint NOT NULL CHECK(user_id>0),
    started_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    expires_at timestamptz NOT NULL,
    started_by text NOT NULL DEFAULT session_user,
    resumed_at timestamptz,
    resumed_by text,
    CHECK (expires_at>started_at AND expires_at<=started_at+interval '30 minutes'),
    CHECK ((resumed_at IS NULL)=(resumed_by IS NULL))
);
CREATE INDEX billing_hold_maintenance_active ON billing_hold_maintenance(user_id, expires_at) WHERE resumed_at IS NULL;

-- Admission already holds the same per-wallet advisory lock as the CLI. A
-- statement trigger covers both insert paths (including older gateway builds)
-- with one check per statement, and rolls back the counter on rejection.
CREATE FUNCTION modurelay_hold_admission_guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM admitted h JOIN billing_hold_maintenance m ON m.user_id=h.user_id
               WHERE m.resumed_at IS NULL AND m.expires_at>statement_timestamp()) THEN
        RAISE EXCEPTION 'wallet in hold maintenance' USING ERRCODE='23514', CONSTRAINT='billing_hold_maintenance_active';
    END IF;
    RETURN NULL;
END $$;
CREATE TRIGGER hold_admission_maintenance AFTER INSERT ON billing_balance_reservations
    REFERENCING NEW TABLE AS admitted FOR EACH STATEMENT EXECUTE FUNCTION modurelay_hold_admission_guard();
