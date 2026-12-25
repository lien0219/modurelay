# 余额准入：资金保护切换与 40 万／6 万验收

**目标**：分别验证全站 400,000+ 条真实在途请求、单个用户 60,000+ 条真实在途请求；再验证热点用户与普通用户同时运行。这里的并发是已进入网关且未结束的请求数，不是总请求数、QPS 或设置的虚拟用户数。本文不是容量承诺。站点展示并发可叠加配置基数，不可用作真实请求的验收证据。

## 实际保护范围

异常请求释放边界、可选上游拒绝凭证、历史只读核对、单笔恢复、单管理员批量确认及平台承担自主释放、独立巡检、冲突隔离、跨实例占用预警、同钱包并发归还、供应商迟到账单核对和凭证归档（迁移至 325）见 [严格余额预留操作说明](../billing-holds.md)。

- 客户端取消或超时不计入共享计费熔断器失败。真正的依赖错误（如调用方仍存活时主库内部超时）仍计入；旧代探针的迟到结果不能改写新代状态。余额展示缓存失效确认不阻塞读取主库的余额准入。
- **严格余额准入**以 PostgreSQL 主库为准。迁移 `310_billing_balance_reservations.sql` 在短事务内按用户核对余额与在途总额并登记明细，不扫描同用户全部预留。金额采用 `10^-8 USD` 进位。Redis 清空、切换或键过期不会使这批预留消失；不逐请求续期，也不持有贯穿 SSE 的数据库连接。单实例对同一用户最多允许一个预留写操作同时进行；无自适应读分路时，预检也占用同一用户通道。共用主池时实例 SQL 槽位总量为 `min(32, max(1, 主库业务池连接上限/4))`；启用独立准入池时使用该池上限，业务池扣除独立准入和结算连接。数据库侧同一用户的创建/变更也互斥。不同用户遇到实例容量瞬时满载时可在内存等待最多 100 ms，等待人数最多为 SQL 槽位的 4 倍（不超过 128）。等待不占数据库连接，未走合批通道的同用户重复写准入立即拒绝。等待超时、队列满或钱包锁持续争用仍返回可退避的 `429`，不冒充依赖故障。
- 未进入可能计费的转发路径可以释放；一旦进入，普通 handler 返回、队列任务退出、超时、重启、Redis TTL、HTTP 200 或零价兜底都不是释放凭证。正价余额扣费或相同指纹的去重凭证，可与释放在同一个事务提交。未确认部分保留并等待核对，不自动重放扣费。普通 OpenAI WebSocket 按轮预留；Gemini 缓存创建可原子换成已知金额；已绑定的异步视频任务通过用户、Key、任务 ID 与结算匹配。
- 这保护的是**支持路径的费用估算**，不把余额冻结或扣减，也不承诺实际费用不会超过估算。其他扣款入口、订阅额度、Key/平台限额不全部参与同一资金预留协议。无法定价、异步队列在进程崩溃后缺少原始费用、视频关联未确认等情况，仍须按证据核对。310 的持久预留本身不是结算队列；311 灰度只覆盖下文指定路径。Redis 仍用于并发槽、鉴权/调度缓存等；Redis 故障期不保证所有端点仍可服务。
- `enforce_balance_limit_on_first_reservation: true` 开启主库严格保护；上阶段 `aggregate_counter_enabled: true` 也选择同一保护，以免留在 Redis-only 模式。新部署仅设前者即可。两个开关均关闭时沿用原 Redis 提示，**不具备抵抗预留静默丢失的保证**。`fail_closed_on_balance_reservation_error` 只能让旧模式显式存储错误拒绝，不能识别丢失后看似正常的空数据。

## 钱包锁：减短释放预留的持锁段（迁移 314）

- 归还已确认预留时，在 PostgreSQL 内一次调用完成拿锁、定位预留和更新汇总。正常文本预留释放少一次网关与主库往返；带延期任务关联的路径不再单独往返查 ID。拿锁后用独立 SQL 读最新快照，仍使用原钱包锁和同步提交。扣费、去重、用量日志、任务出队和归还预留的原事务边界不变；未确认预留不能释放。
- 仅增加数据库函数，无新环境变量、表或索引。发布时让 `314_billing_balance_release_wallet_round_trip.sql` 先随正常启动迁移执行；旧网关仍可使用原有 SQL，不需删除函数来回退应用版本。
- `/metrics/instance` 的 `modurelay_billing_inflight_admission_phase_duration_seconds{phase="pg_release"}` 记录一次释放数据库调用的时延（包括等锁及 SQL，不含外层提交），不等同于纯持锁时长。验证时按实例对照 `pg_wallet_lock`、钱包锁拒绝/重试、资格和领槽排队拒绝及逐笔对账。此项不扩大网关队列，不能用来承诺单实例 500 瞬发通过。

## 持久结算灰度（迁移 311）

- 增量只覆盖 **`/v1/responses`、`/v1/chat/completions` 的已定价正价文本余额请求**。需已持有 310 的主库预留。订阅、Key 金额配额/限额、配置了金额配额的上游账号、用户平台限额、平台限额状态未知，以及 WS / 图片 / 视频等未覆盖路径沿用各自已有计费逻辑；不能用试点结果给它们背书。试点期间不对同一资金范围在线切换计费策略或费率配置，不将同一个租户分到不同计费模式。
- 可信用量经原路径定价后，网关等待批量写入 PostgreSQL 得到确认，不把已定价的任务交给可能随进程丢失的 usage worker 闭包。事件记录原计费键/指纹、预留 ID、冻结后的金额和用量投影；不保存鉴权对象、上游凭据、请求或响应正文。批写入与消费均有上限；消费按用户互斥，跨用户可并行。确认扣费、去重、用量日志、释放预留和移出任务同事务提交。其他实例接管时读取原凭证，不重算价格、不重放已确认的扣款。
- **SSE 完成确认**：已进入持久计费且持有严格余额预留的文本 SSE，输出增量照常发送，成功终帧（Responses 完成事件、Chat 的 `finish_reason` / `[DONE]`）等主库确认收录或受支持的既有正价扣费确认后再发送。未确认时不发送成功终帧，已开流用 `billing_settlement_unconfirmed` 报告错误；这时 HTTP 状态可能早已是 200，应同时观察 SSE 失败。已确认收录表示有可恢复的结算任务，不表示后台扣费已完成。其他非流式及未纳入的流不因此取得同一保证。
- **切主时短暂重连**：发布端只有收到仓库明确标记的「瞬时故障且尚未执行 COMMIT」才在原发布通道内重试同一已定价批次，合计预算 3 秒，原请求持久收录等待最多 4 秒。不能仅凭连接错误猜测提交结果，不重试不明的 COMMIT、不重放上游或扣款、不关闭同步提交。监控 `append_retry_total`、`append_retry_recovered_items_total` 与最终 `capture_errors_total`。
- **不是所有终态都能自动恢复**：上游可能已执行，但没有可信用量，或者网关在 PostgreSQL 确认收录前被强杀，都会保留 310 的预留；没有任何扣款或释放推断。费用不符、历史用量冲突等进入人工核对，保留预留及原记录。通知和余额展示缓存是提交后的投影，不作为账务依据，也不作为可回放的扣款动作。
- **接入边界**：`max_in_flight` 和 `max_in_flight_per_user` 是每实例的灰度请求/待写槽上限，不是全站额度。`max_pending_age_seconds` 是同一用户积压阈值，超过后该用户的新严格预留返回 `429`，其他用户不因这条记录被全局拒绝。持久写入状态不可用、健康样本过旧时拒绝新灰度请求；优先检查主库与消费延迟。灰度 worker 和主库池都应按全部实例的总连接预算核算，具体拆分见迁移 312。
- 先在隔离环境运行迁移 310/311，再给**隔离试点租户**开启 `billing.durable_usage_settlement.enabled`；同时开启严格余额与 `fail_closed_on_unpriced`。若停用新记录，把所有对应实例的 `enabled` 关掉，仍用新版本并启用 `drain_only` 来处理已确认事件，直到待结事件排空。两者不能同时为 `true`。未知预留和人工核对项不能靠降版本或清表“处理”。已发送到上游但未确认入库的窗口仍要靠留存凭证和对账。

