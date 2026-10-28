# SQL 结构变更说明 0.4.3 至 0.4.8

核对日期：2026-10-26。目标提交：`a105cea51`，当前分支 `hwlv-invoice-business`，代码版本 `0.4.8`。本说明对比已提交代码，不代表目标数据库已经执行迁移。

## 2026-10-28 补充迁移

本次历史充值与余额兑换开票修复另新增 [282_invoice_recharge_sources.sql](../backend/migrations/282_invoice_recharge_sources.sql)，不包含在下方截至 `a105cea51` 的 12 个迁移清单中。

该迁移为 `payment_orders(recharge_code)` 增加非空值部分索引 `idx_payment_orders_recharge_code`，用于排除已关联支付订单的兑换码，避免重复累计。它不新增表或字段，不改写历史发票金额或充值数据。部署本次修复时也需执行 282；大表创建索引期间可能阻塞写入，应安排合适的迁移窗口。

可用 `SELECT to_regclass('public.idx_payment_orders_recharge_code');` 检查索引是否存在，并核对 `schema_migrations` 中的 `282_invoice_recharge_sources.sql` 记录。

## 截至 0.4.8 的结构变更

本轮有原有表结构变更，主要是新增监控字段、索引和触发器；没有旧表或旧字段改名、删表、删字段，也没有修改原有字段类型。账户余额和订阅用量字段名称、类型保留，但其写入会触发新增的账户监控投影维护。

## 版本范围

| 升级范围 | SQL 迁移差异 | 结论 |
| --- | --- | --- |
| `v0.4.3 → a105cea51` | 新增 12 个迁移文件，涉及编号 271–281，其中有两个不同文件名的 271 | 包含监控、账务核对和发票全部变更 |
| `v0.4.7 → a105cea51` | 仅新增 `271_invoice_applications.sql`、`281_invoice_documents.sql` | 仅发票两张新表及默认关闭开关；不再修改 0.4.7 已有的账户、计费和监控表 |

相对 `v0.4.3`，12 个文件均为新增，没有修改、删除或重命名已有迁移文件；`backend/ent/schema` 及 Ent 生成代码没有变化。SQL 迁移是本项目数据库结构的权威来源，不能只查看 Ent schema 判断有无数据库变更。

主要提交：`e5669869d`（监控和账务核对，2026-10-23）、`e72355f0d`（发票申请，同日）、`1a3b08a60`（发票 PDF 和导出，同日）。

## 原有表新增字段

此节以 `v0.4.3` 为基线；`ops_alert_silences` 属于历史已定义表的恢复与扩展，单独说明如下。无默认值的可空列在既有记录上初始为 `NULL`；账户投影列随后由 280 回填。

| 表 | 新增字段 | 类型 | 允许 NULL / 默认值 | 用途 | 迁移 |
| --- | --- | --- | --- | --- | --- |
| `users` | `ops_balance_expected` | `NUMERIC(30,10)` | 可空，无默认 | 余额预期值，用于独立核对 | 280 |
| `users` | `ops_frozen_expected` | `NUMERIC(30,10)` | 可空，无默认 | 冻结余额预期值 | 280 |
| `users` | `ops_ledger_revision` | `BIGINT` | 不可空，`0` | 账户投影版本 | 280 |
| `users` | `ops_ledger_coverage_gap` | `BOOLEAN` | 不可空，`FALSE` | 账务观察覆盖缺口 | 280 |
| `user_subscriptions` | `ops_daily_expected` | `NUMERIC(30,10)` | 可空，无默认 | 日用量预期值 | 280 |
| `user_subscriptions` | `ops_weekly_expected` | `NUMERIC(30,10)` | 可空，无默认 | 周用量预期值 | 280 |
| `user_subscriptions` | `ops_monthly_expected` | `NUMERIC(30,10)` | 可空，无默认 | 月用量预期值 | 280 |
| `user_subscriptions` | `ops_ledger_revision` | `BIGINT` | 不可空，`0` | 订阅投影版本 | 280 |
| `user_subscriptions` | `ops_ledger_coverage_gap` | `BOOLEAN` | 不可空，`FALSE` | 账务观察覆盖缺口 | 280 |
| `usage_billing_dedup` | `expected_usage_cost` | `NUMERIC(20,8)` | 可空，无默认 | 结算期望用量金额 | 273 |
| `usage_billing_dedup` | `balance_cost` | `NUMERIC(20,8)` | 可空，无默认 | 余额扣费证据 | 273 |
| `usage_billing_dedup` | `subscription_cost` | `NUMERIC(20,8)` | 可空，无默认 | 订阅扣费证据 | 273 |
| `usage_billing_dedup_archive` | `expected_usage_cost` | `NUMERIC(20,8)` | 可空，无默认 | 归档结算期望金额 | 273 |
| `usage_billing_dedup_archive` | `balance_cost` | `NUMERIC(20,8)` | 可空，无默认 | 归档余额扣费证据 | 273 |
| `usage_billing_dedup_archive` | `subscription_cost` | `NUMERIC(20,8)` | 可空，无默认 | 归档订阅扣费证据 | 273 |
| `ops_alert_rules` | `min_requests` | `INT` | 不可空，`0` | 告警最低样本量 | 271_ops |
| `ops_alert_rules` | `evaluation_revision` | `BIGINT` | 不可空，`1` | 告警评估规则版本 | 276 |
| `ops_alert_events` | `resource_key` | `TEXT` | 不可空，空字符串 | 资源身份与告警去重 | 272 |
| `ops_alert_events` | `incident_id` | `BIGINT` | 可空，无默认 | 外键指向 `ops_alert_incidents(id)` | 272 |
| `ops_alert_silences` | `resource_key` | `TEXT` | 不可空，空字符串 | 按资源静默 | 272 |
| `ops_system_metrics` | `capacity` | `JSONB` | 可空，无默认 | 数据库及 Redis 容量数据 | 275 |

