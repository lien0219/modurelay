-- Keep the same transaction-level lock and durability as 310 admission.
-- VOLATILE is intentional: each internal SQL command sees a fresh READ
-- COMMITTED snapshot after the lock, unlike a single lock-and-delete CTE.
-- This function is not a new authorization path. Its invoker must already
-- own proof of a non-dispatch or a matching bill in the same transaction.
CREATE FUNCTION modurelay_release_balance_holds(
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
    SELECT NOT EXISTS (SELECT 1 FROM removed) OR EXISTS (SELECT 1 FROM adjusted) INTO consistent;
    IF NOT consistent THEN
        -- Abort the release, even if a caller forgot to inspect a result.
        -- Use the generic PL/pgSQL error, not a data/constraint SQLSTATE:
        -- the journal can retry after an operator repairs wallet totals.
        RAISE EXCEPTION 'durable balance reservation total is inconsistent';
    END IF;
END;
$$;