新增指标 `modurelay_billing_usage_journal_*`：应关注 `accepted_total`、`settled_total`、`capture_errors_total`、`worker_errors_total`、`quarantined_total` 和 `oldest_pending_seconds`；后者在每个实例读到的是同一个主库队列的共享采样，**不相加**，健康采样失败不报假零。短期排障用受控只读查询，输出不包含事件正文：

```sql
SELECT id, user_id, reservation_id, request_id, created_at, attempts, review_reason
FROM billing_usage_settlement_jobs
WHERE review_reason IS NOT NULL OR created_at < $1
ORDER BY created_at
LIMIT 100;
```

## 全站准入与结算连接隔离（迁移 312）

- `gateway.admission` 默认关闭。开启后，各实例用同一个 PostgreSQL 主库登记互不重叠的普通槽与保留槽，本地取槽，不逐请求访问数据库或 Redis 来维护**全站**总额。保留槽分给一个显式配置的真实用户 ID，按已鉴权身份判断，不信任请求头；不向普通流量借槽。普通用户每实例最多占普通槽的一半，通常应按实测设置更低值。槽满直接 `429` 加 `Retry-After`，不堆全站排队。此层不替代现有用户、Key、上游账号槽或资金预留。
- 流量边界是网关的已鉴权 HTTP handler（含 SSE）和升级连接生命周期，连接结束/取消后仍须等 handler 返回。**不是** WS 活跃轮次计数、后台异步生成任务数或外部上游计数。认证前连接、管理 API 与本地 `/v1/sub2api/billing` 不占该槽；此处不是管理面或认证防刷的容量证明。`/metrics/instance` 的 `modurelay_gateway_admission_*` 是配额及其占用，不等于 `sse_overlap` 等成功业务吞吐。
- 迁移完成后，先摘除/排空会绕过新门的旧实例，再给同一预算范围及入口的所有网关实例配置相同的 `site_regular_limit`、`site_reserved_limit`、`reserved_user_id`。每个实例可领取不同大小的本地额度但不能超出站点总额。新实例剩余额度不足或与活跃授权的站点策略冲突将拒绝启动。滚动部署要给 surge 预留预算，或有计划地先排空再替换，不应为发布临时放开上限。多入口/共享主库中的流量归属和用户身份必须一致。
- 正常滚动时，HTTP 与升级连接都排空且不再接新请求后归还容量。**强杀、失联或未确认提交会保留授权，不会因为时间到了自动再分一次。** 可以查下述明细，与进程启动/退出日志和 Pod UID 核对（建议通过 Downward API 注入 `POD_UID`）。只有确认旧进程不能再受流量、所有处理已经停止后才允许执行单条运维回收，不能按年龄整批删。主库故障切换/PITR 可能丢失授权时先暂停新节点与新流量，核对真实进程和授权再恢复。要改站点总额或保留用户，要求所有旧授权排空；混用已开启与未开启实例时没有全站上限证明。
- `billing.durable_usage_settlement.pool_max_open_conns` 在 `enabled` 或 `drain_only` 时预留专用主库写连接；例如总预算 24、结算 8，普通主池剩 16。发布、消费和健康检查走 `billing_settlement`，不使用报告副本、不退回普通池，也不与 `billing_background` 审计池混用。扣费已提交后的余额展示、账号最近使用与邮件提醒经独立的有界队列执行，不阻塞结算。该队列满时只可能遗漏展示刷新或提醒，余额展示可能等缓存失效后刷新；不会丢账，也不重放扣费。关注 `modurelay_billing_usage_journal_projection_dropped_batches_total`。连接池隔离不隔离主库的 CPU、WAL 或行锁；已有审计池、锁池、读副本及其他客户端仍要单独纳入总连接预算。监控 `modurelay_database_pool_*{pool="billing_settlement"}`、普通池等待、结算积压与对账。
- `billing.durable_usage_settlement.batch_size` 为 `0` 时自动选择单批上限：持久收录固定最多 64 笔，后台结算通常最多 64 笔；在 `cluster` 模式且开启 `billing.inflight_reservation.adaptive_batch_enabled` 时，后台结算最多 128 笔，收录仍最多 64 笔。显式设置 `1`–`128` 时，收录和结算使用同一个上限。批次上限不要求等到凑满才处理，也不改变 SQL worker 并发数。

```sql
SELECT grant_id, owner_label, regular_slots, reserved_slots, created_at
FROM gateway_admission_grants
ORDER BY created_at;
```

容量规划时可以计算“可发多少槽”，不能把配置数当做“真实有多少请求”。例如本地用 PostgreSQL 验证了普通 + 保留额度合计 430,000／其中保留 60,000 的并发**领额事务**不会超发；它没有建立对应数量的 HTTP/SSE，请不要用作生产配额建议。开关、网关原并发配置、灰度结算本地上限、连接池及上游配额都能进一步限制真实在途。

## 保留租户的批量余额准入（默认关闭）

在已启用 `deployment.profile: cluster` 的同一资金范围内，先明确 `gateway.admission.reserved_user_id`、该用户专属槽位与结算 in-flight 预算，再在隔离环境设置 `BILLING_INFLIGHT_RESERVATION_RESERVED_USER_BATCH_ENABLED=true`。这只针对真实鉴权用户与保留租户匹配的**严格余额**路径；普通用户、订阅、现有余额预留调整及默认部署不改走这条通道。它复用 310/311 的表和同一结算事务，无新增迁移或写入协议，批量开关可在保持全站 policy 不变时逐实例灰度或关闭。第一次启用严格集群模式仍执行下面的停流切换。

- 同一 Pod 的预检合并为一次主库余额读取，不缓存结果供后续批次使用。预留必须按同一 PostgreSQL 用户锁重新核对余额、预留合计和适用的结算积压。拿锁后在同一条 SQL 中核对并落下逐请求预留；余额覆盖整批时走汇总路径，不足时仍按顺序逐笔决定，不让无法承付的大额请求挡住后续可承付的小额请求。不会把余额分给各 Pod，也不会把账单合并成一个请求。
- 每 Pod 一条工作通道，两个阶段分别有界，各阶段最多排队 `min(128, 实例保留槽位)` 个请求；每批最多 64 项，短合批窗口约 1 ms。队列满或未开始处理时等待耗尽（约 100 ms）返回 `BILLING_ADMISSION_BUSY`；领取用户锁最多等待 20 ms，明确的锁竞争同样按可退避 `429` 处理。SQL 批量预留执行另有 2 秒预算，真实依赖错误或提交不明仍拒绝转发，不用重试或旧缓存补位。
- 如果调用方在提交时取消，**仅确认已提交且从未交给请求处理器**的预留可批量释放。结果不明的预留仍保留，不能按时间自动回收；已经交给处理器的预留沿用原来的转发与结算边界。不关联订阅扩面、Redis 并发槽合并或跨 Pod 资金租约。
- 从 `/metrics/instance` 采集 `modurelay_billing_inflight_batch_*`。用 `reserve_items_total / reserve_attempts_total` 的同窗口增量观察平均合批大小，并对照 `queue_busy_total`（未进数据库）、`lock_busy_items_total`（最终因钱包锁未取得的批次项）、`backlog_busy_items_total`（该用户积压过旧）、`reserve_errors_total`（其余数据库批次失败）、`abandoned_released_total`、普通流量 TTFT/P99、主库池等待与结算积压。计数为实例量，先计算 `rate`/`increase` 再聚合。指标本身不是计费证明或成功在途数。

## 保留租户的 Redis 用户槽合批（默认关闭）

