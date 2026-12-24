-- Historical links are independent of active reservations and Ops retention.
-- No raw bodies, client identifiers or credentials. The same link survives
-- archival. A late observation is never permission to debit or reserve again.
CREATE TABLE billing_hold_release_links (
    account_id text NOT NULL,
    upstream_request_id text NOT NULL,
    user_id bigint NOT NULL,
    reservation_id uuid NOT NULL,
    amount_usd numeric(28,8) NOT NULL,
    released_at timestamptz NOT NULL,
    source text NOT NULL CHECK (source IN ('automatic','single','batch')),
    PRIMARY KEY (account_id,upstream_request_id,user_id,reservation_id)
);
CREATE INDEX billing_hold_links_receipt ON billing_hold_release_links(user_id,reservation_id);

-- Protect old receipts as well as new ones. Fall back to a unique, matching
-- Ops event only if the original attempt list was not retained. A reused
-- gateway ID alone is never enough to attribute a provider charge.
CREATE FUNCTION modurelay_link_hold_release(uid bigint, rid uuid, gateway text,
    amount numeric, released timestamptz, origin text, attempts jsonb,
    error_log_id bigint, local_key_id bigint, held timestamptz)
RETURNS void LANGUAGE plpgsql VOLATILE SECURITY INVOKER AS $$
DECLARE
    matches int;
BEGIN
    IF attempts IS NULL OR attempts='[]'::jsonb THEN
        SELECT o.upstream_errors,count(*) OVER () INTO attempts,matches FROM (
            SELECT e.upstream_errors FROM ops_error_logs e
            WHERE e.user_id=uid AND e.request_id=gateway AND gateway<>''
              AND (error_log_id IS NULL OR e.id=error_log_id)
              AND (local_key_id IS NULL OR e.api_key_id=local_key_id)
              AND (held IS NULL OR e.created_at>=held)
              AND e.created_at<=released LIMIT 2
        ) o LIMIT 1;
        IF matches IS DISTINCT FROM 1 THEN RETURN; END IF;
    END IF;
    IF jsonb_typeof(attempts) IS DISTINCT FROM 'array' THEN RETURN; END IF;
    INSERT INTO billing_hold_release_links(account_id,upstream_request_id,user_id,reservation_id,amount_usd,released_at,source)
    SELECT v->>'account_id',request_key,uid,rid,amount,released,origin
    FROM jsonb_array_elements(attempts) v
    CROSS JOIN LATERAL (SELECT coalesce(v->>'upstream_request_id',v->>'request_id') AS request_key) k
    WHERE (v->>'account_id') ~ '^[1-9][0-9]{0,18}$' AND length(request_key) BETWEEN 1 AND 255
    ON CONFLICT DO NOTHING;
END $$;

CREATE FUNCTION modurelay_link_auto_hold_release() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM modurelay_link_hold_release(NEW.user_id,NEW.reservation_id,NEW.gateway_request_id,
        NEW.amount_usd,NEW.completed_at,'automatic',NEW.correlation->'attempts',NULL,
        (NEW.correlation->>'api_key_id')::bigint,NEW.held_at);
    RETURN NEW;
END $$;
CREATE TRIGGER billing_hold_link_auto AFTER INSERT OR UPDATE OF outcome ON billing_balance_release_proofs
    FOR EACH ROW WHEN (NEW.outcome='released' AND NEW.proof_kind='all_rejected')
    EXECUTE FUNCTION modurelay_link_auto_hold_release();

CREATE FUNCTION modurelay_link_manual_hold_release() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    attempts jsonb;
BEGIN
    IF NEW.batch_id IS NOT NULL THEN
        SELECT item->'attempts' INTO attempts FROM billing_balance_review_batches b
        CROSS JOIN LATERAL jsonb_array_elements(b.items) item
        WHERE b.id=NEW.batch_id AND item->>'reservation_id'=NEW.reservation_id::text AND item->>'user_id'=NEW.user_id::text;
    END IF;
    PERFORM modurelay_link_hold_release(NEW.user_id,NEW.reservation_id,NEW.gateway_request_id,
        NEW.amount_usd,NEW.created_at,CASE WHEN NEW.batch_id IS NULL THEN 'single' ELSE 'batch' END,
        attempts,NEW.error_id,NEW.api_key_id,NULL);
    RETURN NEW;
