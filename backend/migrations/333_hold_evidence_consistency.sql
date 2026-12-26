-- Upgrade pending proofs and active holds in place. No replay, release, or
-- reconstruction of missing history. The 330 wallet / writer locking protocol
-- and its final snapshot remain the sole commit path for automatic recovery.
SET LOCAL lock_timeout = '3s';

-- System logs supply vetoes, never positive evidence of non-consumption.
-- Both the administrator query and the recovery function use these probes.
CREATE FUNCTION modurelay_hold_system_identity(uid bigint, gw text)
RETURNS TABLE(clients bigint, client text, key_count bigint, api_key bigint, paired boolean)
LANGUAGE sql STABLE SECURITY INVOKER AS $$
    SELECT count(DISTINCT nullif(trim(client_request_id),'')),
           min(nullif(trim(client_request_id),'')),
           count(DISTINCT api_key_id) FILTER (WHERE api_key_id>0),
           min(api_key_id) FILTER (WHERE api_key_id>0),
           bool_or(api_key_id>0 AND nullif(trim(client_request_id),'') IS NOT NULL)
    FROM ops_system_logs WHERE user_id=uid AND request_id=gw AND gw<>''
$$;

CREATE FUNCTION modurelay_hold_client_reused(uid bigint, gw text, rid uuid, cid text)
RETURNS boolean LANGUAGE sql STABLE SECURITY INVOKER AS $$
    SELECT cid IS NOT NULL AND (
        EXISTS (SELECT 1 FROM billing_balance_reservations b WHERE b.user_id=uid
                AND b.reservation_id IS DISTINCT FROM rid AND b.hold_origin->>'client'=cid)
        OR EXISTS (SELECT 1 FROM billing_balance_release_proofs p WHERE p.user_id=uid
                   AND p.completed_at IS NULL AND p.reservation_id IS DISTINCT FROM rid
                   AND p.correlation->>'client_request_id'=cid)
        OR EXISTS (SELECT 1 FROM billing_hold_retained_evidence x WHERE x.user_id=uid
                   AND x.client_id=cid AND x.reservation_id IS DISTINCT FROM rid)
        OR EXISTS (SELECT 1 FROM ops_error_logs o WHERE o.client_request_id=cid
                   AND o.user_id=uid AND o.request_id IS DISTINCT FROM gw)
        OR EXISTS (SELECT 1 FROM ops_system_logs o WHERE o.client_request_id=cid
                   AND o.user_id=uid AND o.request_id<>'' AND o.request_id<>gw))
$$;

-- Retain 321's provider and attempt checks. Bindings can be absent on older
-- proofs. A weak system key must never narrow an otherwise unscoped search.
CREATE OR REPLACE FUNCTION modurelay_hold_objection(uid bigint, gw text, kind text, binding jsonb)
RETURNS text LANGUAGE plpgsql STABLE SECURITY INVOKER AS $$
DECLARE
    api bigint := nullif((binding->>'api_key_id')::bigint,0);
    client text := nullif(trim(binding->>'client_request_id'),'');
    matches int;
    rid uuid;
    logged_api bigint;
    logged_client text;
    logged_status int;
    logged_upstream int;
    sys record;
    events jsonb;
    attempts jsonb := coalesce(binding->'attempts','[]'::jsonb);
    keys text[];
    upstream_ids text[];
    provider_reason text;