`GATEWAY_ADMISSION_RESERVED_USER_SLOT_BATCH_ENABLED=true` 只用于 `deployment.profile=cluster` 且已配置专属准入额度的 `reserved_user_id`。可和批量余额准入分别灰度，不改 Redis 键或 PostgreSQL 账务表；可以与仍逐条操作的副本同时运行。启用前使用同一份用户并发配置和 `gateway.concurrency_slot_ttl_minutes`，不要把增加用户/账号限额与该开关视为同一次容量验收。

- 同一实例、同一保留用户的 HTTP/SSE 及 Responses WebSocket 轮次仍**逐请求登记 Redis 槽位**。每批最多 64 项，同一次脚本按现有用户并发限额检查共享的普通槽和 Live 槽。Live 自身的跨账号/用户/Key 租约、API Key 统计、账号槽、等待队列与续期策略不变。普通用户和默认单实例不启动合批通道；不会在 Pod 本地囤槽或提高用户限额。
- 每实例限一个合批 worker，领槽和归还分别排队，每队最多 `min(128, 实例保留槽位)` 项；合并窗口约 1 ms。领槽队列满或入 Redis 前等待约 50 ms 后拒绝，HTTP 走既有 `gateway_queue_full`，WebSocket 提示稍后重试，不再进入一轮更长的等待。真正 Redis 错误按依赖故障处理，不因结果不确定而逐条补发或放行。每次 Redis 操作额外有 2 秒预算。
- 正常结束使用批量 `ZREM` 归还精确请求 ID。确认 Redis 已领到、但取消请求从未拿到的槽只归还该 ID；结果未知的槽保留原 TTL，不推定已归还。发布时先排空真实请求，再停止合批 worker、收尾归还队列，最后关闭 Redis。槽位 TTL 与资金预留没有关系，不能按 Redis 过期释放资金。Redis 主库失效切换丢失写入、长流超过现有槽位 TTL 等情况不是这次合批能够保证的，须单独演练并规划超时/故障策略。
- 用 `/metrics/instance` 的 `modurelay_gateway_user_slot_batch_*` 观察同窗口 `acquire_items_total / acquire_total`、`release_items_total / release_total`、`busy_total`、`acquire_errors_total`、`release_unconfirmed_total` 和 `release_wait_timeouts_total`。对照 Redis 热节点命令率、连接池等待、实际用户在途、普通用户 TTFT/P99；仅看到批量计数不代表请求已转发、成功或计费完成。出现持久错误、归还积压或普通用户回归时可关闭开关，保持同一账本和原并发策略。

## 普通与保留租户的计费 429 归因

`/metrics/instance` 的 `modurelay_billing_inflight_reservation_busy_total` 是下列固定分类的合计。不要再加一次总量；按实例取同窗口增量再相加，避免滚动发布计数器重置被误判。指标不含用户、Key 或请求 ID；它只解释余额准入 429，网关额度、RPM、并发槽、发布准入以及上游 429 仍各看对应指标。

| `modurelay_billing_inflight_reservation_busy_` 后缀 | 原因 |
|---|---|
| `local_user_total` | 同一实例已在为该用户等待准入、读余额或写预留。 |
| `local_capacity_total` | 该实例的余额准入等待队列满或等待预算耗尽；不是 PostgreSQL 连接池超时。 |
| `wallet_lock_total` | 主库用户钱包锁争用，最终没有领取新预留。 |
| `settlement_backlog_total` | 同用户的待结算任务超过年龄阈值，不是余额不足。 |
| `reserved_queue_total` | 保留用户合批的本地队列已满或超过入队等待上限。 |
| `unclassified_total` | 未携带细分原因，不能推断为某一种瓶颈。 |

实例闸门继续限制同用户同一实例最多一个预留写操作，不扩大数据库连接预算；自适应只读分路也使用这组 SQL 槽。预留时对单笔和合批都核对主库金额是否有限；数据库成功返回但余额异常时只拒绝受影响用户，不打开共用的依赖熔断器。余额读取异常单独记录在 `modurelay_billing_primary_balance_invalid_reads_total`，不要视为可自动纠正或清理的账务记录。

集群普通租户的持久发布请求，只在主库明确返回**写入前**的钱包锁争用时，用原预留 ID 在约 3–5 ms 后尝试一次。保留用户预留在同样的安全前提下最多重试五次：单次数据库等锁仍限 20 ms，指数退避累计约 93–140 ms，保留原请求期限。退避不占 SQL 连接或合批 worker，仍计入原有排队与执行中的预留总量；资格读取可继续。取消、未知提交、积压、其他数据库错误和预留调整不重试；持续锁住仍返回 429。默认单机不启用这两条钱包锁重试路径。

- `modurelay_billing_inflight_reservation_local_waits_total` / `local_wait_admitted_total`：进入本机等待的请求数 / 等到 SQL 槽位的请求数；后者不是扣费成功数。
- `modurelay_billing_inflight_reservation_wallet_retry_attempts_total` / `wallet_retry_admitted_total`：普通请求的重试次数 / 重试后预留成功数。
- `modurelay_billing_inflight_batch_wallet_retry_attempts_total` / `wallet_retry_admitted_items_total`：包含重试项的 SQL 批次数 / 在重试中确认预留的请求数。`reserve_attempts_total`、`reserve_items_total` 按实际送入 SQL 的批次和条目计数（包括重试），不要当成独立请求数。

在 `backend/` 用 `go test -tags=unit ./internal/service -run '^$' -bench '^BenchmarkDurableBalanceAdmissionGate$' -benchmem -cpu 1,8 -count=3 -benchtime=350ms` 复跑本地闸门基准。此前分片闸门优化的基准（未引入等待队列）：Windows 本机 8 并行 worker、独立用户样本下，准入与归还从约 310–324 ns/op、3 allocs/op 降至约 100–102 ns/op、0 allocs/op，满闸门快速拒绝也从 2 次分配降至 0 次。当前基准中的快速拒绝场景是等待队列已满，不含实际等待中的计时器分配。只测应用内存操作，不包含 SQL、网络、真实锁排队或网关吞吐。

## 保留租户的计费发布隔离

- 集群配置了保留租户时，已认证的保留用户和普通租户使用不同的实例内持久发布队列及短暂写失败退避。保留队列上限为 `gateway.admission.instance_reserved_limit`；普通队列上限为 `billing.durable_usage_settlement.max_in_flight` 减去该值，两组不互借。已提交给写入线程但客户端不再等待的任务仍占本组槽位，避免较慢的发布把等待堆到另一组。默认单实例和未配置保留租户的集群仍使用一个发布队列。
- 每组最多一个发布 SQL 批次同时执行。池上限仍从 `database.max_open_conns` 划出，不新增数据库或账本；带保留租户的集群需 `pool_max_open_conns >= workers + 3`（两个发布线程、一个健康检查连接和原来的结算线程）。共享主库的故障仍能使两组拒绝新准入，不能将发布隔离当成数据库独立容灾。
- 正常发布在 `INSERT … RETURNING` 中校验新行身份；只对未插入的条目再以新快照检查已提交的绑定。**确认事务提交后才确认发布**。不覆盖冲突绑定，未确认发布不得改走旧扣费或释放预留。仍使用同一结算消费者、钱包锁及扣费去重规则，无新增迁移。
- `/metrics/instance` 分别暴露 `modurelay_billing_usage_journal_{ordinary,reserved}_publish_{batches_total,items_total,batch_errors_total}`。用同窗口 `items_total / batches_total` 增量对照合批大小、池等待和 `capture_errors_total`；批次计数是尝试，不等同于扣费或面向用户的成功请求。

## 结算热路径与本地组件基准

