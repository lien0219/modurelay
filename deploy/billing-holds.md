# 严格余额预留：拒绝、核对与历史恢复

适用于 PostgreSQL 持久化预留（迁移 310）。预留不是扣款。`users.balance` 是账面余额，余额准入用账面余额减 `billing_balance_reservation_totals.reserved_usd`。Redis 模式、订阅、Key 配额和异步视频结算仍按原有规则执行。本文不授权生产变更。

## 新请求

- HTTP 转发在可能产生费用的调用之前标记，不再因为进入一个会先校验参数、转换协议或构建请求的函数就视为已发出。仅在**所有尝试**均确定未发送或明确未计费时归还预留。交给计费任务、已绑定异步视频、结果未知以及提交未确认时，普通请求结束、客户端断开、进程重启和 TTL 都不能解除保护。WS、实时连接、插件和多轮视频桥保持保守边界。
- Anthropic Messages（含原样透传及从 Responses、Chat Completions 转换的调用）逐次记录 HTTP 尝试。默认不信任任何第三方渠道的拒绝响应。普通 503、502/524、499、超时、断流、仅有错误文案、伪造的网关错误、先失败后重试的最后一次状态都不足以证明未计费。
- **默认无需配置任何可信账号。** 本地未发出的请求、正常扣费、幂等结算和已持久化的非计费凭证恢复不依赖名单。只有供应商和中间转发链明确保证过载拒绝发生在生成前且绝不计费，才配置下列任一选项。两者是并集，默认均为空。不根据模型名称、最后状态或历史成功率自动扩大信任范围。

```yaml
billing:
  inflight_reservation:
    # 同一供应商多个账号共用一个已核实的完整 HTTPS 端点；不是域名后缀或 base URL。
    trusted_anthropic_overload_endpoints: [] # 示例： ["https://relay.example.invalid/v1/messages"]
    # 仅在不同账号合同不同、端点无法区分时使用上游账号 ID，不能填用户/分组/Key ID。
    trusted_anthropic_overload_account_ids: []
```

- 端点按发送地址精确匹配；仅允许现有传输层的 `?beta=true` 等价于无参数。其他查询串、代理路由参数、重定向、通配符不作为端点证据。若同一地址下不同账号有不同计费约定，**不要使用端点规则**。切换供应商前先撤销信任并排空旧实例，确保各副本一致。这两项只影响新请求，不会补认旧预留。
- 即使在列表内，也须为非重定向的原始 503/529、`application/json`、有 `Request-Id` 或 `X-Request-Id`，完整读到 EOF，正文不超过 8 KiB，严格匹配 `type=error` 和 `error.type=overloaded_error`、非空 message，可选同 ID 的 request_id。带 usage、输出、扩展字段、截断或混有其他不确定尝试的请求都不会据此自动释放。成功/部分使用量仍走原来的账务事务。一次拒绝不代表本请求已释放。
### 准入错误

| 余额网关检查 | HTTP | Responses 错误码 / Messages 错误类型 |
|---|---:|---|
| 账面余额不足、低于最低余额或本次估价本身无法覆盖 | 403 | `billing_error` / `insufficient balance`（保留原行为） |
| 本次金额单独可覆盖，被其他在途预留挤占 | 403 | `balance_reserved` |
| 启用 `fail_closed_on_unpriced` 且无法定价 | 503 | `billing_price_unavailable` |

API Key 鉴权先行拒绝时保留原错误码；Gemini 保留数字 code 并区分 message，WebSocket 保留协议关闭码和简短原因。未启用严格估价时保留原放行策略。主库单笔/合批在同一钱包快照内判断原因；不基于后台显示数值猜测。Ops 把预留占用归类为余额限制，不将其算作上游故障。

## 自动核对与恢复（迁移 316、318–322）

正式发布请按正常流程顺序执行迁移至 **322**，包含 315–317 和 `320_hold_history_indexes_notx.sql`（并发建索引，不能包在普通事务中）。318 增加两个写入函数、领取次数和审计快照；319 增加巡检、对账和存档表。321 增加冲突隔离和凭证关联信息，更新恢复函数并保留旧写入签名。新服务使用四参数凭证写入函数，不能跳过 321。322 在同一事务中建立已释放尝试索引、迟到账单记录及匹配触发器。升级时会读取既有已释放凭证、归档和人工审批记录来建立关联；在历史量大的环境先用副本测迁移耗时与锁等待，选择低峰窗口，确认写入角色具备关联表和触发器所需权限。部署所有网关、消费者、后台及前端；混部期间不要人工释放或做归档。旧页面/旧命令没有单笔快照，需要刷新页面或用新工具重新出报告。先在预发布环境测试备份恢复、表权限、函数调用和双人复核，再分批上线。发布不补造旧凭证、不批量解冻。

