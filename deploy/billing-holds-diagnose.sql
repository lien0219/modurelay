-- PostgreSQL 只读；适用 325 及之后的主库。默认复核截图中的 #87，其他用户更改下方的 87 和第三段错误编号。
BEGIN TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL modurelay.hold_user = '87';
SET LOCAL statement_timeout = '20s';
SET LOCAL lock_timeout = '2s';

-- 1. 总额、明细和可用余额，同一快照。账面余额不再减任何历史账务记录。
SELECT now() AS sampled_at,u.id AS user_id,u.balance AS book_usd,t.reserved_usd,
       u.balance-coalesce(t.reserved_usd,0) AS available_usd,
       count(h.reservation_id) AS holds,count(*) FILTER (WHERE h.created_at<now()-interval '2 hours') AS aged,
       coalesce(sum(h.amount_usd),0) AS detail_usd,
       coalesce(t.reserved_usd,0)=coalesce(sum(h.amount_usd),0) AS totals_match
FROM users u LEFT JOIN billing_balance_reservation_totals t ON t.user_id=u.id
LEFT JOIN billing_balance_reservations h ON h.user_id=u.id
WHERE u.id=current_setting('modurelay.hold_user')::bigint
GROUP BY u.id,u.balance,t.reserved_usd;

-- 2. 每笔只算一次。只认同用户、同网关号且双方唯一的日志，不按金额或时间猜关联。
-- 上游 HTTP 和账号为最后一次尝试，attempts 为完整记录的尝试数；路由 404 不代表上游 404。
WITH held AS MATERIALIZED (
    SELECT h.*,count(*) OVER(PARTITION BY gateway_request_id) AS same_gateway
    FROM billing_balance_reservations h WHERE h.user_id=current_setting('modurelay.hold_user')::bigint
), classified AS (
    SELECT h.reservation_id,h.created_at,h.amount_usd,
           CASE WHEN h.gateway_request_id='' OR h.same_gateway<>1 OR e.matches>1 OR e.created_at<h.created_at THEN 'ambiguous'
                WHEN e.id IS NULL THEN 'no_error_log' ELSE 'one_error_log' END AS link,
           CASE WHEN h.deferred_request_id IS NOT NULL THEN 'deferred'
                WHEN j.id IS NOT NULL THEN 'settlement_job'
                WHEN p.conflict_reason IS NOT NULL THEN 'conflict:'||p.conflict_reason
                WHEN p.reservation_id IS NOT NULL THEN 'proof:'||p.proof_kind
                ELSE 'no_proof' END AS recovery,
           e.id AS error_id,e.model,e.error_phase,e.status_code AS gateway_http,
           coalesce(e.upstream_errors->-1->>'upstream_status_code',e.upstream_status_code::text) AS upstream_http,
           coalesce(e.upstream_errors->-1->>'account_id',e.account_id::text) AS account_id,
           CASE WHEN jsonb_typeof(e.upstream_errors)='array' THEN jsonb_array_length(e.upstream_errors) END AS attempts,
           nullif(trim(e.upstream_errors->-1->>'upstream_request_id'),'') IS NOT NULL AS last_upstream_id_present
    FROM held h
    LEFT JOIN LATERAL (
        SELECT o.id,o.created_at,o.model,o.error_phase,o.status_code,o.upstream_status_code,o.account_id,o.upstream_errors,count(*) OVER() AS matches
        FROM ops_error_logs o WHERE o.user_id=h.user_id AND o.request_id=h.gateway_request_id AND h.gateway_request_id<>''
        ORDER BY o.id DESC LIMIT 1
    ) e ON true
    LEFT JOIN billing_balance_release_proofs p USING(user_id,reservation_id)
    LEFT JOIN billing_usage_settlement_jobs j ON j.reservation_id=h.reservation_id
)
SELECT link,recovery,CASE WHEN link='one_error_log' THEN model END AS model,
       CASE WHEN link='one_error_log' THEN error_phase END AS phase,
       CASE WHEN link='one_error_log' THEN gateway_http END AS gateway_http,
       CASE WHEN link='one_error_log' THEN upstream_http END AS upstream_http,
       CASE WHEN link='one_error_log' THEN account_id END AS account_id,
       CASE WHEN link='one_error_log' THEN attempts END AS attempts,
       CASE WHEN link='one_error_log' THEN last_upstream_id_present END AS last_upstream_id_present,
       count(*) AS holds,count(*) FILTER(WHERE created_at<now()-interval '2 hours') AS aged,
       sum(amount_usd) AS reserved_usd,min(created_at) AS oldest,max(created_at) AS newest