持久结算仍锁定同一个用户后读取任务，不并行改写同一钱包。正常批次在一次数据库往返中按用户游标尝试锁定；首个用户忙时最多再尝试一个不同的就绪用户，拿不到锁仍退避。单批只持有一个用户的结算锁，不需新增配置或迁移。用量日志以固定列数的参数数组写入；写后用单一语句核对归属和金额并删除已证实的队列行，**删行数和用量校验数不一致则回滚**。 同一事务中，完成用量写入和核验后才取得钱包准入锁归还预留，避免日志写入拖长钱包锁占用；任一归还失败仍回滚本批扣费、去重、日志和移出队列。异常任务合批标注待核对，保留原始任务、已有日志与未释放的预留。这个优化不扩大持久结算的适用业务范围。

在**可丢弃的 PostgreSQL** 上，从 `backend/` 运行下面的基准（需显式设置 `MODURELAY_MONITORING_TEST_DSN`，不能指向线上）。每轮执行实际预留、入队与结算，完成后检查用量、去重、钱包余额，且无剩余预留／队列；不是灌入一批已完成记录后只做读取。

```sh
go test ./internal/repository -run '^$' -bench '^BenchmarkDurableHotTenantPostgres$' -benchtime=35x -count=3
```

本地 Docker PostgreSQL 16 组件样本（每组 3 次重复；对照为压缩用量日志绑定和缩短预留临界区之前的同一基准，不是发行版对比）：

| 每次结算条目 | 本轮对照 | 数组绑定与短锁优化后 |
|---|---:|---:|
| 64 | 1,784–1,838 条/秒 | 2,123–2,140 条/秒 |
| 128 | 2,196–2,250 条/秒 | 2,413–2,742 条/秒 |

该基准是单钱包、预定批大小、组件测试库；不包含入口、Redis、正常多租户竞争、生产索引密度、跨可用区 RTT 或故障。实际批大小不足、积压、P99 和降级场景应在目标拓扑单独测，不能拿满批短测替代 6 万在途验收。

## 本地隔离网关验收样本（2026-12-16）

两份真实应用进程共用同一可丢弃 PostgreSQL 16、三节点 Redis Cluster，经过本地 HTTP 分流，访问受控 SSE 上游。发生器按启动速率限制并在固定 10 秒窗口做 `check-mixed-sse`；不是供应商、K8s 入口、HA 或生产量级验收。

| 场景 | 最少有效 SSE 在途（普通／热点／全站） | 结算核对 |
| --- | --- | --- |
| 低速混合，普通 8 次／秒、热点 10 次／秒启动上限 | 13／17／30 | 含预热及无热点对照，484 次完成；余额变化、唯一去重和用量一一对应，无剩余预留或待处理任务。 |
| 扩大窗口，普通 28 次／秒、热点 21 次／秒启动上限 | 138／105／243 | 普通 547/548，热点 450/450，另 4 次预热，1,001 笔全部核对一致；无 503 或积压。普通有 1 次 `BILLING_ADMISSION_BUSY` 429，零拒绝检查未通过；不是无损容量。 |
| 增加归因后，同档复现 | 136／105／241 | 普通有 4 次 429，均由钱包锁指标解释，不是本地容量、合批队列或持久结算写入失败。998 笔含预热全部对账。 |
| 增加短锁重试后，同档复跑两次 | 138–139／105／243–244 | 每轮普通 548/548、热点 450/450，`--require-no-errors` 均通过；两轮分别有 1、2 次普通钱包锁重试取得预留。每轮含 4 次预热共 1,002 笔对账一致，队列和预留归零。 |

短锁重试后的两轮普通组语义首输出 P99 约 40 和 47 ms（受控上游的本地样本，不是生产 SLO）。另外同时持有一名普通用户和保留用户的钱包锁：二者仍返回 429 与 `Retry-After: 1`，只增加钱包锁拒绝计数；另一普通租户完成并结算。这项故障注入不计入上表零错误窗口。

在同一实例人为阻塞热点用户的持久发布：普通组仍写入并扣费，热点写入超时后的新请求短暂 `503`，一条未确认预留没有被误放或补扣；阻塞解除后新请求能正常结算。SIGTERM 演练在首个语义输出后触发，保留 SSE 终止事件与已知结算，归还 Redis 槽和数据库领额，另一实例仍 Ready。上述保留的一条未确认预留只来自故意注入的故障，未用重试或清理把它抹掉。

## 集群部署的槽位归还

`deployment.profile=cluster` 中，逐条归还普通用户／账号槽和等待者时，在旧共享 Redis 键上一次原子删除自己的成员、同时检查是否仍有其它键。仍有活跃或待清理记录时，不逐请求重读、清理及重写辅助索引；空闲才尽力撤掉索引，TTL 和后台清扫仍有效。单实例默认行为不变。它不改变用户／账号上限、Live 原子性或键的兼容性。

## Redis Cluster 的 API Key 统计分片（默认关闭）

`REDIS_SHARD_API_KEY_CONCURRENCY_STATS=true` 只可与 `REDIS_MODE=cluster` 使用。只把普通 API Key **并发展示**的登记／归还写到按 Key 分散的槽，用户、账号、Live 及 WebSocket 入站限额仍按原共享键执行。新版本读取时合并两种布局和 Live 计数，不迁移、不双写。先让所有提供统计接口的实例升级到可以双读的版本，再灰度开启；关闭开关后旧布局和新布局的数据会正常归还或到期。若回退到完全不支持双读的旧二进制，须先停止新布局写入并等已有记录归还，否则旧界面可能少显示并发（不是放宽真实限额）。一个特别热的 API Key 仍是一个键。

## Kubernetes / 多主机部署

[部署模板与运行手册](../kubernetes/app/README.md)区分默认单实例和受保护的集群 profile。迁移 313 将已激活的集群模式固定在主库，禁止实现该检查的应用用未保护配置重新接流；首次启用仍必须排空旧版，回退也不能直接跳过这道保护。严格计费和结算资格没有因为开启 profile 而扩大。

## 不绑定用户 ID 的集群调度

两项能力可独立灰度，都要求已启用 `DEPLOYMENT_PROFILE=cluster`。**不改已发用户额度、不更换账本、不增加站点总额度**。若现有站点正在用单租户保留额度，先按下节流程排空该站点所有旧授权，再把 `GATEWAY_ADMISSION_RESERVED_USER_ID`、`GATEWAY_ADMISSION_SITE_RESERVED_LIMIT` 和 `GATEWAY_ADMISSION_INSTANCE_RESERVED_LIMIT` 一并设为 `0`，关闭旧 `GATEWAY_ADMISSION_RESERVED_USER_SLOT_BATCH_ENABLED` 与 `BILLING_INFLIGHT_RESERVATION_RESERVED_USER_BATCH_ENABLED`。不要删除仍可能有效的领额、清 Redis 或重放扣费。