以上共 21 列，涉及 8 个历史表名，其中 `ops_alert_silences` 可能需要先恢复建表。`users.balance`、`users.frozen_balance`、`user_subscriptions.daily_usage_usd/weekly_usage_usd/monthly_usage_usd` 均未改名或改类型；`usage_logs`、`payment_orders`、`api_keys` 本轮没有结构迁移。

### 旧表新增索引和外键

| 表 | 对象 | 定义及影响 |
| --- | --- | --- |
| `ops_alert_events` | `ops_alert_active_resource_unique` | 唯一索引 `(rule_id, resource_key) WHERE status = 'firing'`；对于非空 rule_id，同规则、同资源的有效 firing 事件被约束为唯一，迁移先处理历史重复 |
| `ops_alert_events` | `ops_alert_event_incident` | 索引 `(incident_id, status) WHERE incident_id IS NOT NULL` |
| `ops_alert_events` | `incident_id` 外键 | 引用 `ops_alert_incidents(id)`，没有指定级联删除 |
| `ops_alert_silences` | `idx_ops_alert_silences_lookup` | 如果缺失则恢复 `(rule_id, platform, group_id, region, until)` 索引 |
| `ops_alert_silences` | `ops_alert_silence_resource_lookup` | 新增 `(rule_id, resource_key, until) WHERE resource_key <> ''` 索引 |

`ops_alert_silences` 的原始定义在 [037 迁移](../backend/migrations/037_ops_alert_silences.sql)，但文件同时包含 Goose Down 的 `DROP TABLE`。现有 runner 执行整份 SQL，不识别 Up/Down 分段，因此 272 用 `CREATE TABLE IF NOT EXISTS` 恢复缺失的表，再加资源字段。它不是本轮全新业务表，也不会恢复过去已被删除的静默记录。

## 本轮新增表

12 个迁移中共出现 20 条 `CREATE TABLE`：19 张全新表，另 1 条用于上述 `ops_alert_silences` 的恢复。以下列出 19 张新表及主要键约束；全部字段定义以文末原始迁移链接为准。