BEGIN
    IF gw<>'' OR client IS NOT NULL THEN
        SELECT h.reservation_id,count(*) OVER () INTO rid,matches FROM (
            SELECT reservation_id FROM billing_balance_reservations
            WHERE user_id=uid AND gateway_request_id=gw LIMIT 2
        ) h LIMIT 1;
        IF matches>1 THEN RETURN 'ambiguous_request'; END IF;
    END IF;
    IF gw<>'' THEN
        SELECT o.api_key_id,nullif(trim(o.client_request_id),''),o.upstream_errors,
               o.status_code,o.upstream_status_code,count(*) OVER ()
          INTO logged_api,logged_client,events,logged_status,logged_upstream,matches FROM (
              SELECT api_key_id,client_request_id,upstream_errors,status_code,upstream_status_code
              FROM ops_error_logs WHERE user_id=uid AND request_id=gw LIMIT 2
          ) o LIMIT 1;
        IF matches>1 OR (matches=1 AND coalesce(logged_api,0)<=0) THEN RETURN 'ambiguous_request'; END IF;
    END IF;
    SELECT * INTO sys FROM modurelay_hold_system_identity(uid,gw);
    IF sys.clients>1 OR sys.key_count>1
       OR (api IS NOT NULL AND logged_api IS NOT NULL AND api<>logged_api)
       OR (client IS NOT NULL AND logged_client IS NOT NULL AND client<>logged_client)
       OR sys.api_key<>coalesce(api,logged_api) OR sys.client<>coalesce(client,logged_client)
       THEN RETURN 'ambiguous_request'; END IF;
    api := coalesce(api,logged_api);
    client := coalesce(client,logged_client,sys.client);
    IF client IS NOT NULL AND modurelay_hold_client_reused(uid,gw,rid,client) THEN RETURN 'ambiguous_request'; END IF;
    IF jsonb_typeof(events)<>'array' OR jsonb_typeof(attempts)<>'array' THEN RETURN 'incomplete_history'; END IF;
    events := coalesce(events,'[]'::jsonb);
    IF kind='never_sent' AND (jsonb_array_length(attempts)>0 OR jsonb_array_length(events)>0 OR logged_upstream>0)
      THEN RETURN 'unexpected_dispatch'; END IF;
    IF logged_status BETWEEN 100 AND 399 OR logged_upstream BETWEEN 100 AND 399 OR EXISTS (
        SELECT 1 FROM jsonb_array_elements(events) v
        WHERE v->>'upstream_status_code' IS NOT NULL AND v->>'upstream_status_code' !~ '^[45][0-9]{2}$'
    ) THEN RETURN 'incomplete_history'; END IF;
    IF kind='all_rejected' THEN
        IF jsonb_array_length(attempts)=0 THEN attempts:=events; END IF;
        IF jsonb_array_length(attempts)=0 OR EXISTS (
           SELECT 1 FROM jsonb_array_elements(attempts) v
           WHERE coalesce(v->>'account_id','') !~ '^[1-9][0-9]*$'
             OR coalesce(trim(v->>'upstream_request_id'),'')=''
             OR length(v->>'upstream_request_id')>255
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
    -- Keep the broader legacy veto for unknown keys. Also consider same-wallet
    -- postings under another key and dedup rows without an observed owner.
    IF EXISTS (SELECT 1 FROM usage_logs l WHERE l.request_id=ANY(keys)
               AND (api IS NULL OR l.user_id=uid OR l.api_key_id=api))
       OR EXISTS (SELECT 1 FROM usage_logs l WHERE l.upstream_request_id=ANY(upstream_ids)
                  AND (api IS NULL OR l.user_id=uid OR l.api_key_id=api))
       OR EXISTS (SELECT 1 FROM usage_billing_dedup d WHERE d.request_id=ANY(keys)
                  AND (api IS NULL OR d.observation_user_id IS NULL OR d.observation_user_id=uid OR d.api_key_id=api))
       OR EXISTS (SELECT 1 FROM usage_billing_dedup_archive d WHERE d.request_id=ANY(keys)
                  AND (api IS NULL OR d.observation_user_id IS NULL OR d.observation_user_id=uid OR d.api_key_id=api))
       OR EXISTS (SELECT 1 FROM ops_billing_intents i WHERE i.request_id=ANY(keys)
                  AND (api IS NULL OR i.user_id=uid OR i.api_key_id=api))
       OR EXISTS (SELECT 1 FROM billing_usage_settlement_jobs j WHERE j.user_id=uid AND j.request_id=ANY(keys))
       THEN RETURN 'billing_evidence'; END IF;
    -- A legacy proof must not be completed on the strength of an unpaired
    -- client/key trace. Do not manufacture a binding from separate log rows.
    IF api IS NULL AND (sys.clients>0 OR sys.key_count>0) AND sys.paired IS NOT TRUE
       THEN RETURN 'incomplete_history'; END IF;
    RETURN NULL;
END $$;

-- Keep indirect conflicts separate from the two direct evidence slots. Never
-- attribute another gateway's provider attempts or error ID to this hold.
ALTER TABLE billing_hold_retained_evidence
    DROP CONSTRAINT billing_hold_retained_evidence_source_check,
    ADD CONSTRAINT billing_hold_retained_evidence_source_check
        CHECK (source IN ('ops_error_logs','ops_system_logs','client_conflict'));

CREATE FUNCTION modurelay_retain_hold_client_conflict() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    src text := CASE WHEN TG_OP='TRUNCATE' THEN format('%I.%I',TG_TABLE_SCHEMA,TG_TABLE_NAME) ELSE 'removed_ops' END;
BEGIN
    -- Limit the join to live wallets touched by this statement. A direct
    -- log deleted in the same statement is already covered by migration 329.
    EXECUTE format($sql$
        WITH removed AS MATERIALIZED (
            SELECT DISTINCT user_id,request_id,nullif(trim(client_request_id),'') AS cid
            FROM %s WHERE user_id IS NOT NULL AND nullif(trim(client_request_id),'') IS NOT NULL
              AND ($1='ops_error_logs' OR request_id<>'')
        ), active AS MATERIALIZED (
            SELECT h.user_id,h.reservation_id,h.gateway_request_id,h.hold_origin->>'client' AS client
            FROM billing_balance_reservations h WHERE h.user_id IN (SELECT user_id FROM removed)
        ), matches AS (
            SELECT a.user_id,a.reservation_id,a.gateway_request_id
            FROM active a CROSS JOIN LATERAL (
                SELECT a.client AS cid
                UNION ALL SELECT p.correlation->>'client_request_id' FROM billing_balance_release_proofs p
                    WHERE p.user_id=a.user_id AND p.reservation_id=a.reservation_id
                UNION ALL SELECT trim(e.client_request_id) FROM ops_error_logs e
                    WHERE e.user_id=a.user_id AND e.request_id=a.gateway_request_id AND a.gateway_request_id<>''
                UNION ALL SELECT trim(s.client_request_id) FROM ops_system_logs s
                    WHERE s.user_id=a.user_id AND s.request_id=a.gateway_request_id AND a.gateway_request_id<>''
            ) ids JOIN removed r ON r.user_id=a.user_id AND r.cid=ids.cid
                 AND r.request_id IS DISTINCT FROM a.gateway_request_id
        )
        INSERT INTO billing_hold_retained_evidence(user_id,reservation_id,source,gateway_id)
        SELECT DISTINCT user_id,reservation_id,'client_conflict',gateway_request_id
        FROM matches ORDER BY user_id,reservation_id ON CONFLICT DO NOTHING
    $sql$,src) USING TG_TABLE_NAME;
    RETURN NULL;
END $$;
CREATE TRIGGER hold_retain_error_conflict_delete AFTER DELETE ON ops_error_logs
    REFERENCING OLD TABLE AS removed_ops FOR EACH STATEMENT EXECUTE FUNCTION modurelay_retain_hold_client_conflict();
CREATE TRIGGER hold_retain_error_conflict_truncate BEFORE TRUNCATE ON ops_error_logs
    FOR EACH STATEMENT EXECUTE FUNCTION modurelay_retain_hold_client_conflict();
CREATE TRIGGER hold_retain_system_conflict_delete AFTER DELETE ON ops_system_logs
    REFERENCING OLD TABLE AS removed_ops FOR EACH STATEMENT EXECUTE FUNCTION modurelay_retain_hold_client_conflict();
CREATE TRIGGER hold_retain_system_conflict_truncate BEFORE TRUNCATE ON ops_system_logs
    FOR EACH STATEMENT EXECUTE FUNCTION modurelay_retain_hold_client_conflict();
