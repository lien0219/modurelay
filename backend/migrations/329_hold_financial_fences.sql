-- No historical releases, balance changes, or synthetic billing claims. Existing
-- receipts without an authoritative client identity remain UUID-only.
SET LOCAL lock_timeout = '3s';
CREATE TABLE billing_hold_settlement_fences (
    user_id bigint NOT NULL, api_key_id bigint NOT NULL CHECK(api_key_id>0),
    request_id text NOT NULL CHECK(length(request_id) BETWEEN 1 AND 263),
    reservation_id uuid NOT NULL, created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(api_key_id,request_id,user_id),
    FOREIGN KEY(user_id,reservation_id) REFERENCES billing_balance_review_audit(user_id,reservation_id) DEFERRABLE INITIALLY DEFERRED
);

-- Writers share the same wallet guard. A reviewer takes the exclusive side NOWAIT
-- then re-reads in a *new* READ COMMITTED statement. No global ledger lock.
CREATE FUNCTION modurelay_hold_writer() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.user_id IS NOT NULL AND NEW.user_id>0 THEN
        PERFORM pg_advisory_xact_lock_shared(hashtextextended('hold-evidence:'||NEW.user_id::text,0));
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER hold_intent_writer BEFORE INSERT OR UPDATE ON ops_billing_intents
    FOR EACH ROW EXECUTE FUNCTION modurelay_hold_writer();
CREATE TRIGGER hold_job_writer BEFORE INSERT OR UPDATE ON billing_usage_settlement_jobs
    FOR EACH ROW EXECUTE FUNCTION modurelay_hold_writer();
CREATE TRIGGER hold_usage_writer BEFORE INSERT OR UPDATE ON usage_logs
    FOR EACH ROW EXECUTE FUNCTION modurelay_hold_writer();
CREATE TRIGGER hold_error_writer BEFORE INSERT OR UPDATE ON ops_error_logs
    FOR EACH ROW EXECUTE FUNCTION modurelay_hold_writer();
CREATE TRIGGER hold_system_writer BEFORE INSERT OR UPDATE ON ops_system_logs
    FOR EACH ROW EXECUTE FUNCTION modurelay_hold_writer();

-- The composite key is the exact identity used by the monetary dedup table.
-- Check only *new* claims, never change idempotent replays into new effects.
-- A VOLATILE trigger executes the lookup using a fresh snapshot after waiting.
CREATE FUNCTION modurelay_guard_waived_claim() RETURNS trigger LANGUAGE plpgsql VOLATILE AS $$
BEGIN
    IF NEW.observation_user_id IS NOT NULL THEN
        PERFORM pg_advisory_xact_lock_shared(hashtextextended('hold-evidence:'||NEW.observation_user_id::text,0));
    END IF;
    PERFORM pg_advisory_xact_lock_shared(hashtextextended('hold-claim:'||NEW.api_key_id::text,0));
    IF TG_TABLE_NAME='usage_billing_dedup' AND EXISTS (
        SELECT 1 FROM billing_hold_settlement_fences f
        WHERE f.api_key_id=NEW.api_key_id AND f.request_id=NEW.request_id
          AND (NEW.observation_user_id IS NULL OR NEW.observation_user_id=f.user_id)
    ) THEN
        RAISE EXCEPTION 'settlement blocked by platform waiver: billing key requires review' USING ERRCODE='23514', CONSTRAINT='billing_hold_waived_claim';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER hold_live_claim AFTER INSERT ON usage_billing_dedup
    FOR EACH ROW EXECUTE FUNCTION modurelay_guard_waived_claim();
CREATE TRIGGER hold_archive_claim AFTER INSERT ON usage_billing_dedup_archive
    FOR EACH ROW EXECUTE FUNCTION modurelay_guard_waived_claim();

-- An Ops retention run must never promote a previously blocked hold into
-- an unlinked waiver. Keep only identifiers and attempt status, not the raw
-- record (which may contain request bodies, provider responses or headers).
CREATE TABLE billing_hold_retained_evidence (
    user_id bigint NOT NULL, reservation_id uuid NOT NULL,
    source text NOT NULL CHECK(source IN ('ops_error_logs','ops_system_logs')),
    gateway_id text NOT NULL, client_id text, api_key_id bigint,
    error_id bigint, attempts jsonb, retained_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(user_id,reservation_id,source)
);
CREATE INDEX billing_hold_retained_client_idx ON billing_hold_retained_evidence(user_id,client_id);

-- DELETE uses a transition table; TRUNCATE runs before the rows vanish. One
-- immutable blocker per source/hold, including ambiguous and partial logs.
CREATE FUNCTION modurelay_retain_hold_evidence() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    src text := CASE WHEN TG_OP='TRUNCATE' THEN format('%I.%I',TG_TABLE_SCHEMA,TG_TABLE_NAME) ELSE 'removed_ops' END;
    detail text := 'NULL::bigint AS error_id, NULL::jsonb AS attempts';
BEGIN
    IF TG_TABLE_NAME='ops_error_logs' THEN
        detail := $projection$o.id AS error_id,
          (SELECT jsonb_agg(jsonb_build_object('account_id',v->>'account_id',
              'upstream_request_id',left(v->>'upstream_request_id',255),
              'upstream_status_code',v->>'upstream_status_code'))
           FROM jsonb_array_elements(CASE WHEN jsonb_typeof(o.upstream_errors)='array'
             THEN o.upstream_errors ELSE '[]'::jsonb END) v) AS attempts$projection$;
    END IF;
    EXECUTE format($sql$
        INSERT INTO billing_hold_retained_evidence(user_id,reservation_id,source,gateway_id,client_id,api_key_id,error_id,attempts)
        SELECT h.user_id,h.reservation_id,$1,h.gateway_request_id,nullif(trim(o.client_request_id),''),o.api_key_id,%s
        FROM %s o JOIN billing_balance_reservations h
          ON h.user_id=o.user_id AND h.gateway_request_id=o.request_id AND o.request_id<>''
        ORDER BY h.user_id,h.reservation_id ON CONFLICT DO NOTHING
    $sql$,detail,src) USING TG_TABLE_NAME;
    RETURN NULL;
END $$;
CREATE TRIGGER hold_retained_writer BEFORE INSERT ON billing_hold_retained_evidence
    FOR EACH ROW EXECUTE FUNCTION modurelay_hold_writer();
CREATE TRIGGER hold_preserve_error_delete AFTER DELETE ON ops_error_logs
    REFERENCING OLD TABLE AS removed_ops FOR EACH STATEMENT EXECUTE FUNCTION modurelay_retain_hold_evidence();
CREATE TRIGGER hold_preserve_error_truncate BEFORE TRUNCATE ON ops_error_logs
    FOR EACH STATEMENT EXECUTE FUNCTION modurelay_retain_hold_evidence();
CREATE TRIGGER hold_preserve_system_delete AFTER DELETE ON ops_system_logs
    REFERENCING OLD TABLE AS removed_ops FOR EACH STATEMENT EXECUTE FUNCTION modurelay_retain_hold_evidence();
CREATE TRIGGER hold_preserve_system_truncate BEFORE TRUNCATE ON ops_system_logs
    FOR EACH STATEMENT EXECUTE FUNCTION modurelay_retain_hold_evidence();