FROM classified GROUP BY 1,2,3,4,5,6,7,8,9 ORDER BY reserved_usd DESC;

-- 3. 只核对截图中的两个错误编号。按精确请求键抽查；非唯一或已清理时不推断没有扣费。
-- 只有一个候选且用户匹配才显示其金额；NULL 不等于零。仅作为本地候选，不能代替完整复核（含意图 UUID、上游账单、重试、迟到证据）。
WITH samples AS (
    SELECT o.id,o.user_id,o.api_key_id,o.request_id,o.client_request_id,o.created_at,o.model,
           o.error_phase,o.status_code,o.upstream_status_code,o.upstream_errors
    FROM ops_error_logs o WHERE o.user_id=current_setting('modurelay.hold_user')::bigint AND o.id IN (168337,169962)
), keys AS (
    SELECT s.*,array_remove(ARRAY['client:'||nullif(trim(s.client_request_id),''),
        'local:'||nullif(s.request_id,''),nullif(s.request_id,'')] || ARRAY(
        SELECT nullif(trim(a->>'upstream_request_id'),'') FROM jsonb_array_elements(
            CASE WHEN jsonb_typeof(s.upstream_errors)='array' THEN s.upstream_errors ELSE '[]'::jsonb END) a),NULL) AS ids
    FROM samples s
)
SELECT k.id AS error_id,k.model,k.error_phase,k.status_code AS gateway_http,k.upstream_status_code AS upstream_http,
       k.request_id AS gateway_id,h.reservation_id,h.amount_usd AS held_usd,h.created_at AS held_at,
       p.proof_kind,p.conflict_reason,p.outcome,j.id IS NOT NULL AS has_job,
       (SELECT count(*) FROM usage_logs l WHERE l.user_id=k.user_id AND l.request_id=ANY(k.ids)) AS usage_candidates,
       claims.live_candidates,claims.archived_candidates,claims.single_candidate_balance_cost,
       claims.single_candidate_subscription_cost,
       (SELECT array_agg(DISTINCT i.state) FROM ops_billing_intents i WHERE i.user_id=k.user_id AND i.request_id=ANY(k.ids)) AS intent_states
FROM keys k LEFT JOIN billing_balance_reservations h ON h.user_id=k.user_id AND h.gateway_request_id=k.request_id AND k.request_id<>''
LEFT JOIN billing_balance_release_proofs p ON p.user_id=h.user_id AND p.reservation_id=h.reservation_id
LEFT JOIN billing_usage_settlement_jobs j ON j.reservation_id=h.reservation_id
LEFT JOIN LATERAL (
    SELECT count(*) FILTER(WHERE NOT archived) AS live_candidates,
           count(*) FILTER(WHERE archived) AS archived_candidates,
           CASE WHEN count(*)=1 AND min(owner_id)=k.user_id THEN min(balance_cost) END AS single_candidate_balance_cost,
           CASE WHEN count(*)=1 AND min(owner_id)=k.user_id THEN min(subscription_cost) END AS single_candidate_subscription_cost
    FROM (
        SELECT false AS archived,d.observation_user_id AS owner_id,d.balance_cost,d.subscription_cost
        FROM usage_billing_dedup d WHERE d.api_key_id=k.api_key_id AND d.request_id=ANY(k.ids)
        UNION ALL
        SELECT true,d.observation_user_id,d.balance_cost,d.subscription_cost
        FROM usage_billing_dedup_archive d WHERE d.api_key_id=k.api_key_id AND d.request_id=ANY(k.ids)
    ) d
) claims ON true
ORDER BY k.id,h.reservation_id;
ROLLBACK;
