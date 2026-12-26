-- Losing a usage projection must never restore release eligibility. Existing
-- markers, proofs, balances and amounts are not rewritten or reconstructed.
SET LOCAL lock_timeout = '3s';
ALTER TABLE billing_hold_retained_evidence
    -- Presence-only hints from the first matching retirement. NULL is
    -- unknown, not proof of zero usage or a free request.
    ADD COLUMN usage_activity_seen boolean,
    ADD COLUMN usage_cost_seen boolean,
    DROP CONSTRAINT billing_hold_retained_evidence_source_check,
    ADD CONSTRAINT billing_hold_retained_evidence_source_check
        CHECK (source IN ('ops_error_logs','ops_system_logs','client_conflict','usage_logs'));

-- Retiring an entire log can touch more wallets than the advisory lock table
-- can hold. Lock only the affected live reservation tuples, in stable order.
-- Both manual review and modurelay_apply_hold_proofs take FOR UPDATE NOWAIT
-- on these exact rows *before* their final snapshot. On contention abort the
-- deletion together with the markers. Other billing writers keep 329's locks.
CREATE FUNCTION modurelay_fence_retired_holds() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM h.reservation_id FROM billing_balance_reservations h
    JOIN inserted_markers m USING(user_id,reservation_id)
    ORDER BY h.user_id,h.reservation_id FOR KEY SHARE OF h NOWAIT;
    RETURN NULL;
END $$;
DROP TRIGGER hold_retained_writer ON billing_hold_retained_evidence;
CREATE TRIGGER hold_retained_writer AFTER INSERT ON billing_hold_retained_evidence
    REFERENCING NEW TABLE AS inserted_markers FOR EACH STATEMENT EXECUTE FUNCTION modurelay_fence_retired_holds();

-- One marker per affected hold, never the original usage row or a synthetic
-- bill. Project the same identity candidates as review AND pending proofs.
-- A deleted upstream identifier is meaningful only for an upstream attempt;
-- never match by time, model, amount or user alone.
-- Execute the common statement inside the trigger itself: PostgreSQL only
-- exposes transition relations in that trigger, not in a nested function.
CREATE FUNCTION modurelay_usage_retention_sql(src regclass) RETURNS text LANGUAGE sql STABLE AS $$
    SELECT format($sql$
        WITH active AS MATERIALIZED (
            SELECT h.user_id,h.reservation_id,h.gateway_request_id,h.hold_origin,h.review_event,
                   p.correlation,p.reservation_id IS NOT NULL AS pending,
                   e.api_key_id AS error_key,e.client_request_id AS error_client,e.upstream_errors,
                   s.api_key_id AS system_key,s.client_request_id AS system_client
            FROM billing_balance_reservations h
            LEFT JOIN billing_balance_release_proofs p ON p.user_id=h.user_id AND p.reservation_id=h.reservation_id
              AND p.completed_at IS NULL
            LEFT JOIN ops_error_logs e ON e.user_id=h.user_id AND e.request_id=h.gateway_request_id AND h.gateway_request_id<>''
            LEFT JOIN LATERAL (
                SELECT DISTINCT api_key_id,client_request_id FROM ops_system_logs
                WHERE user_id=h.user_id AND request_id=h.gateway_request_id AND h.gateway_request_id<>''
            ) s ON true
            WHERE NOT EXISTS (SELECT 1 FROM billing_hold_retained_evidence m WHERE m.user_id=h.user_id
                             AND m.reservation_id=h.reservation_id AND m.source='usage_logs')
        ), identities AS MATERIALIZED (
            SELECT a.user_id,a.reservation_id,a.gateway_request_id,k.id,k.upstream,
                   ARRAY[a.error_key,a.system_key,(a.hold_origin->>'key')::bigint,
                         (a.correlation->>'api_key_id')::bigint] AS api_keys,
                   a.pending AND coalesce(a.correlation->>'api_key_id',a.hold_origin->>'key',a.error_key::text) IS NULL AS unscoped
            FROM active a CROSS JOIN LATERAL (
                SELECT unnest(ARRAY[nullif(a.gateway_request_id,''),'local:'||nullif(a.gateway_request_id,''),
                    'client:'||nullif(trim(a.error_client),''),'client:'||nullif(trim(a.system_client),''),
                    'client:'||(a.hold_origin->>'client'),'client:'||nullif(trim(a.correlation->>'client_request_id'),''),
                    a.review_event->>'request']) AS id,false AS upstream
                UNION ALL SELECT a.review_event->>'upstream_id',true
                UNION ALL SELECT attempt->>'upstream_request_id',true
                    FROM jsonb_array_elements(
                        (CASE WHEN jsonb_typeof(a.upstream_errors)='array' THEN a.upstream_errors ELSE '[]'::jsonb END)
                        || coalesce(a.hold_origin#>'{terminal,attempts}','[]'::jsonb)
                        || coalesce(a.correlation->'attempts','[]'::jsonb)) attempt
            ) k WHERE nullif(k.id,'') IS NOT NULL
        )
        INSERT INTO billing_hold_retained_evidence(user_id,reservation_id,source,gateway_id,usage_activity_seen,usage_cost_seen)
        SELECT i.user_id,i.reservation_id,'usage_logs',i.gateway_request_id,
               CASE WHEN bool_or(l.input_tokens<>0 OR l.output_tokens<>0 OR l.cache_read_tokens<>0
                   OR l.cache_creation_tokens<>0 OR l.cache_creation_5m_tokens<>0 OR l.cache_creation_1h_tokens<>0
                   OR l.cache_creation_30m_tokens<>0 OR l.cache_creation_12h_tokens<>0 OR l.image_input_tokens<>0
                   OR l.image_output_tokens<>0 OR l.image_count<>0 OR l.video_count<>0) THEN true END,
               CASE WHEN bool_or(l.actual_cost<>0 OR l.total_cost<>0) THEN true END
        FROM %s l CROSS JOIN LATERAL (VALUES(l.request_id,false),(l.upstream_request_id,true)) v(id,upstream)
        JOIN identities i ON i.id=v.id AND (NOT v.upstream OR i.upstream)
        WHERE (l.user_id=i.user_id OR l.api_key_id=ANY(i.api_keys) OR i.unscoped)
        GROUP BY i.user_id,i.reservation_id,i.gateway_request_id
        ORDER BY i.user_id,i.reservation_id ON CONFLICT DO NOTHING
    $sql$,coalesce(src::text,'removed_usage'))
$$;

CREATE FUNCTION modurelay_retain_usage_evidence(src regclass) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_inherits WHERE inhrelid=src AND inhparent='usage_logs'::regclass)
        THEN RAISE EXCEPTION 'expected a usage log partition'; END IF;
    -- Freeze the child against writes until its DROP commits.
    EXECUTE format('LOCK TABLE %s IN SHARE MODE',src);
    IF EXISTS (SELECT 1 FROM billing_balance_reservations) THEN
        EXECUTE modurelay_usage_retention_sql(src);
    END IF;