- 严格模式仅对确定未发送、或全部尝试均已获可信未计费拒绝的终态保存凭证。先同步提交 `modurelay_record_hold_proofs`，再由独立语句 `modurelay_apply_hold_proofs` 释放。两次提交不可合并；正常付费结算不走这两个函数。即时和后台路径都先获取钱包锁与预留行锁，再核对账本覆盖、余额投影、全钱包汇总与明细、预留身份、时间、金额和任务关联。账本或汇总不符则拒绝处理，不调账。
- 可重试的锁、连接、事务冲突等首次写入失败，最多尝试 3 次，每次最多 500 ms，受请求清理总预算限制。相同决定可幂等重放；凭证冲突不重试。仍无法落库的已知决定交给进程内有界队列（256 组，每 5 秒最多处理 32 组，单轮 2 秒，每组最多 6 轮）。队列满或耗尽会告警。**进程在持久化前崩溃，内存决定可能丢失**，不能用巡检结果自动补造凭证。
- 主库已落库的凭证在启动时及每 30 秒领取，`SKIP LOCKED` 每组至多 64 笔，积压时每轮最多 8 组，单钱包限 1 秒、整轮限 5 秒。租约从 2 分钟起，反复领取时退避至最多 16 分钟。已消失的预留仅记录 `absent`，不重复减少汇总。被阻塞的在途预留继续受保护。
- 真实容量需要在目标硬件压测：重点观察请求 p95/p99、数据库连接等待、锁冲突、WAL 写入、计费队列和下方巡检指标。普通成功结算不求和；非计费归还需要核对该用户明细，尤其关注热钱包和供应商大面积故障。若出现账本不一致、可用余额异常或积压持续增长，停止扩大灰度并排空流量，保留迁移、审计与原始凭证。不要清 Redis 或按年龄删预留。

### 同一钱包的并发异常释放

每次先独立完成凭证持久化。首个请求直接核对，不等待合批定时器。同一仓库实例、同一钱包在核对期间到达的请求最多合并到下一组 128 笔，按预留 ID 去重；不同钱包不会共享结果。每组仍在主库钱包锁下精确求和一次，逐笔重新判断计费证据，混合结果按各自提交回执返回。取消、超限、锁竞争或提交结果未知，不凭内存结果认定已释放；主库未完成凭证仍由扫描任务接管。无并发时仍做完整校验，**不会把缓存余额当作真值**。正常付费结算不经此队列。

本地基准可在独立 PostgreSQL 上运行 `go test -tags=unit ./internal/repository -run '^$' -bench '^BenchmarkHoldHotWalletReleasePostgres$' -benchtime=3x -count=3`。比较 60,000 笔已有预留、同样 32 笔已落库凭证，逐笔与合批的数据库释放阶段。实际合批大小取决于并发，不能把该结果当作端到端延迟、生产吞吐量或单请求提速比。

### 冲突隔离（321）

- 新凭证在同一提交中保存本地 API Key 数字 ID、客户端请求 ID 及所有获确认的上游账号与请求 ID，不存密钥或原始请求。旧版 `all_rejected` 凭证没有关联字段时尝试读取同用户同网关请求的 Ops 记录；无法核对尝试、多个错误记录或关联冲突时隔离，而不是假定未消费。
- 即时归还、补偿和定时恢复走同一个数据库函数。每次决定前在钱包和记录锁下按最新已提交快照核对 `client:`、`local:`、网关原始 ID、全部上游请求编号、本地使用记录（含 0 费用）、当前与归档去重表、计费意图。供应商回执按“账号 + 上游请求 ID”匹配；存在已计费、冲突或只覆盖部分尝试的回执均不自动释放。导入事务和归还通过供应商凭证表锁协调，导入占锁时快速退出，等待后台下一轮。逻辑仅能检查判定时已可见的证据，不能预知日后更正的账单；切勿把不可靠渠道加入可信名单。
- 隔离时原预留及其汇总不动，写入 `conflict_reason`、`conflict_at`，不标记完成、不归档、不重复领取。即便原始日志过期、再次提交同一凭证或其他实例接手，也不能自动解除隔离。同一钱包内没有冲突的独立凭证仍可完成。已隔离笔数和金额按仍有活动预留的冲突记录统计，和待重试队列分开；不是再次扣费。
- 进入**用户管理 → 异常预留 → 优先核对**或该用户的**预留明细**查看原因。核实原始供应商凭证、账单、扣款流水、去重与异步任务，按独立账务复核流程处置；没有新增强制解冻入口。不要删凭证、清除隔离标记、改动时间或盲目补扣。下列只读查询列出仍占用余额的隔离记录：

