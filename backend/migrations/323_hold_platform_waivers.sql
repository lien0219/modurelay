-- A platform decision is NOT provider evidence. One immutable receipt per
-- operation, with one linked manual audit entry per released reservation.
CREATE TABLE billing_hold_waivers (
    id uuid PRIMARY KEY,
    user_id bigint NOT NULL CHECK (user_id > 0),
    actor_id bigint NOT NULL CHECK (actor_id > 0 AND actor_id <> user_id),
    reason text NOT NULL CHECK (reason IN ('upstream_failure','no_statement','legacy_holds','goodwill')),
    amount_usd numeric(32,8) NOT NULL CHECK (amount_usd > 0 AND amount_usd <> 'NaN'::numeric),
    reservation_ids uuid[] NOT NULL CHECK (cardinality(reservation_ids) BETWEEN 1 AND 100),
    digest text NOT NULL CHECK (length(digest)=64),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (id,user_id)
);
CREATE INDEX billing_hold_waivers_history ON billing_hold_waivers(user_id,created_at DESC,id);
CREATE INDEX billing_hold_waivers_budget ON billing_hold_waivers(actor_id,created_at);

ALTER TABLE billing_balance_review_audit
    ADD COLUMN waiver_id uuid,
    ADD FOREIGN KEY (waiver_id,user_id) REFERENCES billing_hold_waivers(id,user_id),
    DROP CONSTRAINT billing_balance_review_audit_evidence_kind_check,
    ADD CHECK ((evidence_kind IN ('confirmed_not_sent','provider_confirmed_unbilled') AND waiver_id IS NULL)
            OR (evidence_kind='platform_waiver' AND waiver_id IS NOT NULL AND batch_id IS NULL));
CREATE INDEX billing_balance_waiver_audit ON billing_balance_review_audit(waiver_id) WHERE waiver_id IS NOT NULL;
ALTER TABLE billing_hold_release_links DROP CONSTRAINT billing_hold_release_links_source_check,
    ADD CHECK (source IN ('automatic','single','batch','platform_waiver'));

-- Retain the settlement barrier at the DB boundary (including older callers).
-- As in 314, use a fresh snapshot AFTER taking the wallet lock. Only a missing
-- hold requires an audit lookup. A late charge must roll back its entire
-- debit/dedup transaction, not silently succeed against a released hold.
CREATE OR REPLACE FUNCTION modurelay_release_balance_holds(
    wallet_user_id bigint,
    hold_ids uuid[],
    deferred_request_ids text[],
    deferred_api_key_ids bigint[]
) RETURNS void
LANGUAGE plpgsql VOLATILE SECURITY INVOKER
AS $$
DECLARE
    target_ids uuid[] := COALESCE(hold_ids, '{}'::uuid[]);
    matched_ids uuid[];
    consistent boolean;
    removed_count bigint;
BEGIN
    IF cardinality(target_ids) = 0 AND COALESCE(cardinality(deferred_request_ids), 0) = 0 THEN
        RETURN;
    END IF;
    PERFORM pg_catalog.set_config('synchronous_commit', 'on', true);
    PERFORM pg_catalog.pg_advisory_xact_lock(pg_catalog.hashtextextended('billing-balance-reservations:' || wallet_user_id::text, 0));

    IF cardinality(deferred_request_ids) > 0 THEN
        -- Keep the deferred lookup on the indexed (user, key, request) path.
        SELECT array_agg(b.reservation_id) INTO matched_ids
        FROM billing_balance_reservations b
        JOIN unnest(deferred_request_ids, deferred_api_key_ids) AS j(request_id, api_key_id)
          ON b.deferred_request_id = j.request_id AND b.deferred_api_key_id = j.api_key_id
        WHERE b.user_id = wallet_user_id;
        target_ids := target_ids || COALESCE(matched_ids, '{}'::uuid[]);
    END IF;
    IF cardinality(target_ids) = 0 THEN
        RETURN;
    END IF;

    WITH removed AS (
        DELETE FROM billing_balance_reservations
        WHERE user_id = wallet_user_id AND reservation_id = ANY(target_ids)
        RETURNING amount_usd
    ), delta AS (
        SELECT sum(amount_usd) AS amount FROM removed
    ), adjusted AS (
        UPDATE billing_balance_reservation_totals t SET reserved_usd = t.reserved_usd - delta.amount
        FROM delta WHERE t.user_id = wallet_user_id AND t.reserved_usd >= delta.amount
        RETURNING t.user_id
    )
    SELECT count(*), count(*) = 0 OR EXISTS (SELECT 1 FROM adjusted)
      INTO removed_count, consistent FROM removed;
    IF removed_count < cardinality(target_ids) THEN
        IF EXISTS (SELECT 1 FROM billing_balance_review_audit a
                   WHERE a.user_id=wallet_user_id AND a.reservation_id=ANY(target_ids)
                     AND a.evidence_kind='platform_waiver') THEN
            RAISE EXCEPTION 'settlement blocked by platform waiver';
        END IF;
    END IF;
    IF NOT consistent THEN
        -- Abort the release, even if a caller forgot to inspect a result.
        -- Use the generic PL/pgSQL error, not a data/constraint SQLSTATE:
        -- the journal can retry after an operator repairs wallet totals.
        RAISE EXCEPTION 'durable balance reservation total is inconsistent';
    END IF;
END;
$$;
