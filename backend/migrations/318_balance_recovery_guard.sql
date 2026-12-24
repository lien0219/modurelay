-- Each function is invoked as a separate autocommit statement on the writer.
-- Keep the positive decision durable even if wallet cleanup aborts. VOLATILE
-- gives the job check a new READ COMMITTED snapshot after taking the row lock.
ALTER TABLE billing_balance_release_proofs ADD COLUMN claims bigint NOT NULL DEFAULT 0;
ALTER TABLE billing_balance_review_audit ADD COLUMN evidence_snapshot text;

CREATE FUNCTION modurelay_record_hold_proofs(uid bigint, ids uuid[], kind text)
RETURNS void LANGUAGE plpgsql VOLATILE SECURITY INVOKER AS $$
DECLARE matched int;
BEGIN
    IF uid IS NULL OR uid<=0 OR kind IS NULL OR kind NOT IN ('never_sent','all_rejected')
       OR coalesce(cardinality(ids),0) NOT BETWEEN 1 AND 128
       OR cardinality(ids)<>(SELECT count(DISTINCT id) FROM unnest(ids) AS i(id)) THEN
        RAISE EXCEPTION 'invalid release evidence';
    END IF;
    PERFORM set_config('synchronous_commit','on',true);
    PERFORM h.reservation_id FROM billing_balance_reservations h
      WHERE h.user_id=uid AND h.reservation_id=ANY(ids)
      ORDER BY h.reservation_id FOR UPDATE NOWAIT;
    INSERT INTO billing_balance_release_proofs(user_id,reservation_id,amount_usd,gateway_request_id,held_at,proof_kind)
    SELECT h.user_id,h.reservation_id,h.amount_usd,h.gateway_request_id,h.created_at,kind
    FROM billing_balance_reservations h
    WHERE h.user_id=uid AND h.reservation_id=ANY(ids) AND h.deferred_request_id IS NULL
      AND NOT EXISTS (SELECT 1 FROM billing_usage_settlement_jobs j WHERE j.reservation_id=h.reservation_id)
    ORDER BY h.reservation_id ON CONFLICT (user_id,reservation_id) DO NOTHING;
    -- A retry after a lost acknowledgement must agree with the original
    -- decision and the entire live identity, or a completed release receipt.
    SELECT count(*) INTO matched FROM billing_balance_release_proofs p
    LEFT JOIN billing_balance_reservations h USING (user_id,reservation_id)
    WHERE p.user_id=uid AND p.reservation_id=ANY(ids) AND p.proof_kind=kind
      AND NOT EXISTS (SELECT 1 FROM billing_usage_settlement_jobs j WHERE j.reservation_id=p.reservation_id)
      AND ((p.completed_at IS NULL AND h.amount_usd=p.amount_usd AND h.gateway_request_id=p.gateway_request_id
           AND h.created_at=p.held_at AND h.deferred_request_id IS NULL)
        OR (p.outcome='released' AND h.reservation_id IS NULL));
    IF matched<>cardinality(ids) THEN RAISE EXCEPTION 'conflicting or missing release evidence'; END IF;
END $$;

CREATE FUNCTION modurelay_apply_hold_proofs(uid bigint, ids uuid[])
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
    -- Only non-billable releases do this wallet-scoped sum. Admission and
    -- normal paid settlement still use the constant-time wallet counter.
    SELECT t.reserved_usd,
           t.reserved_usd=coalesce((SELECT sum(amount_usd) FROM billing_balance_reservations WHERE user_id=uid),0)
           AND t.reserved_usd<>'NaN'::numeric AND u.balance<>'NaN'::numeric
           AND u.ops_balance_expected=u.balance AND NOT u.ops_ledger_coverage_gap
    INTO prior_total,valid FROM billing_balance_reservation_totals t JOIN users u ON u.id=t.user_id
    WHERE t.user_id=uid AND u.deleted_at IS NULL FOR UPDATE OF t,u NOWAIT;
    IF valid IS NOT TRUE THEN RAISE EXCEPTION 'hold recovery requires ledger review'; END IF;
    SELECT array_agg(h.reservation_id),sum(h.amount_usd) INTO safe,delta
    FROM billing_balance_reservations h JOIN billing_balance_release_proofs p USING (user_id,reservation_id)
    WHERE h.user_id=uid AND h.reservation_id=ANY(ids) AND p.completed_at IS NULL
      AND h.created_at=p.held_at AND h.amount_usd=p.amount_usd AND h.gateway_request_id=p.gateway_request_id
      AND h.deferred_request_id IS NULL AND NOT EXISTS
        (SELECT 1 FROM billing_usage_settlement_jobs j WHERE j.reservation_id=h.reservation_id);
    UPDATE billing_balance_release_proofs p SET outcome='absent',completed_at=now()
      WHERE p.user_id=uid AND p.reservation_id=ANY(ids) AND p.completed_at IS NULL
        AND NOT EXISTS (SELECT 1 FROM billing_balance_reservations h WHERE h.user_id=uid AND h.reservation_id=p.reservation_id);
    IF cardinality(safe)>0 THEN
        UPDATE billing_balance_release_proofs SET outcome='released',completed_at=now()
          WHERE user_id=uid AND reservation_id=ANY(safe) AND completed_at IS NULL;
        GET DIAGNOSTICS affected=ROW_COUNT;
        IF affected<>cardinality(safe) THEN RAISE EXCEPTION 'incomplete hold receipts'; END IF;
        PERFORM modurelay_release_balance_holds(uid,safe,NULL,NULL);
        IF NOT EXISTS (SELECT 1 FROM billing_balance_reservation_totals WHERE user_id=uid AND reserved_usd=prior_total-delta)
           OR EXISTS (SELECT 1 FROM billing_balance_reservations WHERE user_id=uid AND reservation_id=ANY(safe)) THEN
            RAISE EXCEPTION 'hold release invariant failed';
        END IF;
    END IF;
    IF (SELECT count(*) FROM billing_balance_release_proofs WHERE user_id=uid AND reservation_id=ANY(ids)
          AND outcome='released')<>cardinality(ids) THEN RETURN 'unconfirmed'; END IF;
    RETURN 'released';
END $$;