```sql
SELECT p.user_id,p.reservation_id,p.gateway_request_id,p.amount_usd,p.proof_kind,p.conflict_at,p.conflict_reason
FROM billing_balance_release_proofs p JOIN billing_balance_reservations h USING (user_id,reservation_id)
WHERE p.conflict_at IS NOT NULL AND p.completed_at IS NULL ORDER BY p.conflict_at LIMIT 100;
```

### 独立巡检与告警

严格模式各实例启动及每分钟采样，跨实例由 `billing_hold_patrol` 单行锁共享结果（55 秒复用窗口，查询最长 3 秒）。不依赖恢复队列、不读取请求正文、不写资金数据。即使首次写凭证彻底失败也能发现存量；仍在计费任务或异步流程中的不归为无凭证。后台仅展示 3 分钟内的样本并标明时间，可能与实时页略有差异。超过 10 分钟且无凭证/任务、可用余额非正的钱包提前提示；普通无凭证记录按 2 小时阈值告警，均不代表可释放。

**提前预警**不调整准入金额，不自动释放，不在正常准入时额外查库：

- 以同一用户超过 2 分钟、未关联待结算或异步任务且无释放凭证的预留和隔离预留，除以该用户正的账面余额。占比 `[50%,80%)` 持续 2 分钟提示，`≥80%` 持续 1 分钟高优先级提示。时间从采样达到条件算起，抓取、规则评估和通知另有延迟。长流式请求也可能触发预警，核实后再处理。后台显示最多 5 个优先核对用户，隔离优先；常规列表仍限超过 2 小时的预留。
- 同一用户在 60 秒内连续出现 3 次 `balance_reserved` 时快速核对，成功或其他已完成的判定打断计数，估算调整不计。严格模式实例每 5 秒将同钱包最近一次重置时间和至多 3 个拒绝时间合并到共享 Redis；节点须使用同一 Redis 命名空间且时钟同步。每个 `billing:hold-pressure:{uid}` 键独立、65 秒到期，不修改余额、预留键或准入结果。单轮最多 4096 个钱包，每个管道最多 128 个键，正常请求没有同步 Redis 往返。每个窗口只由领取告警的实例批查主库（最多 128 人）；账面余额为正但可用额非正才记 `billing.hold_denial_streak_depleted`。
- 这是有界、异步的提前预警，不是交易序列。Redis 不可用时降级到本机计数；时钟偏差、延迟到达的重置、传输失败或进程重启可能导致误报或漏报。`pressure_dropped_total` 跟踪丢弃和合并异常；保留共享主库巡检兜底。

`/metrics/instance` 的 `modurelay_billing_holds_` 前缀：

- 主库共享快照 `aged`、`aged_usd`、`oldest_seconds`、`missing_proof`、`missing_usd`、`blocked_users`、`late_charges_24h`、`conflicts`、`conflict_usd`、`elevated_users`、`critical_users`、`pending`、`repeated`（至少领取 3 次，不含隔离）、`oldest_pending_seconds`、`sample_timestamp_seconds`。多实例取 `max by (cluster)`，不要重复相加；样本过期或缺失不等于零。
- 进程累计 `denial_streaks_total`、`depleted_streaks_total`、`pressure_dropped_total`、`patrol_errors_total`、`proof_retries_total`、`proof_exhausted_total` 先按实例计算 `increase` 再聚合。原有 `modurelay_billing_inflight_reservation_pending_review_total`、`rejection_releases_total`、`release_errors_total` 也不是当前库存。
- 日志：`billing.hold_patrol_review_required`、`billing.hold_proof_retry_exhausted`、`billing.hold_recovery_failed`、`billing.hold_patrol_failed`。使用 [Prometheus 规则](prometheus.monitoring.rules.yml) 时须重新加载规则，并单独验证抓取及 Alertmanager 接收端。`promtool test rules monitoring/hold-recovery.test.yml` 可在 `deploy` 下验证规则。