1. **先单独测合批。** `BILLING_INFLIGHT_RESERVATION_ADAPTIVE_BATCH_ENABLED=true` 合并同一用户已排队的主库余额检查和新预留，首次单笔保持现有 SQL，原预留调整仍走原路径。`GATEWAY_ADMISSION_ADAPTIVE_USER_SLOT_BATCH_ENABLED=true` 合并同一用户的 Redis 槽操作，旧共享键、TTL、每请求 ID、并发上限和 Live 槽检查不变。可以先只开一个验证。空闲时立即调度；Redis 每轮最多 64 项，余额写入每轮最多 128 项（只有一个 SQL worker 时最多 64 项）。有剩余工作的通道重新排到其他已就绪通道之后。自适应余额队列已有至少 6 条同钱包待写预留、且没有其他租户就绪时，才在取 SQL 槽和钱包锁**之前**开启一次最多 8 ms 的短合批窗口；有其他通道进入就绪队列时立即中止等待，每实例最多一个这样的窗口。单笔、稀疏写、纯读以及只有一个 SQL worker 时不等凑批。不为单笔新增等待，不改变余额校验、同步提交或数据库连接预算。每实例等待总量和单用户等待都有硬上限。Redis 归还与申请分开排队；归还队列满时，可对已确认的 ID 使用原有精确归还。主库预留及 Redis 申请结果不明时不改走备用路径。自适应余额准入遇到明确的写前钱包锁忙时，沿用同一预留 ID 和请求期限，有界地短退避后回到原租户队列（最多四次，启动重试受 120 ms 窗口约束）；退避不占连接、SQL 准入位或队列 worker。仅明确写入前的锁竞争可重试。固定模式每钱包最多两轮；弹性模式按活跃窗口最多覆盖三轮（每轮最多 128 笔），仍受原进程上限 `SQL worker × 64` 和其他钱包预留空间约束。即使重试轮只剩一笔，也用已有的批预留取锁路径（最多等待 20 ms），不用反复立即试锁；未知结果不会进入这条重试路径。队列满或等待超时是 `429`；不要把依赖故障当作扩容信号。
   - 自适应余额准入的纯资格读可在同一次主库查询中检查最多 16 个已就绪钱包。只合并队头连续的纯读任务，不越过等待写入的用户、不等凑批；单用户无竞争时走原单钱包查询。每个钱包独立返回判定，不使用展示缓存；查询失败不使用部分结果，熔断只记一次依赖操作。读取与写入共用原 SQL 槽位；至少有 3 个 SQL worker 时，同钱包可同时执行一轮只读预检和一轮持久预留，较小的池保持一轮串行，避免一个钱包占满 worker。只读成功不代表可以转发，真正预留仍必须在原事务中核对余额、预留总额和积压。
   - 同钱包批量预留在一次 SQL 往返内设置事务级同步提交、20 ms 锁等待上限并取得钱包锁；做余额决策和持久预留仍使用锁后的新快照。不是无锁扣费，也不改变未知提交、回滚或重试规则。上述优化不需新增配置或迁移。以 `*_batch_balance_read_items_total / *_batch_balance_reads_total` 的同窗口增量和主库延迟分辨合批收益，满批组件结果不能外推端到端容量。
   - **瞬发队列不等于并发额度。** 固定模式下 Redis 用户申请待处理上限为 `min(256, 实例队列深度/2)`，弹性模式为 `min(512, 实例队列深度/2)`；归还仍独立调度。余额资格读按同一公式限单用户待处理数，并从实例和单用户的总等待额度为预留保留空间（上限为该读预算的四分之一且不超过 64 项）。读写分路共用总额度，不各拿一份。条件满足的 `/v1/responses` 和 `/v1/chat/completions` 严格余额型文本请求，两项自适应合批同时开启时，Redis 领槽前的本地排队、Redis 领槽、余额资格读、首次预留共用默认 1,000 ms 的**队列等待**预算。每阶段另受下表上限和共享剩余时间约束；空闲仍立即处理。不计额度轮询、已开始的 Redis/SQL I/O、独立 SQL 槽位等待或 SSE 时间。旧专用通道不改预算。高于可服务速率仍有界拒绝，不尝试通过扩池、无限排队或跳过资金校验来消除 429。
   - **先限速再领槽。** 本地调度额度从 Redis 领槽前持有到首次预留尝试结束；等待时不占 Redis 用户槽、连接或 SQL worker，转发上游前即归还调度额度，不持有到 SSE 结束。真实用户槽仍由 Redis 判定，保留到现有请求清理点。单实例和单用户分别有界；固定模式下同一实例内，每个用户等待和正在准入的申请合计，最多为 `min(512, Redis 实例队列深度/2, max(64, 用户并发额度))`；这不是 Redis 用户在途上限。运行中的调度额度按 Redis 与余额队列中较小的一方派生，一个热用户不能用尽整个实例。无需 SQL 迁移或单用户名单，套餐、独立图片接口、WebSocket 和旧专用通道不启用这层调度。
   - **区分两类 429。** 领槽之前的本地拒绝看 `modurelay_gateway_billing_handoff_queue_full_total` 和 `modurelay_gateway_billing_handoff_queue_timeout_total`，在用和等待量看同前缀的 `active`、`waiting`。用户槽合批看 `modurelay_gateway_user_slot_batch_queue_full_total`、`queue_timeout_total`，并与 `quota_denied_items_total` 和 Redis 错误分开。计费准入看 `modurelay_billing_inflight_batch_queue_rejections_total`，标签 `stage` 分 `eligibility` / `reserve`，`cause` 分 `full` / `timeout`。`modurelay_billing_inflight_admission_phase_duration_seconds` 用 `phase` 区分 Redis 前本地排队（`dispatch_queue`）、资格排队、预留排队、SQL 许可等待、资格查询、事务创建、钱包锁、持久写和提交。事务创建 `pg_acquire_and_begin` 包含连接获取与建事务；另对照 `modurelay_database_pool_wait_*{pool="primary"}` 确认池等待。按实例计算窗口增量后再聚合。分开验证单用户冷/热瞬发 200、300、额度内 500，使用无爬升、无发包节流的压测参数（`--ramp 0s --rate 0 --concurrency N --requests N`），从网关记录实际到达窗口、普通流量首包 P99、SSE 成功终帧、逐笔扣费/去重、拒绝未扣费及队列排空；稳定后再向上升压。
2. **再单独测共享容量。** 设 `GATEWAY_ADMISSION_INSTANCE_BURST_LIMIT` 和 `GATEWAY_ADMISSION_BURST_USER_INSTANCE_LIMIT`。在 `GATEWAY_ADMISSION_INSTANCE_REGULAR_LIMIT` 中划出一部分给**已有全局并发额度大于 `GATEWAY_ADMISSION_REGULAR_USER_INSTANCE_LIMIT`** 的用户共享；其他用户使用剩余普通容量。按鉴权后的服务端额度分类，不按请求头、即时流量或用户 ID；零值/不限额的遗留用户不会自动归入高并发组。高并发用户从第一条请求就计入高并发区，多个高并发用户也不能挤占普通区。两个区不互借、各自满载返回 `429`，不抢占已接的长流。结算发布也划分普通和高并发容量，但 PG、Redis 和上游仍是共享依赖。
3. **预算与监控。** 例如隔离联调可在 512 个实例领额中划 256 个共享高并发槽，每高并发用户最多 192，普通区剩 256，普通用户每实例最多 128。结算 `MAX_IN_FLIGHT` 至少 512、`MAX_IN_FLIGHT_PER_USER` 至少 192、专用池至少 `WORKERS+3`；这些是配置校验要求/示例，不是推荐生产容量。按实例观察 `modurelay_gateway_admission_burst_*`、准入拒绝原因、两组首包/P99、合批平均大小、归还积压、PG 池等待、结算积压和账务证据。`modurelay_billing_usage_journal_reserved_publish_*` 在共享模式表示第二个（高并发）发布队列，兼容既有指标名；发布计数不是实际在途或扣费成功数。
4. **停用可选能力时仍保留严格模式。** 先降载，通过排空后替换实例关闭对应合批开关或把两项共享高并发额度设为 `0`；不需要迁移账本。共享切分修改须所有实例统一配置并验收，混用时没有一致的两组容量保证。首次启用 cluster、调整跨实例站点总额或退出原固定专用用户仍遵循下节流程。

Docker 多机可从 `docker-compose.standalone.yml` 注入上述变量；保留 `docker-compose.prod.yml` 加外部依赖覆盖文件时，检查两台实际生效的容器变量与主库/Redis 连接。配置不会替代目标拓扑的全站 40 万、单用户 6 万混合在途验收。

### 公网抖动与等待预算

仅在 `cluster` 同时开启上述两项自适应合批、且请求绑定严格余额用户并进入文本准入链路时，使用下列毫秒值。未填或 `0` 选用自动值，不表示无限等待。旧专用通道、单独启用的合批、订阅等不增加等待时间。请求取消、原有 I/O 和资金事务期限继续生效；设置共享预算不是给每个阶段分别增加相同的等待时间。

