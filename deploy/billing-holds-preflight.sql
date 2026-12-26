-- 迁移 336 后分别用清理角色、应用角色执行；只读，不授予权限。按角色核对结果，不能替代实际事务演练。
BEGIN TRANSACTION READ ONLY;
SET LOCAL statement_timeout = '5s';
SELECT current_user AS role_name, current_database() AS db_name, pg_is_in_recovery() AS replica,
       to_regprocedure('modurelay_hold_retired_key(bigint,timestamp with time zone,text[],text[])') IS NOT NULL AS late_lookup_installed,
       to_regclass('billing_hold_recovery_pauses') IS NOT NULL AS recovery_control_installed;
WITH required(scope,rel,permission) AS (VALUES
    ('ops_cleanup','ops_error_logs','DELETE'),('ops_cleanup','ops_system_logs','DELETE'),
    ('usage_cleanup','usage_logs','DELETE'),('usage_cleanup','usage_logs','SELECT'),
    ('usage_cleanup','billing_hold_retired_usage_keys','INSERT'),
    ('usage_cleanup','billing_hold_retired_usage_keys','SELECT'),
    ('ops_and_usage_cleanup','billing_hold_retained_evidence','INSERT'),
    ('ops_and_usage_cleanup','billing_hold_retained_evidence','SELECT'),
    ('cleanup_and_review','ops_error_logs','SELECT'),('cleanup_and_review','ops_system_logs','SELECT'),
    ('cleanup_and_review','billing_balance_reservations','SELECT'),
    ('cleanup_and_review','billing_balance_release_proofs','SELECT'),
    ('review_and_recovery','billing_hold_retired_usage_keys','SELECT'),
    ('review_and_recovery','billing_hold_retained_evidence','SELECT'),
    ('recovery','billing_hold_recovery_pauses','SELECT')
)
SELECT scope,rel,permission,coalesce(has_table_privilege(current_user,to_regclass(rel),permission),false) AS granted
FROM required
UNION ALL SELECT 'usage_cleanup','billing_hold_retired_usage_keys','UPDATE(retired_at)',
    coalesce(has_column_privilege(current_user,to_regclass('billing_hold_retired_usage_keys'),'retired_at','UPDATE'),false)
UNION ALL SELECT 'ops_and_usage_cleanup','billing_balance_reservations','row lock (any UPDATE column)',
    coalesce(has_any_column_privilege(current_user,to_regclass('billing_balance_reservations'),'UPDATE'),false)
ORDER BY 1,2,3;
WITH required(rel,name) AS (VALUES
    ('usage_logs','hold_preserve_usage_delete'),('usage_logs','hold_preserve_usage_truncate'),
    ('ops_system_logs','hold_preserve_system_delete'),('ops_error_logs','hold_preserve_error_delete'),
    ('ops_error_logs','hold_retain_error_conflict_delete'),('ops_system_logs','hold_retain_system_conflict_delete'),
    ('billing_hold_retained_evidence','hold_retained_writer'),
    ('billing_balance_release_proofs','hold_recovery_interlock')
)
SELECT r.rel,r.name,coalesce(t.tgenabled IN ('O','A'),false) AS enabled
FROM required r LEFT JOIN pg_trigger t ON t.tgrelid=to_regclass(r.rel) AND t.tgname=r.name
ORDER BY r.rel,r.name;
ROLLBACK;