## 管理后台

- **用户管理 → 余额数字 / 充值记录** 或 **使用记录 → 用户邮箱**：固定展示账面、预留、可用三项。主库用同一快照，Redis 使用账面与未过期的临时预留估算可用余额；未启用预留时显示 0，查询失败用 `—` 而不是 0。Redis 仅查单用户，4096 条以上或键值不一致时显示不可用，不清理缓存。明细中的 Redis 到期时间不是创建时间。
- **用户管理 → 异常预留 → 选择用户**：超过 2 小时的持久预留按金额分页；下钻查看同一用户的明细和上游尝试。与用户余额窗口内的“预留明细”共用组件。历史主库记录在非严格模式也可以从异常列表只读检查，不开放跨模式释放。使用记录、发票页的弹窗只读。
- 仅完整管理员浏览器会话可查看核对详情。人工释放仅支持主库严格模式、非本人钱包、两小时前且归类为 `local_review` 或 `upstream_review` 的单笔；须在各实例排空用户流量、核实每次尝试，录入可追溯的独立凭证编号并通过 TOTP 二次验证。服务器再查近期预留和结算任务并加钱包锁，不会代替运维暂停流量或自动证明外部凭证。操作人由登录身份取得，审计与归还同事务。失败或超时先核对审计，禁止盲重试。禁止依据时长或错误码一键解冻。旧记录可按以下流程逐笔处理，或使用双人复核批次。

异常列表、单人明细及批量扫描共享每个后台实例的查询预算（最多 2 个同时运行，每秒窗口最多 8 次），忙时返回 429 和 `Retry-After: 1`。这不限制用户网关、已保存的回执查询或资金操作。诊断按页选择请求，只对页内钱包计算完整汇总，并将非目标请求合并到一个统计桶，不截断跨页重复检查。

## 批量核对历史预留（迁移 317–322）

**发布不是解冻。** 315 增加单笔审计，316 恢复有终态凭证的预留，317 只增加批次记录与逐笔审计的关联。三者都不补造旧凭证、不补扣、不改账面余额。无论是否配置可信端点，历史 499/502/503、无用量、无结算任务、Redis 空键都不能作为未消费证明。

1. 发布前备份并验证可恢复。用正常发布流程应用迁移，确认**所有**生产、消费、后台实例已升级且配置一致后，再开展人工恢复。旧版入队不会和复核协调行锁，混部时不要操作。所有完整管理员均可从“异常预留”进入“批量核对”，即使没有异常预留也可查看“批次与回执”。Redis、未启用预留或简易模式下只读扫描主库历史记录，不开放提交复核或释放。仅严格主库模式允许写入，单管理员站点仍可使用原有单笔流程。
2. **用户管理 → 异常预留 → 批量核对 → 扫描预留**。仅完整管理员 JWT 浏览器会话可用。扫描只读，按用户和预留 ID 游标分页，固定 2 小时截止时间，分组金额和分类仅代表本页，不是全站合计；每页为独立快照。扫描中发生变化请重新扫描。历史窗口有空缺、汇总与明细不一致、关联非唯一、上游重试缺失、已有账务/结算/异步记录等均不能选中。钱包有近期预留、待结算或隔离任务，或该笔已有恢复记录，也不能选中。
3. **按用户暂停并排空**：在所有实例停止目标钱包新准入，等待 SSE、WS、重试、计费写入和异步队列全部排空。已有近期预留等保护条件时等待查明，不能修改时间或删记录绕过。钱包锁只协调数据库，不能证明上游未曾生成或计费。
4. **提交人**逐条核实本地未发出证明，或供应商对**所有**尝试的未计费证明。仅在核实的行输入独立、全局唯一的审批凭证编号；留空即跳过。编号是外部审批记录索引，不是自动向供应商验真的结果，不能填密钥。每批限同一页 100 笔、20 个用户。确认后通过 TOTP 提交复核，系统在主库重读并保存 30 分钟有效的预览，此时不改变任何预留。过期的是预览，不是资金保护。
5. **另一名管理员**进入 **批次与回执**，按批次 ID 打开预览。核实凭证、请求、每次上游尝试、人数、笔数、总额和逐人可用余额变化。确认已排空并通过 TOTP 后整批执行。提交人和复核人均不得涉及自己的钱包。执行按用户 ID 排序加钱包锁、锁定用户及预留行，再查主库并比对快照。结算入队会持有对应行的共享键锁；竞争、变更、凭证冲突、部分审计失败或金额校验失败都会阻止整批提交，不跳过异常行。
6. **回执和断线**：先在“批次与回执”重新打开原批次。`applied_at` 非空才是已执行，复核人、时间和逐笔凭证可追溯；`billing_balance_review_audit.batch_id` 关联该批次，每笔 `reserved_before` 都是对应钱包批前的预留总额。同一执行人用同一批次 ID 和摘要重试只返回原回执，不重复释放。结果不确定时禁止新建替代批次或改用单笔重复操作；核实主库与审计后再决定。若同一钱包需分批，须在前批执行后重新扫描，旧快照已失效。恢复流量前核对账面余额未变、预留汇总等于明细之和、减少值等于回执金额，待查记录仍在。保留历史缺口。