| 新表 | 主要用途 | 主键与关键约束 | 迁移 |
| --- | --- | --- | --- |
| `invoice_applications` | 发票申请与处理状态 | `id` 主键，`application_no` 唯一，`user_id → users(id)`；金额为人民币分，最低 30000 分；票种、抬头、状态及专票资料有 CHECK | 271_invoice、281 |
| `invoice_documents` | PDF 内容与元数据 | `invoice_id` 同时为主键和申请表外键，删除申请级联删除文件；每申请至多一份 PDF，大小 `1..10485760` 字节且需与 BYTEA 长度一致 | 281 |
| `ops_alert_rule_states` | 规则持续触发计数、评估时间和版本 | `rule_id` 主键，无规则外键 | 271_ops、276 |
| `ops_alert_resource_states` | 按规则及资源保存评估进度 | `(rule_id, resource_key)` 联合主键 | 272、276 |
| `ops_alert_deliveries` | 告警邮件/Webhook 持久投递队列 | `id` 主键；事件外键级联删除；`(event_id, channel, transition, target)` 唯一；渠道、转换和状态 CHECK | 272 |
| `ops_alert_delivery_attempts` | 每次通知尝试结果 | `id` 主键；投递任务外键级联删除；`lease_token` 唯一 | 272 |
| `ops_alert_incidents` | 同资源的关联告警事故 | `id` 主键；`resource_key` 在 `status='firing'` 时唯一 | 272 |
| `ops_billing_reconciliation_findings` | 缺失用量日志、金额不符的核对结果 | `id` 主键；`settlement_id` 唯一；`kind` 限两种异常类型 | 273 |
| `ops_billing_reconciliation_snapshot` | 结算核对进度与汇总 | `id` 主键且必须为 `1` | 273 |
| `ops_kubernetes_events` | Kubernetes 对象事件归档 | `(cluster, namespace, event_uid)` 主键；事件次数不得为负 | 274、277 |
| `ops_kubernetes_pod_limits` | Pod CPU/内存当前限额快照 | `(cluster, namespace, uid, resource)` 主键；resource 限 cpu/memory；带 bounded/limit_value CHECK | 277 |
| `ops_billing_intents` | 结算及图片冻结/扣费/释放操作意图 | `id` 主键；`(request_id, api_key_id, operation, request_fingerprint)` 唯一；operation/state CHECK | 278 |
| `ops_billing_compensation_outbox` | 账务证据复核与人工处理队列 | `id` 主键；`intent_id` 唯一并引用意图表；state 限 queued/manual_required/resolved | 278 |
| `ops_billing_operation_audit` | 人工处理账务异常的审计记录 | `id` 主键；`outbox_id` 引用复核队列 | 278 |
| `ops_billing_operational_snapshot` | 失败结算、积压和账户差异汇总 | `id` 主键且必须为 `1` | 278 |
| `ops_billing_recording_gaps` | 各实例账务观测漏记计数 | `instance_id` 主键 | 278 |
| `ops_billing_recording_gap_audit` | 漏记缺口确认记录 | `id` 主键；`instance_id` 引用漏记表 | 278 |
| `ops_account_ledger_heads` | 账户基线、预期值、实际值与核对状态 | `(account_type, account_id, field)` 主键 | 279、280 |
| `ops_account_ledger_entries` | 账户变动观测；最终后台写入版本区间汇总 | `id` 主键；新增版本区间唯一索引，见下表 | 279、280 |

### 本轮新表后续又增加的字段

这些表相对 0.4.3 都是新表，但若曾部署本轮中间提交，需要把后续 ALTER 一并执行。

| 表 | 后续新增字段及默认值 | 迁移 |
| --- | --- | --- |
| `ops_alert_rule_states` | `rule_revision BIGINT NOT NULL DEFAULT 1` | 276 |
| `ops_alert_resource_states` | `rule_revision BIGINT NOT NULL DEFAULT 1` | 276 |
| `ops_kubernetes_events` | `object_kind VARCHAR(64) NOT NULL DEFAULT 'Pod'`；`object_name`、`object_uid` 均为 `VARCHAR(253) NOT NULL DEFAULT ''` | 277 |
| `ops_account_ledger_heads` | `source_revision BIGINT NOT NULL DEFAULT 0`；`coverage_incomplete BOOLEAN NOT NULL DEFAULT FALSE` | 280 |
| `ops_account_ledger_entries` | `observation_kind TEXT NOT NULL DEFAULT 'transaction'`；`previous_revision`、`source_revision` 为可空 `BIGINT`，无默认 | 280 |
| `invoice_applications` | `contact VARCHAR(200) NOT NULL DEFAULT ''`；`requested_issue_date DATE` 可空，无默认 | 281 |

280 还新增唯一索引 `idx_ops_account_ledger_aggregate_revision`：`(account_type, account_id, field, source_revision) WHERE source_revision IS NOT NULL`，用于后台聚合记录幂等。

## 会改变既有数据的迁移

本轮迁移没有 `DELETE` 或 `TRUNCATE` 数据语句，但不只是空表建结构：

| 迁移 | 数据变化 |
| --- | --- |
| 271_invoice | 向 `settings` 插入 `invoice_enabled=false`；同 key 已存在时不覆盖。`settings` 表结构没有变化 |
| 272 | `ops_alert_events.resource_key` 从 `dimensions->>'resource_key'` 回填，缺失值仍为空字符串 |
| 272 | 对非空 `rule_id` 的重复 firing 事件，按规则＋资源分组保留 `fired_at DESC, id DESC` 最新一条；其余改为 `manual_resolved` 并写入 `resolved_at=NOW()`，不删除历史事件 |
| 272 | 旧 `metric_type` 值 `p95_latency_ms`、`p99_latency_ms` 分别改为 `http_p95_ms`、`http_p99_ms`，对应 `min_requests` 至少设为 20。这里修改的是字段里的数据值，不是字段名 |
| 272 | 插入默认启用的“监控数据源不可用”告警规则，P1、邮件通知开启、持续两分钟；同名规则已存在时不覆盖 |
| 277 | 当 `object_uid=''` 时，用旧 `pod`、`pod_uid` 回填 `object_name`、`object_uid`；旧字段保留 |
| 279 | 扫描全部用户及订阅，把当前余额、冻结金额、日/周/月用量写入账户基线表；已有同主键基线不覆盖 |
| 280 | 全表回填 `users`、`user_subscriptions` 的新增预期值，优先保留 279 的 expected_amount，缺失时才取实际值；历史基线不足时标记 coverage gap。不会借此修正用户实际余额或订阅实际用量 |

