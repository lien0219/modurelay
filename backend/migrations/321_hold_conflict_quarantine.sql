-- Never turn contrary billing evidence into a release, even after the
-- evidence is archived. A conflict is NOT completion or a debit. Investigate
-- it through the ledger; neither the sweeper nor a replay may unfreeze it.
ALTER TABLE billing_balance_release_proofs
    ADD COLUMN correlation jsonb,
    ADD COLUMN conflict_at timestamptz,
    ADD COLUMN conflict_reason text,
    ADD CONSTRAINT billing_hold_conflict_state CHECK (
      (conflict_at IS NULL) = (conflict_reason IS NULL) AND
      (conflict_at IS NULL OR completed_at IS NULL));
ALTER TABLE billing_hold_proof_archive ADD COLUMN correlation jsonb;

-- Persist the API/client and per-attempt keys in the same commit as the
-- positive terminal proof. The older three-argument writer remains usable
-- during rollout; its receipts still go through the new guard below.
CREATE FUNCTION modurelay_record_hold_proofs(uid bigint, ids uuid[], kind text, bindings jsonb)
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
    INSERT INTO billing_balance_release_proofs(user_id,reservation_id,amount_usd,gateway_request_id,held_at,proof_kind,correlation)
    SELECT h.user_id,h.reservation_id,h.amount_usd,h.gateway_request_id,h.created_at,kind,bindings->h.reservation_id::text
    FROM billing_balance_reservations h
    WHERE h.user_id=uid AND h.reservation_id=ANY(ids) AND h.deferred_request_id IS NULL
      AND NOT EXISTS (SELECT 1 FROM billing_usage_settlement_jobs j WHERE j.reservation_id=h.reservation_id)
    ORDER BY h.reservation_id ON CONFLICT (user_id,reservation_id) DO NOTHING;
    -- A retry after a lost acknowledgement must agree with the original
    -- decision and the entire live identity, or a completed release receipt.
    SELECT count(*) INTO matched FROM billing_balance_release_proofs p
    LEFT JOIN billing_balance_reservations h USING (user_id,reservation_id)
    WHERE p.user_id=uid AND p.reservation_id=ANY(ids) AND p.proof_kind=kind
      AND p.correlation IS NOT DISTINCT FROM (bindings->p.reservation_id::text)
      AND NOT EXISTS (SELECT 1 FROM billing_usage_settlement_jobs j WHERE j.reservation_id=p.reservation_id)
      AND ((p.completed_at IS NULL AND h.amount_usd=p.amount_usd AND h.gateway_request_id=p.gateway_request_id
           AND h.created_at=p.held_at AND h.deferred_request_id IS NULL)
        OR (p.outcome='released' AND h.reservation_id IS NULL));
    IF matched<>cardinality(ids) THEN RAISE EXCEPTION 'conflicting or missing release evidence'; END IF;
END $$;

-- Read-only veto, never authority to release. The provider's ID is scoped
-- to the upstream account; ledger keys are scoped to the local API key.
-- Ops can arrive asynchronously, so new proofs also carry the original keys.
CREATE FUNCTION modurelay_hold_objection(uid bigint, gw text, kind text, binding jsonb)
RETURNS text LANGUAGE plpgsql STABLE SECURITY INVOKER AS $$
DECLARE
    api bigint := nullif((binding->>'api_key_id')::bigint,0);
    client text := nullif(trim(binding->>'client_request_id'),'');
    matches int;
    logged_api bigint;
    logged_client text;
    events jsonb;
    attempts jsonb := coalesce(binding->'attempts','[]'::jsonb);
    keys text[];
    upstream_ids text[];
    provider_reason text;