## 发布前回归检查

在独立 PostgreSQL、Redis 上设置 `MODURELAY_MONITORING_TEST_DSN` 和 `MODURELAY_ADAPTIVE_TEST_REDIS_ADDR`，不要指向业务数据库。CI 的真实库步骤额外运行 `go test -tags=unit ./internal/repository -count=1 -v -run '^Test(Hold.*Postgres|ReviewedBalanceReleasePostgres|LiveRedisHoldSnapshot|LiveRedisHoldPressure)$'`，拒绝跳过及关键用例缺失。测试包含冲突、立即与延迟归还、并发导入、单笔、批量、预警、归档、真实 Redis 读取，另用 `promtool` 校验告警与原计费监控用例。

## 只读核对（先做）

使用可信运维环境。工具不读取应用启动配置、不自动迁移、不加载网关、不调用上游；从安全渠道向进程注入 `MODURELAY_HOLD_REVIEW_DSN`，不要把连接串、凭据或完整请求内容发到工单。使用主库只读账号检查，确认连到预期实例、库与 schema。读报告需要现有业务表以及迁移 280、310、311，**不要求先应用迁移 315**。升级前仅提供诊断；`upgrade_required` 不产生可提交的快照。构建时使用与目标系统匹配的 Go 环境，命令不假设生产镜像内已带工具。

```sh
cd backend
go build -o balance-holds ./cmd/balance-holds
./balance-holds -user-id 138 -before '2026-12-24T19:00:00+08:00'
```

截止时间为示例，按事故时间设置 RFC3339 过去时间。单次只查一个用户，超过 1000 笔会报错，需缩小截止范围；空数组不证明历史无异常。逐笔核对 `reservation_id`、精确金额、网关请求、错误编号、每次上游尝试、`client:` / `local:` 计费键、实际账单和供应商凭证。不要只看最后一个状态码。只读报告不能替代供应商对账或操作者授权。

| disposition | 处理 |
| --- | --- |
| `local_review` | 本地 400 候选。独立核实完整请求链中没有任何一次可计费外发，不能只凭缺失上游状态。 |
| `upstream_review` | 核对所有尝试（含同账号重试、跨账号、代理内部重试）的供应商未计费凭证。不能只凭 503 或日志里没有 usage。 |
| `settlement_job` / `quarantined` / `deferred` | 按结算队列或异步任务核对；不可人工释放。 |
| `recovery_conflict` | 自动归还已隔离。核对 `conflict_reason`，不允许通过单笔或批量手动释放。 |
| `billing_evidence` | 已命中用量、当前或归档去重键、计费意图之一。交由账务对账流程处理，工具不会补扣或释放。 |
| `ledger_review` / `inconsistent_total` | 账本覆盖有缺口、余额投影异常或总额不符。先停下复核，不自动修余额或校准汇总。 |
| `ambiguous_request` / `incomplete_history` / `unsupported` | 证据不全、重复、尝试被截断或端点不支持。保留原状态。 |

### 找出需要向哪些上游核对

