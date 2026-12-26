-- A DELETE's transition table can precede the commit of a system/error log
-- that maps a legacy hold to its billing key. Preserve the other end of the
-- join as well. Readers see either the live usage row or its retired key in
-- the same snapshot. This is a veto only, never a debit or release authority.
SET LOCAL lock_timeout = '3s';
CREATE TABLE billing_hold_retired_usage_keys (
    user_id bigint NOT NULL,
    upstream boolean NOT NULL,
    request_key bytea NOT NULL CHECK (octet_length(request_key)=32),
    retired_at timestamptz NOT NULL,
    PRIMARY KEY(user_id,upstream,request_key)
);
CREATE INDEX billing_hold_retired_usage_age ON billing_hold_retired_usage_keys(retired_at);

CREATE FUNCTION modurelay_hold_retired_key(uid bigint,held_at timestamptz,ids text[],attempts text[])
RETURNS boolean LANGUAGE sql STABLE SECURITY INVOKER AS $$
    SELECT EXISTS (SELECT 1 FROM billing_hold_retired_usage_keys k WHERE k.user_id=uid
        AND NOT k.upstream AND k.request_key=ANY(ARRAY(SELECT sha256(convert_to(v,'UTF8')) FROM unnest(ids) v)) AND (held_at IS NULL OR k.retired_at>=held_at))
        OR EXISTS (SELECT 1 FROM billing_hold_retired_usage_keys k WHERE k.user_id=uid
        AND k.upstream AND k.request_key=ANY(ARRAY(SELECT sha256(convert_to(v,'UTF8')) FROM unnest(attempts) v)) AND (held_at IS NULL OR k.retired_at>=held_at))
$$;

-- Store fixed-size fingerprints, not original client or upstream identifiers.
-- No global advisory lock, no usage payloads, no cartesian product with
-- each wallet's reservations. A new hold created after retirement does not
-- inherit the old key. A repeat can only extend protection, not shorten it.
-- As in 334 execute this statement in the actual trigger's transition scope.
CREATE FUNCTION modurelay_retired_usage_keys_sql(src regclass) RETURNS text LANGUAGE sql STABLE AS $$
    SELECT format($sql$
        INSERT INTO billing_hold_retired_usage_keys AS k(user_id,upstream,request_key,retired_at)
        SELECT l.user_id,v.upstream,sha256(convert_to(v.id,'UTF8')),statement_timestamp()
        FROM %s l CROSS JOIN LATERAL (VALUES(l.request_id,false),(l.upstream_request_id,true)) v(id,upstream)
        WHERE nullif(v.id,'') IS NOT NULL AND EXISTS (
            SELECT 1 FROM billing_balance_reservations h WHERE h.user_id=l.user_id)
        GROUP BY l.user_id,v.upstream,v.id ORDER BY l.user_id,v.upstream,v.id
        ON CONFLICT (user_id,upstream,request_key) DO UPDATE SET retired_at=EXCLUDED.retired_at
        WHERE k.retired_at<EXCLUDED.retired_at
    $sql$,coalesce(src::text,'removed_usage'))
$$;

CREATE OR REPLACE FUNCTION modurelay_retain_removed_usage() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    src regclass;
BEGIN
    IF NOT EXISTS (SELECT 1 FROM billing_balance_reservations) THEN RETURN NULL; END IF;
    IF TG_OP='TRUNCATE' THEN
        src := TG_RELID;
    ELSIF NOT EXISTS (SELECT 1 FROM removed_usage) THEN
        RETURN NULL;
    END IF;
    EXECUTE modurelay_retired_usage_keys_sql(src);
    EXECUTE modurelay_usage_retention_sql(src);
    RETURN NULL;
END $$;

CREATE OR REPLACE FUNCTION modurelay_retain_usage_evidence(src regclass) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_inherits WHERE inhrelid=src AND inhparent='usage_logs'::regclass)
        THEN RAISE EXCEPTION 'expected a usage log partition'; END IF;
    EXECUTE format('LOCK TABLE %s IN SHARE MODE',src);
    IF EXISTS (SELECT 1 FROM billing_balance_reservations) THEN
        EXECUTE modurelay_retired_usage_keys_sql(src);
        EXECUTE modurelay_usage_retention_sql(src);
    END IF;
END $$;

-- Keep the 333 vetoes and the original function signature (including older
-- proof writers). Check the exact keys again after resolving late identity.
CREATE OR REPLACE FUNCTION modurelay_hold_objection(uid bigint, gw text, kind text, binding jsonb)
RETURNS text LANGUAGE plpgsql STABLE SECURITY INVOKER AS $$
DECLARE
    api bigint := nullif((binding->>'api_key_id')::bigint,0);
    client text := nullif(trim(binding->>'client_request_id'),'');
    matches int;
    rid uuid;
    held_at timestamptz;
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
        SELECT h.reservation_id,h.created_at,count(*) OVER () INTO rid,held_at,matches FROM (
            SELECT reservation_id,created_at FROM billing_balance_reservations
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
    IF modurelay_hold_retired_key(uid,held_at,keys,upstream_ids) THEN RETURN 'incomplete_history'; END IF;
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