END $$;
CREATE TRIGGER billing_hold_link_manual AFTER INSERT ON billing_balance_review_audit
    FOR EACH ROW WHEN (NEW.evidence_kind='provider_confirmed_unbilled')
    EXECUTE FUNCTION modurelay_link_manual_hold_release();

-- Upgrade only the correlation index, not the original receipts or balances.
-- Pre-321 proofs without reliable linkage cannot be reconstructed.
DO $$
BEGIN
    PERFORM modurelay_link_hold_release(p.user_id,p.reservation_id,p.gateway_request_id,p.amount_usd,
        p.completed_at,'automatic',p.correlation->'attempts',NULL,(p.correlation->>'api_key_id')::bigint,p.held_at)
    FROM (
        SELECT user_id,reservation_id,gateway_request_id,amount_usd,completed_at,held_at,correlation
        FROM billing_balance_release_proofs WHERE outcome='released' AND proof_kind='all_rejected'
        UNION ALL
        SELECT user_id,reservation_id,gateway_request_id,amount_usd,completed_at,held_at,correlation
        FROM billing_hold_proof_archive WHERE outcome='released' AND proof_kind='all_rejected'
    ) p;
    PERFORM modurelay_link_hold_release(a.user_id,a.reservation_id,a.gateway_request_id,a.amount_usd,a.created_at,
        CASE WHEN a.batch_id IS NULL THEN 'single' ELSE 'batch' END,
        (SELECT item->'attempts' FROM jsonb_array_elements(b.items) item
         WHERE item->>'reservation_id'=a.reservation_id::text AND item->>'user_id'=a.user_id::text),
        a.error_id,a.api_key_id,NULL)
    FROM billing_balance_review_audit a LEFT JOIN billing_balance_review_batches b ON b.id=a.batch_id
    WHERE a.evidence_kind='provider_confirmed_unbilled';
END $$;

-- One row per affected reservation even if multiple attempts were billed.
-- Details in the read-only reconciliation report retain each matched reference.
CREATE TABLE billing_hold_late_charges (
    user_id bigint NOT NULL,
    reservation_id uuid NOT NULL,
    amount_usd numeric(28,8) NOT NULL,
    released_at timestamptz NOT NULL,
    source text NOT NULL,
    detected_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY(user_id,reservation_id)
);
CREATE INDEX billing_hold_late_detected ON billing_hold_late_charges(detected_at);
CREATE FUNCTION modurelay_detect_late_charges() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO billing_hold_late_charges(user_id,reservation_id,amount_usd,released_at,source)
    SELECT DISTINCT l.user_id,l.reservation_id,l.amount_usd,l.released_at,l.source
    FROM imported e JOIN billing_hold_release_links l USING(account_id,upstream_request_id)
    WHERE e.verdict='billed' ORDER BY l.user_id,l.reservation_id
    ON CONFLICT (user_id,reservation_id) DO UPDATE SET detected_at=clock_timestamp();
    RETURN NULL;
END $$;
CREATE TRIGGER billing_hold_statement_arrival AFTER INSERT ON billing_hold_provider_evidence
    REFERENCING NEW TABLE AS imported FOR EACH STATEMENT EXECUTE FUNCTION modurelay_detect_late_charges();
INSERT INTO billing_hold_late_charges(user_id,reservation_id,amount_usd,released_at,source)
SELECT DISTINCT l.user_id,l.reservation_id,l.amount_usd,l.released_at,l.source
FROM billing_hold_provider_evidence e JOIN billing_hold_release_links l USING(account_id,upstream_request_id)
WHERE e.verdict='billed' ON CONFLICT DO NOTHING;
