-- Same atomic recovery and wallet lock order as 321. The sweeper must not
-- bypass direct-UUID, retained-evidence or pending-writer objections.
CREATE OR REPLACE FUNCTION modurelay_apply_hold_proofs(uid bigint, ids uuid[])
RETURNS text LANGUAGE plpgsql VOLATILE SECURITY INVOKER AS $$
DECLARE
    safe uuid[];
    delta numeric;
    prior_total numeric;
    valid boolean;
    affected int;
BEGIN
    IF uid IS NULL OR uid<=0 OR coalesce(cardinality(ids),0) NOT BETWEEN 1 AND 128 THEN
        RAISE EXCEPTION 'invalid hold recovery scope';
    END IF;
    PERFORM set_config('synchronous_commit','on',true);
    IF NOT pg_try_advisory_xact_lock(hashtextextended('billing-balance-reservations:' || uid::text,0)) THEN
        RETURN 'busy';
    END IF;
    PERFORM h.reservation_id FROM billing_balance_reservations h
      WHERE h.user_id=uid AND h.reservation_id=ANY(ids) ORDER BY h.reservation_id FOR UPDATE NOWAIT;
    PERFORM p.reservation_id FROM billing_balance_release_proofs p
      WHERE p.user_id=uid AND p.reservation_id=ANY(ids) ORDER BY p.reservation_id FOR UPDATE;
    -- Serialize statement import against this decision, not the live usage
    -- tables. Fail fast and retain the proof if an import is in progress.
    LOCK TABLE billing_hold_provider_evidence IN SHARE MODE NOWAIT;
    PERFORM o.id FROM ops_error_logs o JOIN billing_balance_release_proofs p
      ON o.user_id=p.user_id AND o.request_id=p.gateway_request_id
      WHERE p.user_id=uid AND p.reservation_id=ANY(ids) AND p.completed_at IS NULL
        AND p.conflict_at IS NULL AND p.gateway_request_id<>'' ORDER BY o.id FOR SHARE OF o NOWAIT;
    -- Only non-billable releases do this wallet-scoped sum. Admission and
    -- normal paid settlement still use the constant-time wallet counter.
    SELECT t.reserved_usd,
           t.reserved_usd=coalesce((SELECT sum(amount_usd) FROM billing_balance_reservations WHERE user_id=uid),0)
           AND t.reserved_usd<>'NaN'::numeric AND u.balance<>'NaN'::numeric
           AND u.ops_balance_expected=u.balance AND NOT u.ops_ledger_coverage_gap
    INTO prior_total,valid FROM billing_balance_reservation_totals t JOIN users u ON u.id=t.user_id
    WHERE t.user_id=uid AND u.deleted_at IS NULL FOR UPDATE OF t,u NOWAIT;
    IF valid IS NOT TRUE THEN RAISE EXCEPTION 'hold recovery requires ledger review'; END IF;
    IF NOT pg_try_advisory_xact_lock(hashtextextended('hold-evidence:'||uid::text,0)) THEN
        RETURN 'busy';
    END IF;
    -- Check the latest committed evidence in a fresh statement after taking
    -- all locks. Only rows returned as clear in THIS snapshot are releasable.
    WITH decisions AS MATERIALIZED (
        SELECT h.reservation_id,h.amount_usd,CASE
            WHEN h.review_event IS NOT NULL OR 0 < cardinality(ARRAY(
                SELECT 1 FROM ops_billing_intents i WHERE NULLIF(i.payload->>'BalanceReservationID','')=h.reservation_id::text
                UNION ALL SELECT 1 FROM ops_billing_intents i WHERE i.payload#>>'{ReviewHold,id}'=h.reservation_id::text))
              THEN 'billing_evidence'
            WHEN h.hold_origin->'terminal' IS NOT NULL OR EXISTS (
                SELECT 1 FROM billing_hold_retained_evidence x
                WHERE x.user_id=uid AND x.reservation_id=h.reservation_id)
              THEN 'incomplete_history'
            WHEN (p.correlation->>'api_key_id' IS NOT NULL AND h.hold_origin->>'key' IS NOT NULL
                  AND p.correlation->>'api_key_id'<>h.hold_origin->>'key')
              OR (p.correlation->>'client_request_id' IS NOT NULL AND h.hold_origin->>'client' IS NOT NULL
                  AND p.correlation->>'client_request_id'<>h.hold_origin->>'client')
              THEN 'ambiguous_request'
            ELSE modurelay_hold_objection(uid,h.gateway_request_id,p.proof_kind,
                 jsonb_strip_nulls(jsonb_build_object('api_key_id',h.hold_origin->'key',
                   'client_request_id',h.hold_origin->'client')) || coalesce(p.correlation,'{}'::jsonb))
        END AS reason
        FROM billing_balance_reservations h JOIN billing_balance_release_proofs p USING (user_id,reservation_id)
        WHERE h.user_id=uid AND h.reservation_id=ANY(ids) AND p.completed_at IS NULL AND p.conflict_at IS NULL
          AND h.created_at=p.held_at AND h.amount_usd=p.amount_usd AND h.gateway_request_id=p.gateway_request_id
          AND h.deferred_request_id IS NULL AND NOT EXISTS
            (SELECT 1 FROM billing_usage_settlement_jobs j WHERE j.reservation_id=h.reservation_id)
    ), quarantined AS (
        UPDATE billing_balance_release_proofs p SET conflict_at=clock_timestamp(), conflict_reason=d.reason,
               next_check_at='infinity'::timestamptz
        FROM decisions d WHERE d.reason IS NOT NULL AND p.user_id=uid AND p.reservation_id=d.reservation_id
        RETURNING p.reservation_id
    )
    SELECT array_agg(reservation_id) FILTER (WHERE reason IS NULL),sum(amount_usd) FILTER (WHERE reason IS NULL),
           count(reason)=(SELECT count(*) FROM quarantined) INTO safe,delta,valid FROM decisions;
    IF valid IS NOT TRUE THEN RAISE EXCEPTION 'incomplete hold quarantine'; END IF;
    UPDATE billing_balance_release_proofs p SET outcome='absent',completed_at=now()
      WHERE p.user_id=uid AND p.reservation_id=ANY(ids) AND p.completed_at IS NULL AND p.conflict_at IS NULL
        AND NOT EXISTS (SELECT 1 FROM billing_balance_reservations h WHERE h.user_id=uid AND h.reservation_id=p.reservation_id);
    IF cardinality(safe)>0 THEN
        UPDATE billing_balance_release_proofs SET outcome='released',completed_at=now()
          WHERE user_id=uid AND reservation_id=ANY(safe) AND completed_at IS NULL AND conflict_at IS NULL;
        GET DIAGNOSTICS affected=ROW_COUNT;
        IF affected<>cardinality(safe) THEN RAISE EXCEPTION 'incomplete hold receipts'; END IF;
        PERFORM modurelay_release_balance_holds(uid,safe,NULL,NULL);
        IF NOT EXISTS (SELECT 1 FROM billing_balance_reservation_totals WHERE user_id=uid AND reserved_usd=prior_total-delta)
           OR EXISTS (SELECT 1 FROM billing_balance_reservations WHERE user_id=uid AND reservation_id=ANY(safe)) THEN
            RAISE EXCEPTION 'hold release invariant failed';
        END IF;
    END IF;
    IF EXISTS(SELECT 1 FROM billing_balance_release_proofs WHERE user_id=uid
        AND reservation_id=ANY(ids) AND conflict_at IS NOT NULL) THEN RETURN 'conflict'; END IF;
    IF (SELECT count(*) FROM billing_balance_release_proofs WHERE user_id=uid AND reservation_id=ANY(ids)
          AND outcome='released')<>cardinality(ids) THEN RETURN 'unconfirmed'; END IF;
    RETURN 'released';
END $$;