| 环境变量 | 自动值 | 可设上限 | 恢复旧等待预算 |
|---|---:|---:|---:|
| `GATEWAY_ADMISSION_DISPATCH_QUEUE_WAIT_MS` | 500 | 1,000 | 200 |
| `GATEWAY_ADMISSION_USER_SLOT_QUEUE_WAIT_MS` | 300 | 1,000 | 100 |
| `BILLING_INFLIGHT_RESERVATION_ELIGIBILITY_QUEUE_WAIT_MS` | 500 | 1,000 | 100 |
| `BILLING_INFLIGHT_RESERVATION_HOLD_QUEUE_WAIT_MS` | 500 | 1,000 | 200 |
| `BILLING_INFLIGHT_RESERVATION_ADMISSION_QUEUE_BUDGET_MS` | 1,000 | 2,000 | 250 |

- 读写分路时，同一钱包已排队的资格检查可由一次新的主库查询处理（最多 256 项）。不复用已开始查询的结果，不扩大写批次，不更改预留、去重、结算和额度。取消或超时只移除尚未被 worker 领取的任务，已领取的操作仍由原交接和清理逻辑负责。
- 通过 `/metrics/instance` 对比每轮增量：`modurelay_billing_inflight_batch_queue_withdrawn_total{stage="eligibility"}`、`{stage="reserve"}` 和 `modurelay_gateway_user_slot_batch_queue_withdrawn_total` 是提前移除的待处理项，含取消，**不可与拒绝数相加**。排队直方图只统计已领取的资格检查/预留；超时另看 `queue_rejections_total`。主连接池等待还包括非计费业务。
- 隔离验证：`go test -tags=unit ./internal/service -run TestAdaptiveJitter -count=3`。另指定**可丢弃**的 `MODURELAY_MONITORING_TEST_DSN` 和 `MODURELAY_ADAPTIVE_TEST_REDIS_ADDR`（独立 Redis DB 15），在 `backend` 执行 `go test -tags=unit ./internal/repository -run TestAdaptiveJitter500PostgresRedis -count=1 -v`，核对 500 个重叠授权、首次读 180 ms 延迟、超额拒绝、精确扣费与槽位释放。缺任一依赖会跳过，不能作为通过证据。该测试不含 HTTP、上游和 SSE。
- 发布前在目标拓扑做冷/热和混合租户对照，监控上述拒绝、普通流量首包 P99、内存、真实账务与排空。持续饱和时应降载而非无限拉长等待。延迟回归可按上表显式恢复旧预算；先停止新流量，排空后用原部署方式替换实例。单实例需预留维护窗口；不要清 Redis、删除历史预留或重放账单。

### 弹性准入、资源隔离及长期容量校验

只影响 `cluster` 严格余额文本路径的双自适应合批。用户授权、站点授权、Redis 成员及 Live 检查、PG 钱包锁、事务与结算去重不变。**不把单用户 6 万、全站 40 万在途解释成单实例瞬发或已实测容量。**

| 参数 | 默认 | 生效规则 |
|---|---|---|
| `GATEWAY_ADMISSION_DISPATCH_POLICY` | `auto` | `fixed` 关闭动态窗口并恢复旧容量公式；关闭请求体内存预算时也使用原容量。 |
| `GATEWAY_ADMISSION_DISPATCH_MAX_OUTSTANDING` | `0` | 正值为额外上限，最多 100,000；0 由实例授权和请求体预算推导，不是无限队列。 |
| `GATEWAY_ADMISSION_DISPATCH_TARGET_MS` | `0` | 0 使用 100 ms，可设 5..1000；是慢操作反馈阈值，不是客户端超时。 |
| `BILLING_INFLIGHT_RESERVATION_ADMISSION_POOL_MAX_OPEN_CONNS` | `0` | 0 使用原业务主池；可选 4..32，且不超过扣掉结算后的一半。必须同时启用两项集群合批。 |

- 等待与执行合计取实例授权、请求体预算按每份 64 KiB 折算和显式上限的最小值。独立 Compose 透传 `GATEWAY_REQUEST_BODY_MEMORY_BUDGET_BYTES`；不设置沿用请求体自动预算，显式 0 关闭请求体保护并退回固定调度。折算只是规划单位，**不是每请求内存上界**；实际请求体字节限制仍有效。按实例 burst 比例区分两区，单钱包不得占用超过总量的 3/4，且仍受授权和原始请求限制。前置排队不占 Redis 槽或数据库连接，但会占请求体和网关资源。两区交替唤醒，区内按钱包轮转，钱包内 FIFO。即使 10,000 个请求可等待，也不代表能在配置的时间里全部通过。下游活跃窗口不超过 Redis 和余额队列较小深度的一半；高并发区最多使用窗口的 3/4，收缩不驱逐任何已发放槽位。归还独立调度，Redis 每批上限 64，钱包写入最多 128，读写分路的资格检查最多 256。
- 依赖操作按 Redis 申请、资格读取、预留、持久收录、后台结算分开采样，非请求数。连续两个约 1 秒窗口内，任一阶段至少 2 次慢/失败且占比达到 25%，窗口降至 3/4，最低为初始的 1/4；连续两个无慢操作且每窗至少 4 次有效操作，恢复初始上限的 1/8。闲置不推定恢复，取消、余额不足、钱包锁忙不触发全局降速。持续超载仍有界拒绝，不修改已有 I/O 超时，不对未确认的写操作重试。
- `/metrics/instance` 观察 `modurelay_gateway_billing_handoff_{capacity,ceiling,window,active,waiting,decreases_total,increases_total}` 和原阶段拒绝、首包、结算积压及池等待，按实例计算增量。单实例 `DATABASE_MAX_OPEN_CONNS=64`、结算 8、准入 8 时为业务 48 + 结算 8 + 准入 8。上述写库预算之外还需单独核算锁池 16、后台池默认 2、其他客户端和运维保留。监控 `modurelay_database_pool_*{pool="billing_admission"}`。隔离不增加主库的 CPU/WAL 能力，先灰度再评估业务池余量。

**管理后台 → 运维监控 → 集群容量规划**（`/admin/ops/capacity`，需管理员权限并启用运维监控）：

1. “刷新采样”更新运行数据，保留手填参数；“套用当前配置”重新预填。上报实例数来自最近 45 秒的集群心跳，不等于部署副本数。PG / Redis 为最近 3 分钟内的连接采样，未知值不按 0 计算。每实例写库连接按本机注册的写池上限合计，排除只读副本，缺失时需手填。
2. “自定义”沿用本机分区和等待参数，清空并发目标。可按管理员账号在本浏览器保存、更新、另存或删除最多 20 组命名参数；不保存运行采样、凭证或计算结果，不跨设备同步。载入后重新计算。
3. 同规格、均匀分流，最多一个热点用户。单用户场景可设 `-total 2000 -hot 2000`，普通流量场景用 `-hot 0`。`-hot-quota` 为后台实际全局授权，不随节点数倍增；0 表示未知，热点目标不高于普通用户阈值时须显式提供。只有授权超过该阈值才会进高并发区。`-burst` 与 `-burst-user` 同时为零时自动重分区，否则使用指定值；“套用当前配置”保留已有高并发区和单用户上限，不把两者视为相同。
4. `-headroom-pct` 为每实例分区和单用户容量的预留比例（0–90）。先把目标按故障后实例数向上取整，再除以可用比例向上取整；可选 `-tested-per-replica` 限制相同负载下的单机总并发，0 代表未验证。实例下限考虑故障、分区、压测参考和预留；上限考虑站点与写库预算、滚动新增和工具范围。授权、依赖和上游限制另行检查。当前分区对照使用方案中的实例数，不等于实际部署已达标。
5. `-dispatch-wait-ms` 与 `-queue-budget-ms` 使用网关默认语义，0 分别代表 500 / 1000 ms；调度等待占用累计排队预算，不能据此推算吞吐。页面的调度窗口与累计超时只属于响应请求的进程，不是集群汇总或本轮增量。单轮 2000 无 429 不能自动确认为安全生产上限。
6. 页面与 CLI 共用计算。仅在读取到弹性集群配置且无预算缺口、等待冲突和已知写库上限冲突时展示 `.env` 草稿。草稿不写入服务器，不调整数据库、用户授权或部署副本数。发布前核对实际分区、混合流量、首包、结算与故障恢复。