END $$;

CREATE FUNCTION modurelay_retain_removed_usage() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM billing_balance_reservations) THEN RETURN NULL; END IF;
    IF TG_OP='TRUNCATE' THEN
        EXECUTE modurelay_usage_retention_sql(TG_RELID);
    ELSIF EXISTS (SELECT 1 FROM removed_usage) THEN
        EXECUTE modurelay_usage_retention_sql(NULL);
    END IF;
    RETURN NULL;
END $$;
CREATE TRIGGER hold_preserve_usage_delete AFTER DELETE ON usage_logs
    REFERENCING OLD TABLE AS removed_usage FOR EACH STATEMENT EXECUTE FUNCTION modurelay_retain_removed_usage();
CREATE TRIGGER hold_preserve_usage_truncate BEFORE TRUNCATE ON usage_logs
    FOR EACH STATEMENT EXECUTE FUNCTION modurelay_retain_removed_usage();

-- The former per-reservation lateral UNION repeated all log lookups for every
-- cleanup batch on a hot wallet. Keep the same cross-gateway veto, but join
-- each source as a set. Repeated gateway ids cannot multiply the result.
CREATE OR REPLACE FUNCTION modurelay_retain_hold_client_conflict() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    src text := CASE WHEN TG_OP='TRUNCATE' THEN format('%I.%I',TG_TABLE_SCHEMA,TG_TABLE_NAME) ELSE 'removed_ops' END;
BEGIN
    EXECUTE format($sql$
        WITH removed AS MATERIALIZED (
            SELECT user_id,trim(client_request_id) AS cid,min(request_id) AS gw,
                   bool_or(request_id IS NULL) OR min(request_id)<>max(request_id) AS multiple
            FROM %s WHERE user_id IS NOT NULL AND nullif(trim(client_request_id),'') IS NOT NULL
              AND ($1='ops_error_logs' OR request_id<>'')
            GROUP BY user_id,trim(client_request_id)
        ), active AS MATERIALIZED (
            SELECT h.user_id,h.reservation_id,h.gateway_request_id,h.hold_origin->>'client' AS client
            FROM billing_balance_reservations h WHERE h.user_id IN (SELECT user_id FROM removed)
        ), identities AS (
            SELECT a.*,a.client AS cid FROM active a
            UNION ALL SELECT a.*,p.correlation->>'client_request_id' FROM active a
                JOIN billing_balance_release_proofs p USING(user_id,reservation_id)
            UNION ALL SELECT a.*,trim(e.client_request_id) FROM active a JOIN ops_error_logs e
                ON e.user_id=a.user_id AND e.request_id=a.gateway_request_id AND a.gateway_request_id<>''
            UNION ALL SELECT a.*,trim(s.client_request_id) FROM active a JOIN ops_system_logs s
                ON s.user_id=a.user_id AND s.request_id=a.gateway_request_id AND a.gateway_request_id<>''
        )
        INSERT INTO billing_hold_retained_evidence(user_id,reservation_id,source,gateway_id)
        SELECT DISTINCT i.user_id,i.reservation_id,'client_conflict',i.gateway_request_id
        FROM identities i JOIN removed r ON r.user_id=i.user_id AND r.cid=i.cid
        WHERE r.multiple OR r.gw IS DISTINCT FROM i.gateway_request_id
        ORDER BY i.user_id,i.reservation_id ON CONFLICT DO NOTHING
    $sql$,src) USING TG_TABLE_NAME;
    RETURN NULL;
END $$;