在已有生产库可先执行以下只读查询，不需要安装新工具或迁移。它把同一请求内的多个账号和重试分别列出，不重复加总预留金额。空白的账号或上游请求 ID 意味着还需要查原始日志，不能作为未消费证明。此处同样不根据最后一次失败猜测所有尝试的结果。

```sql
SELECT h.gateway_request_id, h.amount_usd, e.id AS error_id, e.model,
       e.status_code, a.ord AS attempt,
       a.v->>'account_id' AS upstream_account_id,
       a.v->>'upstream_request_id' AS upstream_request_id,
       a.v->>'upstream_status_code' AS upstream_status,
       a.v->>'dropped_earlier_attempts' AS dropped_earlier_attempts
FROM billing_balance_reservations h
JOIN ops_error_logs e ON e.user_id=h.user_id AND e.request_id=h.gateway_request_id
LEFT JOIN LATERAL jsonb_array_elements(
  CASE WHEN jsonb_typeof(e.upstream_errors)='array' THEN e.upstream_errors ELSE '[]'::jsonb END
) WITH ORDINALITY AS a(v,ord) ON true
WHERE h.user_id=138 AND h.created_at<'2026-12-24T19:00:00+08:00'
ORDER BY h.amount_usd DESC,h.reservation_id,e.id,a.ord;
```

## 供应商逐请求对账（可选，非解冻入口）

现有余额探测只提供账号或令牌汇总，不能认定单次未计费。将供应商**已验证**的逐请求账单/未计费回执转换为 UTF-8 CSV，每个文件对应一个已核实的上游账号；只允许明确的 `billed`、`unbilled`，每次尝试使用独立且可追溯的行级编号。禁止将空记录、0 元、HTTP 状态或缺失的账单转换成 `unbilled`。表头严格如下（数据仅为格式示意）：

```csv
upstream_request_id,verdict,evidence_ref
request-example-1,billed,invoice-example-line-1
request-example-2,unbilled,confirmation-example-line-2
```

在 `backend` 下构建 `go build -o hold-operations ./cmd/hold-operations`。不自动安装或调用供应商 API。可由账单交付流程或定时作业触发下列步骤。先确认来源、上游账号映射及记录范围，分开使用最小权限的导入、只读及归档角色，从安全渠道注入 `MODURELAY_HOLD_OPERATIONS_DSN`。

```sh
# 仅校验输入，不连接数据库；每份最多 4 MiB / 10,000 条
./hold-operations -operation statement -account-id "$ACCOUNT_ID" < "$VERIFIED_CSV"
# 独立确认后才导入；相同行重复导入不新增，冲突保留，禁止用新结果覆盖旧账单
./hold-operations -operation statement -account-id "$ACCOUNT_ID" -apply < "$VERIFIED_CSV"
# 全站只读核对：存量预留 + 已释放后匹配的计费记录，使用同一快照，30 秒总预算
./hold-operations -operation reconcile
# 只导出已释放的迟到账单（跳过存量扫描）
./hold-operations -operation late
```

只读报告按行输出 JSON，须命令成功退出且最终 `summary` 存在方可作为完整报告。妥善保管含请求 ID 的报告；大库超时不要使用残缺报告，可在后台分页检查。导入后在管理员单笔和批量页面自动按上游账号 ID 与上游请求 ID 匹配所有尝试。`provider_billed`、`provider_partial`、`provider_conflict` 阻止人工释放；`provider_unbilled` 仅是全部已记录尝试命中未计费回执，仍需检查完整链路及独立审批。`no_match` 不说明免费，沿用原有人工举证门槛。不覆写已结算账单，不能代替供应商验真。禁止自动生成审批凭证或将输出直接管道给释放命令。

### 已释放后才收到供应商计费记录