273 新增的三种金额证据列不回填旧历史，旧记录保留 `NULL`；275 的历史 `capacity` 也保留 `NULL`，避免把没有证据的数据当成零或健康状态。

## 账户触发器的最终状态

279 创建 `ops_capture_account_ledger()` 和两个 AFTER 触发器，在用户/订阅变动时同步写账本观察表。280 随后删除并重建这两个同名触发器，最终改用 `ops_capture_account_projection()`。

| 所属表 | 触发器名 | 280 完成后的触发时机 | 最终作用 |
| --- | --- | --- | --- |
| `users` | `ops_account_ledger_user` | `BEFORE INSERT OR UPDATE OF balance, frozen_balance`，逐行 | 维护当前行的预期余额、冻结预期值、版本和缺口标志 |
| `user_subscriptions` | `ops_account_ledger_subscription` | `BEFORE INSERT OR UPDATE OF daily_usage_usd, weekly_usage_usd, monthly_usage_usd`，逐行 | 维护当前行的日/周/月预期用量、版本和缺口标志 |

最终触发器不再同步写 `ops_account_ledger_heads/entries`，也不再包含 DELETE 触发。后台核对程序独立写版本区间汇总，不应将这张账本表当成完整逐笔交易流水。279 的旧函数仍保留在数据库中，但这两个触发器不再引用它。

必须让 279 和 280 都成功应用，不能把仅执行到 279 的中间状态当成最终部署结果。实现见 [280 SQL](../backend/migrations/280_ops_account_projection_isolation.sql) 和 [后台账户投影核对](../backend/internal/repository/ops_billing_account_projection.go)。

## 迁移文件与执行方式

| 文件 | 内容 |
| --- | --- |
| [271_invoice_applications.sql](../backend/migrations/271_invoice_applications.sql) | 发票申请表、索引、默认关闭开关 |
| [271_ops_alert_min_requests_and_rule_state.sql](../backend/migrations/271_ops_alert_min_requests_and_rule_state.sql) | 最低告警样本数、规则状态表 |
| [272_ops_alert_resources_and_outbox.sql](../backend/migrations/272_ops_alert_resources_and_outbox.sql) | 资源告警、去重、事故、静默修复、投递及历史规则调整 |
| [273_ops_billing_reconciliation.sql](../backend/migrations/273_ops_billing_reconciliation.sql) | 结算金额证据、核对发现和快照 |
| [274_ops_kubernetes_events.sql](../backend/migrations/274_ops_kubernetes_events.sql) | Kubernetes 事件归档 |
| [275_ops_database_capacity.sql](../backend/migrations/275_ops_database_capacity.sql) | 系统指标容量 JSONB |
| [276_ops_alert_evaluation_revision.sql](../backend/migrations/276_ops_alert_evaluation_revision.sql) | 告警规则及评估状态版本 |
| [277_ops_kubernetes_resource_contract.sql](../backend/migrations/277_ops_kubernetes_resource_contract.sql) | 事件对象字段、Pod 资源限额快照 |
| [278_ops_billing_operations.sql](../backend/migrations/278_ops_billing_operations.sql) | 账务意图、复核队列、审计、观察缺口 |
| [279_ops_account_ledger.sql](../backend/migrations/279_ops_account_ledger.sql) | 账户基线及初始触发器 |
| [280_ops_account_projection_isolation.sql](../backend/migrations/280_ops_account_projection_isolation.sql) | 原行预期值、历史回填、替换账户触发器 |
| [281_invoice_documents.sql](../backend/migrations/281_invoice_documents.sql) | 联系方式、期望开票日期、PDF 表 |