BEGIN
    IF gw<>'' THEN
        SELECT o.api_key_id,nullif(trim(o.client_request_id),''),o.upstream_errors,count(*) OVER ()
          INTO logged_api,logged_client,events,matches FROM (
              SELECT api_key_id,client_request_id,upstream_errors FROM ops_error_logs
              WHERE user_id=uid AND request_id=gw LIMIT 2
          ) o LIMIT 1;
        IF matches>1 THEN RETURN 'ambiguous_request'; END IF;
    END IF;
    IF (api IS NOT NULL AND logged_api IS NOT NULL AND api<>logged_api)
       OR (client IS NOT NULL AND logged_client IS NOT NULL AND client<>logged_client)
       THEN RETURN 'ambiguous_request'; END IF;
    api := coalesce(api,logged_api);
    client := coalesce(client,logged_client);
    IF jsonb_typeof(events)<>'array' OR jsonb_typeof(attempts)<>'array' THEN RETURN 'incomplete_history'; END IF;
    events := coalesce(events,'[]'::jsonb);
    IF kind='never_sent' AND (jsonb_array_length(attempts)>0 OR jsonb_array_length(events)>0)
      THEN RETURN 'unexpected_dispatch'; END IF;
    IF kind='all_rejected' THEN
        IF jsonb_array_length(attempts)=0 THEN attempts:=events; END IF;
        IF jsonb_array_length(attempts)=0 OR EXISTS (
           SELECT 1 FROM jsonb_array_elements(attempts) v
           WHERE coalesce(v->>'account_id','') !~ '^[1-9][0-9]*$'
             OR coalesce(trim(v->>'upstream_request_id'),'')=''
             OR coalesce(v->>'dropped_earlier_attempts','0')<>'0'
        ) THEN RETURN 'incomplete_history'; END IF;
        -- Stored attempts are authoritative. An additional or different
        -- attempt in Ops cannot be silently omitted from the provider check.
        IF EXISTS (SELECT 1 FROM jsonb_array_elements(events) e WHERE
            coalesce(e->>'dropped_earlier_attempts','0')<>'0' OR NOT EXISTS (
                SELECT 1 FROM jsonb_array_elements(attempts) a
                WHERE a->>'account_id'=e->>'account_id' AND a->>'upstream_request_id'=e->>'upstream_request_id'))
           THEN RETURN 'incomplete_history'; END IF;
        SELECT array_agg(v->>'upstream_request_id'),
            CASE WHEN bool_or(f.n>1) THEN 'provider_conflict'
                 WHEN bool_or(f.billed) THEN 'provider_billed'
                 WHEN count(f.ref)>0 AND count(f.ref)<count(*) THEN 'provider_partial'
                 WHEN count(DISTINCT f.ref)<>count(f.ref) THEN 'provider_conflict' END
          INTO upstream_ids,provider_reason
          FROM jsonb_array_elements(attempts) v
          LEFT JOIN LATERAL (
             SELECT count(*) n,min(evidence_ref) ref,bool_or(verdict='billed') billed
             FROM billing_hold_provider_evidence f WHERE f.account_id=v->>'account_id'
               AND f.upstream_request_id=v->>'upstream_request_id'
          ) f ON true;
        IF provider_reason IS NOT NULL THEN RETURN provider_reason; END IF;
    END IF;
    keys := array_remove(ARRAY['client:'||client,'local:'||nullif(gw,''),nullif(gw,'')] || upstream_ids,NULL);
    -- For legacy receipts without a key, a matching request ID is ambiguous:
    -- retain the hold rather than assuming the other posting is unrelated.
    IF EXISTS (SELECT 1 FROM usage_logs l WHERE l.request_id=ANY(keys) AND (api IS NULL OR l.api_key_id=api))
       OR EXISTS (SELECT 1 FROM usage_logs l WHERE l.upstream_request_id=ANY(upstream_ids) AND (api IS NULL OR l.api_key_id=api))
       OR EXISTS (SELECT 1 FROM usage_billing_dedup d WHERE d.request_id=ANY(keys) AND (api IS NULL OR d.api_key_id=api))
       OR EXISTS (SELECT 1 FROM usage_billing_dedup_archive d WHERE d.request_id=ANY(keys) AND (api IS NULL OR d.api_key_id=api))
       OR EXISTS (SELECT 1 FROM ops_billing_intents i WHERE i.request_id=ANY(keys) AND (api IS NULL OR i.api_key_id=api))
       THEN RETURN 'billing_evidence'; END IF;
    RETURN NULL;
END $$;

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
    -- Check the latest committed evidence in a fresh statement after taking
    -- all locks. Only rows returned as clear in THIS snapshot are releasable.
    WITH decisions AS MATERIALIZED (
        SELECT h.reservation_id,h.amount_usd,modurelay_hold_objection(
            uid,h.gateway_request_id,p.proof_kind,p.correlation) AS reason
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