1. **管理员 → 用户管理 → 异常预留 → 批量核对 → 迟到账单**。仅完整管理员可看；无在途预留也能查。严格模式最近 24 小时有匹配时，巡检摘要提供快捷入口。列表展示原预留金额、释放方式、发现时间和匹配的供应商编号。**原预留金额不是供应商费用或应扣金额**。
2. 322 在自动释放或单笔/批量审核事务中，按上游账号与请求编号登记可验证的尝试关联。记录独立于热表，归档后仍可核对。历史数据优先用持久化尝试或原批次，仅在缺失时尝试精确、唯一的 Ops 关联；无可靠编号、已过期且无原始证据、本地未发出及 `absent` 均不猜测匹配。不会重建缺失费用，也不把用户名、模型或网关 ID 当作上游凭证。
3. 导入 `billed` 会在同事务按账号和请求 ID 匹配并产生只读差异记录。相同账单重复导入不刷新时间；同一预留的多条新凭证只记一笔，完整保留各尝试供复核。历史报告的 `type=late_charge` 和 `summary.late_charges` 与活动预留的 `type=hold`、`summary.total` 分开统计。`late` 子命令仅含前者及汇总。24 小时窗口只影响巡检和告警，不移除历史明细。
4. 复核原始账单及供应商账号归属、上游请求号是否复用、最终消费、平台既有扣费与历史释放审计，再按独立财务流程处理。命中只表示需要复核，**不自动补扣、不重新冻结、不改旧回执、不发起新消费**。新告警 `ModuRelayHoldLateProviderCharge` 需在监控端重新加载。未导入的供应商账单不在覆盖范围内。

## 分批归档（可选，默认不写）

仅归档有终态、无活动预留且无结算任务的自动凭证，以及历史人工审计的完整副本。截止时间必须至少早于当前时间 90 天；每次每类最多 500 笔。低峰期先验证备份和可恢复性，指定确认过的 RFC3339 截止时间。以预览核实数量和目标库；`-apply` 后核对结果，不循环盲跑。

```sh
./hold-operations -operation archive -before "$ARCHIVE_CUTOFF"
./hold-operations -operation archive -before "$ARCHIVE_CUTOFF" -apply
```

自动凭证在事务中从热表移动到 `billing_hold_proof_archive`，人工回执复制到 `billing_hold_review_archive`，核实条数后一起提交。原始人工审计和批次在线保留，保障凭证唯一性与回执查询。归档不能替代备份，不会直接减少整个数据库的文件大小，不删除账单、活跃任务、未确认预留或账本缺口。

## 有独立授权和确证后，才允许单笔操作

1. 确认迁移已通过正常发布流程执行至 322。315 只增加人工恢复审计表，没有数据修正。先备份并确认可恢复。对目标用户在**所有实例**停止新准入，排空 SSE、WS、异步任务、计费写入、重试和队列。无法确认排空时禁止执行。钱包锁不能取代排空。
2. 对同一笔重新读取报告，使用至少 2 小时前的 `-before` 和报告内的 `review_snapshot`。单笔及批量共用快照校验；任一重试、供应商凭证、余额、预留总额或账务关联改变时必须重新核实，不复用旧确认。独立核实没有产生消费，并把不可变审批记录保存到受控系统。`-evidence-ref` 为该笔唯一凭证编号，`-reviewer` 为核对人标识，均限 3–128 位字母、数字及 `_.:-`（首位字母或数字）。工具核对本地证据和输入，**不会访问或验证外部审批系统**。审批记录必须覆盖全部尝试。使用独立的受控主库写入权限。
3. 仅对 `local_review` + `confirmed_not_sent` 或 `upstream_review` + `provider_confirmed_unbilled` 匹配的单笔使用以下模板，逐项替换，不要循环执行。不要将生产凭据作为参数传递。

```sh
./balance-holds -user-id "$USER_ID" -before "$CUTOFF" \
  -reservation-id "$HOLD_ID" -gateway-request-id "$GATEWAY_ID" \
  -amount-usd "$EXACT_AMOUNT" -error-id "$ERROR_ID" -snapshot "$REVIEW_SNAPSHOT" \
  -reviewer "$REVIEWER" -evidence-kind "$PROOF_KIND" -evidence-ref "$APPROVAL_ID" \
  -confirm-drained -apply
```

4. 事务复用钱包锁，重读并校验单笔、账本与汇总，审计和原子归还同事务提交。不会写 `users.balance`、重放扣费、删除账单、修订历史缺口或释放其他预留。离线工具不支持批量执行。提交错误或断线时不能盲目重试，先用下列只读查询核对审计以及最新报告。验证余额未变化、预留减少值等于该笔金额；没有确切结论时保持暂停。

```sql
SELECT user_id, reservation_id, amount_usd, reserved_before, evidence_kind,
       evidence_ref, reviewer, db_actor, created_at
FROM billing_balance_review_audit
WHERE user_id = 138 ORDER BY created_at DESC LIMIT 20;
```