- SQL 随二进制嵌入，应用启动时自动执行缺失的迁移；通常不需要手工运行 SQL。
- runner 按完整文件名排序并逐文件查询 `schema_migrations`，不是只看最大编号。因此两个不同名称的 271 不冲突；即使已经执行到 280，新增的 `271_invoice_applications.sql` 仍会补跑。
- 这 12 个文件都是普通事务迁移，每个文件分别提交；整批不是一个事务。后续文件失败，不会撤销前面已经提交的迁移。
- 多实例通过 PostgreSQL advisory lock 串行执行迁移；已执行文件按完整文件名和 SHA256 checksum 校验。不要修改、改名已应用的 SQL，也不要手工重复执行后再伪造迁移记录。
- 本轮没有提供自动回滚 SQL。回退应用版本不会自动撤销新增字段、触发器或历史数据调整。

依据：[启动迁移入口](../backend/internal/repository/ent.go)、[迁移执行器](../backend/internal/repository/migrations_runner.go)、[SQL 嵌入](../backend/migrations/migrations.go)。

## 部署影响

1. **从 0.4.3 升级：重点评估账户表迁移窗口。** 279 显式锁定 `users`、`user_subscriptions` 后读取基线；280 对两表加列并全量 UPDATE。加上旧告警事件回填、去重和普通索引创建，升级期间可能出现锁等待；实际耗时取决于行数、并发事务及数据库负载，不能仅凭 SQL 保证在线无阻塞。
2. **从 0.4.7 升级：只需要两份发票迁移。** 它们创建申请/PDF 表并插入设置，不会重新执行已经记录成功的监控迁移。若部署过发票中间提交，则按迁移记录补跑缺失文件即可。
3. **单实例和集群执行同一组数据库迁移。** 监控环境开关关闭也不会跳过表结构迁移；开关控制功能运行，迁移由是否已记录该文件决定。
4. **发票 PDF 使用数据库存储。** `invoice_documents.content` 为 `BYTEA`，单文件限制 10 MiB；同库多实例共享，不增加发票文件目录或共享卷，但会增加 PostgreSQL 数据及备份体积。
5. **本地演示 SQL 不属于生产升级。** `deploy/invoice-demo/seed.sql` 包含演示数据和 `CREATE EXTENSION pgcrypto`，脚本有演示数据库/角色校验；不要把它与上述 12 个生产迁移混合下发。测试 fixture SQL 也不属于上线清单。

## 部署后只读核对 SQL

以下仅查询迁移记录、结构和触发器，不执行建表、回填或数据修复。默认表位于 `public`；如果实际部署使用其他 schema，请替换条件。本文未连接生产数据库执行这些查询。

```sql
-- 本轮 12 个文件均应有迁移记录；0.4.7 升级主要关注两份 invoice 文件。
WITH expected(filename) AS (
    VALUES
        ('271_invoice_applications.sql'),
        ('271_ops_alert_min_requests_and_rule_state.sql'),
        ('272_ops_alert_resources_and_outbox.sql'),
        ('273_ops_billing_reconciliation.sql'),
        ('274_ops_kubernetes_events.sql'),
        ('275_ops_database_capacity.sql'),
        ('276_ops_alert_evaluation_revision.sql'),
        ('277_ops_kubernetes_resource_contract.sql'),
        ('278_ops_billing_operations.sql'),
        ('279_ops_account_ledger.sql'),
        ('280_ops_account_projection_isolation.sql'),
        ('281_invoice_documents.sql')
)
SELECT e.filename, m.applied_at,
       CASE WHEN m.filename IS NULL THEN 'missing' ELSE 'applied' END AS status
FROM expected e
LEFT JOIN public.schema_migrations m ON m.filename = e.filename
ORDER BY e.filename;

-- 账户表新增字段的实际类型、可空性和默认值。
SELECT table_name, column_name, data_type,
       numeric_precision, numeric_scale, is_nullable, column_default
FROM information_schema.columns
WHERE table_schema = 'public'
  AND table_name IN ('users', 'user_subscriptions')
  AND left(column_name, 4) = 'ops_'
ORDER BY table_name, ordinal_position;

-- 两个触发器应为 BEFORE，并调用 ops_capture_account_projection()。
SELECT c.relname AS table_name, t.tgname AS trigger_name,
       t.tgenabled, pg_get_triggerdef(t.oid) AS definition
FROM pg_trigger t
JOIN pg_class c ON c.oid = t.tgrelid
JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE n.nspname = 'public'
  AND NOT t.tgisinternal
  AND t.tgname IN ('ops_account_ledger_user', 'ops_account_ledger_subscription')
ORDER BY c.relname;

-- 发票表是否存在，以及业务开关的当前值。
SELECT to_regclass('public.invoice_applications') AS applications_table,
       to_regclass('public.invoice_documents') AS documents_table;
SELECT key, value FROM public.settings WHERE key = 'invoice_enabled';
```