**部署前离线计算（在 backend 目录运行，不写配置）：**

```sh
go run ./cmd/admission-plan -total 400000 -hot 60000 -replicas 100 -loss 1 -surge 2 \
  -instance 4800 -ordinary-user 512 -site 168000 -body-mib 1024 \
  -writer-per-replica 82 -writer-budget 97
```

此反例**应失败**：等规格、均匀分流条件下仅作额度计算，每实例普通 4,080、burst 720（单热点），滚动需要站点预算 489,600，直连写库连接预算 8,364。`-writer-budget` 是扣除保留、其他客户端后的可用数，不是 `max_connections`。不要据此直接放大 PG 参数。必须重新规划拓扑、连接复用、实际上游及单实例吞吐。`-ordinary-user` 会影响用户归区，不能照抄示例修改已有授权。该工具只做结构性下限检查，不检查瞬时吞吐、真实内存、网络或供应商容量。

**隔离环境回归（均在 backend）：**

```sh
MODURELAY_RUN_CAPACITY_LADDER=1 go test -tags=unit ./internal/service -run '^TestElastic' -count=1 -v
# 两个地址须显式指向可丢弃的本机依赖，禁止使用线上库或共享 Redis。确认没有 SKIP。
MODURELAY_RUN_CAPACITY_LADDER=1 go test ./internal/repository -run '^Test(ElasticAdmissionPostgresRedis|ElasticCapacityLadderPostgresRedis)$' -count=1 -timeout=6m -v
```

第一项包含 100 个逻辑实例、34 万普通与同一热点用户 6 万个网关及结算票据的内存计数和排空，不含请求负载。第二项需要 `MODURELAY_MONITORING_TEST_DSN`、`MODURELAY_ADAPTIVE_TEST_REDIS_ADDR`，在普通连接池被占满、独立准入连接池可用、首次余额读取注入 180 ms 延迟的条件下检查真实 Redis 限额、PG 预留、拒绝、重复提交、逐笔用量及结算排空。5k/10k 档使用测试专用更高实例额度、内存及等待预算；60k 档为单进程 30 组调度器共享依赖，分 15 波每波 4,000 请求、所有预留和槽位重叠，非 60k 瞬发。都不能替代下文混合 HTTP/SSE 及真实故障验收。

**顺序与验收门槛：**

1. 固定版本、同一批用户与模型，先用 `fixed` 记录基线，再单独切换 `auto`，最后才单独比较准入池隔离。区分冷启动和热池，同一压测轮次前后分别采集每个实例的 `/metrics/instance`，进程重启时分段统计。
2. 额度内无重试分别验证 500、1,000，按确实可用的实例授权阶梯提升至 5,000、10,000。混入普通租户，比较其成功率、TTFT P99、队列和恢复时间。出现可归因的内部 429/503、依赖持续饱和、普通流量超过约定延迟预算或无法解释的账务差异，暂停升压。超额场景必须单独确认拒绝、无转发及无扣费。
3. 60,000/400,000 属于混合稳态目标，必须在同一窗口通过 `check-mixed-sse` 和账务核对，参考下文。按照滚动中、单故障、依赖恢复再分别复测；不得把本地分组测试、授权预算或失败后重试成功当成目标环境的通过证据。

灰度期间先保留原站点、分区和结算预算；回退设 `dispatch_policy=fixed`、`admission_pool_max_open_conns=0`，按原流程停接、排空后换实例。不要同时让不同站点授权策略争用同一写库。

### 弹性准入本地验收记录（2026-12-22，基于 `861ec5147` 的工作区）

本地 Windows、Go 1.27.5、临时 PostgreSQL 18-alpine 与 Redis 8.4-alpine，首次钱包读附加 `pg_sleep(0.18)`。普通池以单连接占满模拟不可用；各逻辑网关共用隔离测试 schema 的 8 连接写池和同一个 Redis 客户端。下列耗时是从同时释放首波到最后一笔准入完成，不含后续结算、HTTP 或推理耗时。一次先前的 60k 试跑有 128 次预留阶段拒绝；受控三轮写前锁竞争复现了相同数量的拒绝，不据此认定每次拒绝的具体根因。对齐重试容量后两轮结果如下。

| 同钱包目标 | 请求形态 | 准入完成时间（两轮） | 两轮新增准入失败 |
|---|---|---|---|
| 5,000 | 单组、一次发起 | 0.633 / 0.625 秒 | 0 / 0 |
| 10,000 | 单组、一次发起 | 1.055 / 1.101 秒 | 0 / 0 |
| 60,000 | 30 组，15 波，每波 4,000 | 4.458 / 5.007 秒 | 0 / 0 |

- 5k/10k 组使用实例 24,000、burst 12,000、单 burst 用户 10,000、请求体预算 2 GiB、前置排队 1,000 ms、共享 2,000 ms。60k 组各自使用实例 4,800、burst 2,400、单 burst 用户 2,200、请求体预算 1 GiB 及默认等待。首次 10k 仅给 1 GiB 时高并发区规划上限 8,192，实测拒绝 1,808，不能把配置变化误认为单纯代码收益。
- 保持全部槽位及预留重叠后额外申请必须被拒绝。逐请求比对 `usage_logs` 与去重凭证的金额、初末余额、预留明细与汇总，并检查 Redis 槽和结算任务清零；重复提交同一事件只结算一次。这里由测试驱动收录与排空，不是对线上流水线峰值的保证。
- 另跑 `TestElasticMixedGrantAccounting400K` 仅验证 100 组内存网关额度与结算票据匹配及回收。尚未对 40 万真实长连接、目标公网、厂商配额、Kubernetes 滚动/故障容量签收。

### 单网关瞬发回归样本

同一隔离夹具：1 个网关、真实 PostgreSQL 18 和 Redis 8.12、PG 总池 30（结算专用 8）、Redis 池 64、冷热轮次均混入 64 个普通请求；热点额度为 500，模拟 SSE 持续约 2.3 秒。500 档三轮基线成功数为 367/394/498，启用本地调度的候选为 500/500/500，每轮 500 条成功 SSE 至少重叠一个完整秒。两组 95% 网关到达跨度并不完全一致（基线约 36–143 ms，候选约 28–200 ms），不是对线上吞吐或延迟的承诺。

候选额外验证 200、300、750 瞬发和恢复：750 档接收 500、拒绝 250，普通请求全部完成，下一轮 500 恢复全通过。同钱包短时持锁与 Redis 命令暂停时允许有界拒绝，解除后各再测 300 条且全部完成。对所有轮次检查一笔成功对应一条实际扣费和使用记录、拒绝无扣费、余额差一致、预留/结算排空。目标环境仍须用实际入口、数据库、Redis 和上游复验，不能由本地模拟上游推断 5 万级单用户或 40 万级全站容量。

## 安全切换和回退

1. 先在隔离部署应用迁移 310–313，核对新表/约束、余额/去重事务与默认兼容模式。使用实际主库写地址；不得路由到读副本。严格准入事务要求 WAL 持久化；如果允许故障切换，候选主库必须包含**已确认的资金事务**。不能靠本机 `synchronous_commit=on` 假设异步副本零丢失。故障切换或 PITR 后有不确定性时暂停付费新准入、核对后再恢复。
2. 从旧模式切换时，停止同一资金范围的新请求，排空旧实例在途 SSE/WS、使用量任务及未确定结果的异步操作，核对现有已提交/未提交状态。不能让同一个用户的余额同时被 Redis-only 和主库预留两套实例使用。无有效证据时不得以等待 TTL 代替排空。小流量灰度须用独立且可核对的试点用户资金范围，或者隔离部署。
3. 只对已验收流量开启下列配置；`max_reservation_usd=0` 避免人为压低估算。保留各租户自己的并发/RPM 上限，不为追求压测数字直接解除。灰度阶段建议保留 `gateway.usage_record.overflow_policy: sync` 并监测同步回退量，不能靠丢任务提高吞吐。
4. 若需要回退，先暂停同一资金范围新流量、排空工作并核对仍存在的持久预留；旧程序不会读它们。不要直接清 Redis、清新表或回退账本。保留原始历史、去重证据与未解决项。核对只能认领有权威证据的结算/未发出操作，不根据请求时间或日志文案补扣/删除。

```yaml
billing:
  inflight_reservation:
    enabled: true
    enforce_balance_limit_on_first_reservation: true
    aggregate_counter_enabled: false
    fail_closed_on_balance_reservation_error: true
    fail_closed_on_unpriced: true
    max_reservation_usd: 0
```

监测 `/metrics/instance` 的 `modurelay_billing_inflight_reservation_*`：区分 `busy_total`、资金不足 `rejected_total`、`store_errors_total`、未确认的非转发清理失败 `release_errors_total`。按实例计算 `rate`/`increase` 后聚合，累计耗时只能推均值。用受控只读巡检查看最老未释放预留（示例仅查询，不是清理指令）：

```sql
SELECT user_id, reservation_id, gateway_request_id, amount_usd, created_at
FROM billing_balance_reservations
WHERE created_at < $1
ORDER BY created_at
LIMIT 100;
```

根据业务约定的最长请求/视频时限与对账 SLA 设告警，不将用户 ID、Key 或任务 ID 加入监控标签。结合网关/供应商可核验记录和 `usage_billing_dedup`、归档、账本、用量状态复核。测试缺失或运行中断都标为 `NOT RUN`／`UNKNOWN`，不把观察数据改成账务事实。

### API Key 最近使用时间

生产服务自动将 `last_used_at` 从鉴权热路径移到实例内的后台合批，无需新增部署配置。小流量通常在 200 ms 刷新周期内进入写库；高流量到 128 个不同 Key 即唤醒单个 worker，同一 Key 合并时间戳，最多保留 4,096 个待写 Key。这项写入失败不再阻塞或决定鉴权结果，但活动时间可能延后或缺失；后台只前移活动时间，不更新已软删除的 Key，也不参与权限、额度、余额预留或结算。滚动停机时在限定时间内排空，硬退出不承诺保留尚未刷新的活动记录。

在有鉴权的 `/metrics/instance` 查看 `modurelay_api_key_last_used_pending`、`modurelay_api_key_last_used_batches_total`、`modurelay_api_key_last_used_flushed_items_total`、`modurelay_api_key_last_used_batch_errors_total` 与 `modurelay_api_key_last_used_dropped_items_total`。出错或丢弃持续增加时优先检查主库健康及池等待；这些值只反映活动元数据，不用于判断用量入账或对账状态。

## 容量判断

| 情况 | 尚未通过的瓶颈与结论 |
|---|---|
| 400,000+ 全站在途 | 分散用户能分散余额行和 Redis 热点，但仍共用入口、主库、Redis、上游池、结算吞吐。当前普通余额请求通常有一次主库资格读取，再做一次短预留事务；释放/去重也要消耗主库写入、WAL 和连接。增加 Pod 会增加 SQL/Redis 的连接预算，不会增加主库或上游能力。 |
| 60,000+ 同一用户在途 | 默认新用户并发为 `5`，实际使用用户/Key/上游账号的配置；加多个 Key 不分割同一用户余额。放开配额后，Redis 用户槽、主库用户资金互斥/余额行仍是热点。短准入门在突发时会返回 `429`，不是保障 60,000 条都立即被接收。 |
| 超过测得容量或核心依赖故障 | 稳定的含义是有界接入、合理退避、租户隔离、不误放/重复扣费/伪造结算，以及故障恢复不重放；不是零错误、不限量、主库不可用仍放行。 |

稳态粗算：在途数 ≈ 完成速率 × 平均持续时间。平均 30 秒时，400,000 在途约 13,333 完成/秒；60,000 在途约 2,000 完成/秒。这不代表入口一秒可接受对应数量的新连接，也不是实测。分别测开始速率、完成速率、SSE/WS 时长分布、连接数和结算 TPS。入口检查 FD、内存、TLS、连接/流空闲超时和排空；依赖检查 PG 池等待、热点锁、事务/WAL、Redis 槽与 RTT、可用上游账号/模型配额、结算队列和对账滞后。

## 两类验收与混合故障

- **多用户**：按 25k→100k→200k→400k 逐级升压、稳态保持和排空，验证不同用户的 Key 归属；再按批准的余量档升压。PVC/节点/入口、网关版本、主库、Redis 拓扑、账号池同目标结构。可用受控长 SSE 上游测平台，再单独测供应商限额。
- **单用户**：按 1k→5k→20k→60k，以同一 Key 和同用户多 Key 各测；区分余额足够、余额不足、突发开始和稳态补充。在同窗口加入普通租户对照流量，观察其 P99/TTFT、429/503 与无热点场景的差异。Redis slot 分片不能拆开一个用户的预算。
- **混合稳态**：将普通租户和单个授权租户分成独立发生器组，普通组排除该用户，共用 UTC 时间、监听器、版本和验收窗口。组内分别合并完整分片，再用 `check-mixed-sse` 按秒对齐 `sse_overlap`（见[工具说明](README.md#混合稳态验收)）；整个约定保持期同时满足 `reserved >= 60000` 和 `ordinary + reserved >= 400000`，且普通流量达到预先设定的独立下限（目标结构为 340,000 + 60,000）。不加总错峰的峰值。分别报告常态和滚动/单故障场景，不用降载结果代替常态目标。
- **故障/对账**：在隔离拓扑注入客户端取消与超时风暴、Redis 故障/数据丢失、PG 池/真实超时、Pod 中止/滚动排空、结算堆积和依赖恢复。验收要求无重复扣费、无不明余额变动、预留与可证明的结算一致、未知项在约定时限内可核对。预先明确普通租户的成功率/P99/TTFT 预算；超过预算或出现未解释的资金差异立即停压。
- [压测工具](README.md) 的 `--api-key-file` 可分配不同测试 Key；单用户场景使用 `LOADTEST_API_KEY`。发生器、入口和网关对齐时间戳，校验同一窗口**实际**在途数；发生器的 `sse_overlap` 统计最终成功且已出现语义输出、尚未终止的长流，按同一 UTC 秒合并，并与入口和网关活跃业务请求交叉核对，不加总各分片不同时间的峰值；超过工具编排上限需要独立协调发生器。报告分别保留 429、资金拒绝、真正依赖错误和其他 5xx，记录账前账后、唯一去重记录和未完成任务。不给生产账户发送这类测试请求。
- 本地 `TestProtectedBalance*` 使用可丢弃 PostgreSQL，覆盖缓存丢失、跨实例、未知结果保留、争用隔离、原子扣费/回滚/去重与 60,000 条**预置预留明细**。可选 `TestInflightAggregateIsolatedRealRedis` 测旧脚本的 50,000 条预置状态。它们都不是 60,000／400,000 条活跃请求，也不是主库高可用或厂商配额证据。

不要用扩大等待队列代替容量。批量准入减少主库事务和 Redis 用户槽往返次数，但没有移除 Redis 热键、账号槽、主库资金锁和单用户结算热点。下一步应在目标拓扑上验证这些路径的吞吐、延迟和故障边界；如仍需资金分片，必须有隔离、唯一结算和按凭证回收，不能把同一余额复制到每个 Pod。Git/部署和量级验收分别签收。
