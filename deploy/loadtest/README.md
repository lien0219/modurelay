# 网关容量压测与故障复现

这个独立 Go 标准库工具对**已授权的测试网关**发送真实 Bearer 鉴权请求，覆盖 `/v1/chat/completions`、`/v1/completions`、`/v1/responses` 的 SSE 和非流式 JSON。它不改动后端、不要求额外 Worker、Kafka 或 Redis Cluster。Kubernetes Job 和 TCP 故障夹具均为可选测试工具。

`selftest` 只使用本进程的本地 HTTP 假服务，验证发生器和测量口径。它没有网关路由、数据库、真实模型或计费，**不能证明网关性能、计费准确性或 50 万并发容量**。本地实测与未验证项见 [LOCAL_SYNTHETIC_REPORT.md](LOCAL_SYNTHETIC_REPORT.md)。

## 构建与最小真实请求

从仓库根目录进入独立模块；它不使用 `backend/go.mod`，也不下载 Go 第三方依赖。需要 Go 1.27.4 或更新版本。

```powershell
Set-Location D:\project\modurelay\deploy\loadtest
go test ./...
go test -race ./...
go vet ./...
go build -o capacity-loadtest.exe .
New-Item -ItemType Directory -Force results | Out-Null
```

由 Secret 管理器设置 `LOADTEST_API_KEY`；交互输入可用下面的命令，避免在命令行参数或源码中放密钥。先用专用测试租户、受控余额、指定模型和两次请求确认实际计费与供应商权限。以下命令会产生真实网关请求；仓库交付时没有执行。

```powershell
$env:LOADTEST_API_KEY = [System.Net.NetworkCredential]::new('', (Read-Host 'Test gateway API key' -AsSecureString)).Password
$env:LOADTEST_BASE_URL = 'http://127.0.0.1:8080'
$env:LOADTEST_MODEL = 'REPLACE_AUTHORIZED_MODEL'
.\capacity-loadtest.exe run --endpoint /v1/responses --stream=true --concurrency 1 --requests 2 --run-id smoke-a --environment isolated-test-v1 --audit-log results/smoke-a.ndjson --out results/smoke-a.json
Remove-Item Env:LOADTEST_API_KEY
```

`--base-url` 可为服务根或以 `/v1` 结尾的根；工具追加指定的完整端点，不重复追加 `/v1`。它拒绝 URL 中的用户名、密码、查询参数和 fragment。API Key 只读环境变量；可用 `--api-key-env VARIABLE_NAME` 改变量名。重定向不会携带鉴权继续请求；发生器不自动重试。

默认输入为“Return the single word OK.”、输出上限 32 token。`--payload-file request.json` 接受最多 1 MiB 的 JSON 对象，适配不同模型参数、工具调用或长输出；`model` 和 `stream` 总以命令行值为准。自定义文件里的 token 限制由操作者设置，`--max-output-tokens` 只作用于默认输入。报告只保存规范化请求体 SHA-256，不保存输入内容。

不同用户并发测试可额外传 `--api-key-file <受保护的本地文件>`。每行一个测试 Key；重复条目、数量少于集群并发目标的文件会在发送请求前被拒绝。所有分片传同一份同顺序文件，每个 worker 固定使用一个 Key。同一用户的多个 Key 不代表多个用户，须核实测试数据归属。报告只记录凭据池大小，不保存文件路径或 Key。文件只应来自隔离环境的 Secret 管理器，不要提交到仓库。单用户压测继续使用同一个 `LOADTEST_API_KEY`，不传此选项。发布顺序与两种容量验收见 [计费准入高并发：上线与验收](BILLING_CAPACITY_ROLLOUT.md)。

所有报告与可选 NDJSON 审计文件要求新路径，防止覆盖基线。报告含固定错误分类、HTTP 状态与数量；不保存响应正文、供应商错误文本、API Key 或完整请求。HTTP 200 的 `error`、无有效输出、无效 JSON、错误 SSE 类型及截断流都算失败。

## 测量口径与资源边界

| 字段 | 测量含义 |
|---|---|
| `response_headers` | 发起请求至完整响应头可读，包含连接、TLS、排队和网关处理 |
| `first_body_byte` | 发起请求至发生器首次读到正文；可能只是 SSE 注释或心跳 |
| `semantic_ttft` | 至完整 SSE 事件中出现首个非空白文本、拒答文本或工具参数增量 |
| `latency` | 至请求成功结束或失败；包括失败请求 |
| `successful_latency` | 只统计成功结束的请求，用于非流式 P99 |
| `internal_upstream_ttft` / `displayed_ttft` | 明确为 `not_measured`；工具不读取或改写产品内部、展示 TTFT |

SSE 的 role、空 content、注释、keepalive、metadata、usage、reasoning、response.created 和其他生命周期事件不算首输出。只有工具名称也不算输出。Responses 文本增量使用 `response.output_text.delta`，工具参数使用 `response.function_call_arguments.delta`。不把 reasoning、音视频或图像事件当作文本首字。非流式请求的语义输出在完整正文读取并验证后记录，不能拿它当流式 TTFT。终止事件必须有 `[DONE]`、非空 `finish_reason` 或 `response.completed`，且已出现真实输出；未终止的流失败。终止后若收到错误，仍失败。

每分片固定数量工作协程；无逐请求协程堆积，无全量延迟样本保留。连接上限受本地并发限制，响应正文和每个 SSE 事件有字节上限。五组固定直方图约 860 KiB，覆盖超过九小时，桶宽最多 0.1%（小于 0.01 ms 的首桶除外），输出 P50/P95/P99 的上下界。比较使用上下界，阈值附近给 `inconclusive`，不伪装成精确分位数。

默认每发生器最大 2,000 并发，可显式提高 `--max-local-concurrency`，硬上限 20,000；集群目标上限 500,000。默认 `--buffer-budget-bytes 536870912` 限制所有并发 SSE 事件缓冲或 JSON 正文的预计合计大小；它不是进程 RSS 上限，JSON 对象、分配器、HTTP/TLS、socket 缓冲与 Go runtime 还需要单独内存预算。高并发非流式场景应缩小 `--max-response-bytes`，例如 `65536`，或增加发生器。不要通过无限扩大缓冲预算消除保护。

`--concurrency` 是集群同时在途请求目标，`--requests` 是集群累计请求上限，两者含义不同。`--requests 0 --duration 10m` 持续运行到时限；同时设置则任一先达到即停止。`--duration` 是包括 ramp 的**硬截止时间**，会取消仍在途的请求，这些取消会计失败，且上游可能已计费；需要无取消的性能对照时用确定请求数、足够超时与能正常完成的输出长度。`--ramp 1m` 线性启用工作协程；`--rate 1000` 是集群请求启动速率上限，不能保证上游缓慢时仍达到目标 QPS。

SSE 报告的 `sse_overlap` 是另一项证据：只统计**最终成功**，且在同一个完整 UTC 秒内从首个语义输出到首个终止事件一直未结束的流。它不把连接尝试、排队、纯心跳或截断的 SSE 算作成功并发。合并只累加各分片的共同时间窗口，任一分片没有该字段则不形成合并证据；短请求可能没有完整一秒。需要同步时钟，用网关和入口的活跃请求时序交叉验证。`peak_in_flight` 在合并报告中仍是各发生器峰值之和，仅是上界；`sse_overlap.peak` 也不能替代整个稳态窗口或数据库对账。

这是有界闭环发生器，可附加启动速率上限。它不按预定到达时刻排队无限请求，也不校正 coordinated omission。过载时必须同时看实际请求启动率、错误、连接数和延迟，不能只看成功请求 P99。QPS 为成功完成数除以整个运行墙钟时间，包含 ramp 和收尾；1% 对照应先独立预热，再用 `--ramp 0s` 运行足够长的同配置测量，多轮交替基线/候选，分析噪声和置信区间。

发生器每 100 ms 采样自身 Go 堆和协程峰值，极短尖峰可能漏采；发生器 CPU、RSS、FD、网卡与物理硬件需用主机/容器监控另外记录。报告的发生器资源不能替代网关、PostgreSQL、Redis 资源数据。

## 混合稳态验收

普通租户和授权大租户各用独立 `--run-id`、互不重叠的 API Key；验证 Key 的用户归属并在外部保存验收记录，普通组不得含保留用户。两组使用同一入口、`--environment` 和同步时钟，预先约定升压完成后的 UTC 验收开始时间和时长。先各自 `merge` 所有分片，再对同一保持窗口做离线校验：

```sh
capacity-loadtest check-mixed-sse --ordinary ordinary.json --reserved reserved.json \
  --window-start "$HOLD_START_UTC" --hold "$HOLD_DURATION" --out mixed-overlap.json
```

默认要求**每一个完整 UTC 秒**内同时有 ≥340,000 普通有效 SSE、≥60,000 单用户有效 SSE、合计 ≥400,000。窗口开始须使用 RFC3339 整秒，时长用 Go duration 整秒；工具拒绝缺分片、缺时间段、中断或工具自测报告。窗口中任何一秒不达标则输出失败 JSON 并非零退出。三个阈值可用 `--ordinary-min`、`--reserved-min`、`--site-min` 调整，仅用于已明确改变验收目标或小流量演练。JSON 记录各组及同秒总数的最小值，不加各组峰值。 报告同时列出两组**全程**请求失败及 `429/503`，不把它们归到指定重叠窗口。验收要求两组全程零错误时加 `--require-no-errors`；并发阈值通过但有错误时，JSON 仍会保留重叠通过，`full_run_request_error_gate=fail` 并以非零退出。此模式优先用有限请求数自然收尾，避免把压测工具硬截止造成的取消误当成平台故障。该结果只证明客户端 SSE 观测阈值，不自动证明两组用户归属、本地时钟、网关/入口时序、真实上游配额、P99/SLO 或账务一致性。

## 基线、对照与外部计费核验

分别为六个端点/模式运行，SSE 与非流式不要混合分位数。基线和候选必须使用相同发生器二进制、硬件、网关资源、数据库快照/数据量、账号池、租户/API Key、模型、请求体、价格、采样和预热方式；只改变待测后端版本。另存环境清单：源码 SHA、镜像 digest、CPU/RAM、Pod 数/requests/limits、PG/Redis 版本与池预算、入口配额、网络、时间窗口、供应商限制及成本上限。`--environment` 填同一清单版本。

```powershell
# 在已授权测试网关分别切换基线/候选镜像后，以相同命令参数运行；每次 run-id 和路径不同。
.\capacity-loadtest.exe run --endpoint /v1/chat/completions --stream=true --concurrency 32 --requests 20000 --timeout 2m --environment isolated-budget-v1 --run-id baseline-a --audit-log results/baseline-a.ndjson --out results/baseline-a.json
.\capacity-loadtest.exe run --endpoint /v1/chat/completions --stream=true --concurrency 32 --requests 20000 --timeout 2m --environment isolated-budget-v1 --run-id candidate-a --audit-log results/candidate-a.ndjson --out results/candidate-a.json
.\capacity-loadtest.exe compare --baseline results/baseline-a.json --candidate results/candidate-a.json --out results/comparison-a.json
```

比较要求配置完全相同（允许 run-id、分片索引及计划启动时间不同），校验发生器 OS/架构/CPU 数/GOMAXPROCS/Go 版本。它不能自动验证上游账号、物理硬件或数据库内容相同。每分位数默认至少 10,000 样本；`--min-samples` 最低 100 仅供工具自测或探索，减少样本不能证明 1% 回归目标。门槛为成功 QPS 降幅 ≤1%、API P99 增幅 ≤1%、SSE 语义 TTFT P99 或非流式成功 P99 增幅 ≤1%，并要求两次运行均无错误/中断。JSON 保留每个门槛及分数变化；失败、样本不足、配置不一致或缺少外部计费审计时进程非零退出，报告仍是完整 JSON。

`--audit-log` 记录每个请求的客户端 ID、网关 `X-Request-ID`、分片/序号、完成时间、状态和固定错误分类。若响应携带合法 UUID 形式的 `X-Client-Request-ID`，另记为 `billing_correlation_id`，不和客户端自填 ID 混用。普通受保护文本请求可用 `client:<billing_correlation_id>` 对应用量及去重记录，并用 `gateway_request_id` 对应预留；强制使用事件 ID 的路径须按各自协议对账。响应头只提供关联线索，不替代数据库核对。SSE 读取到首个语义输出时另外写入 `semantic_at`（UTC）和 `semantic_ttft_us`（从发请求到首个语义输出的单调耗时，微秒）；只收到响应头、心跳或流结构事件时不写这两个字段。分析成功请求的长尾时，先按 `success` 和 `semantic_at` 筛选窗口，再以关联 ID 匹配网关阶段耗时；不能用整条流的完成时间替代首包时间。每分片以 64 KiB 有界缓冲写入，结束后刷新并检查错误；被强杀或写入失败时不可把残缺审计当作合格证据。开启审计会增加本地 I/O，基线/候选必须一致。禁止把 Request ID/API Key/邮箱加入 Prometheus 标签。

`run --drain-file <本分片可见的本地路径>` 可接入外部资源保护。使用独立、可读的测试目录及区别于 `--out`/`--audit-log` 的新路径；需要停压时创建空普通文件。发生器约每 100 ms 检查一次，观察到后不再准入新请求，已准入的 SSE/JSON 请求继续使用原有超时并写出回执；启动前文件已存在则不发请求。不存在或失去访问权限的上级目录、非普通文件都会停止发压并记录 `drain_file_unavailable`。不把路径写入报告。`--duration` 及 SIGINT/SIGTERM 仍是硬停止，内存跌至紧急线时外部控制器仍需执行硬停止。软停压报告标记 `interrupted: true`（正常标记原因 `drain_requested`）并非零退出，可做逐笔对账，不可用作容量通过证据。多分片要在每个发生器可见的路径发出停压信号。

真实计费核验独立在**隔离数据库**中，以 `(request_id, api_key_id)` 及测试窗口对照 dedup 当前表和 archive、usage_logs、余额流水、订阅/配额、intents、compensation outbox 和 recording gaps。不能仅把日志成功或网关 200 当结算成功。取消、超时、断连的请求也要核查，因为它们可能已经结算。等待现有补偿/对账完成后逐请求核对期望价格、余额/订阅变化、归档去重与异常保留；不同 API Key 的同 Request ID 应分别正确计费，同 Key 的重放必须幂等。归档数据与完整性证据不足时保留未知和人工告警。

由独立只读核验生成以下文件（数值须来自实际查询，示例不可当审计结果），再加 `compare --billing-audit external-audit.json`：

```json
{
  "schema_version": 1,
  "baseline_run_id": "baseline-a",
  "candidate_run_id": "candidate-a",
  "status": "pass",
  "baseline_requests_audited": 20000,
  "candidate_requests_audited": 20000,
  "request_coverage_complete": true,
  "balances_verified": true,
  "subscriptions_verified": true,
  "archive_dedup_verified": true,
  "counters": {
    "duplicate_debits": 0,
    "missing_settlements": 0,
    "amount_mismatches": 0,
    "subscription_mismatches": 0,
    "unresolved_run_recording_gaps": 0
  }
}
```

没有该证据时 `billing_integrity=unknown_external_database_audit_required`。`unresolved_run_recording_gaps` 只统计本轮范围，不能清除或改写历史告警。工具验证文件字段和覆盖数量，不执行数据库查询，不替代财务复核。即使性能与外部审计门槛通过，`production_readiness`、外部资源预算和目标规模仍需人工/监控证据，不自动标为生产就绪。

## 指标采集与不可用项

可重复传入至多 16 个 `--metrics-url`，由 `LOADTEST_METRICS_TOKEN` 或 `--metrics-token-env` 指定的环境变量提供 Bearer Token。每个 URL 在流量前后各抓取一次，超时 5 秒、正文上限 4 MiB、最多 512 个不同选中指标名。标签被丢弃，值按指标名求和；需要区分 primary/advisory/read replica 或 Pod 时使用已有 Prometheus 时序，不能靠这个聚合快照完成预算审计。

```powershell
# LOADTEST_METRICS_TOKEN 由 Secret 管理器注入，不能放进 URL 或命令行。
.\capacity-loadtest.exe run --concurrency 8 --requests 2000 --run-id metrics-a --environment isolated-budget-v1 --metrics-url http://127.0.0.1:8080/metrics/instance --metrics-url http://127.0.0.1:8080/metrics --out results/metrics-a.json
```

优先对每个网关 Pod 直接抓 `/metrics/instance`，而不是每次请求落不同 Pod 的 Service 地址。`/metrics` 是共享集群视图；只抓一次，**不能把每 Pod 的共享视图再求和**。多个发生器不要反复抓同一批指标再合并求和；可由一个发生器/独立收集器负责。合并报告保留原始快照，不自动合计不同快照；合并最多保留 64 对快照，更大集群使用现有 Prometheus 保存时序。合并逐份读取分片，直方图内存不随分片总请求数增长。

选择器覆盖既有 `modurelay_db_pool_*`、`modurelay_database_pool_*`、`modurelay_redis_pool_*`、`modurelay_billing_*`、`modurelay_ops_billing_*`，以及可用的 Go/process/集群 CPU、内存、协程和部分 PG/Redis exporter 指标。每类缺失均列入 `unavailable`；无配置为 `metrics=null`，不代表 0。当前 `/metrics/instance` 不提供完整 CPU/Go 内存/协程时序，需共享 `/metrics` 或现有 exporter 补充。

前后快照不能证明峰值、锁等待分布、DB 额外 CPU ≤2% 或无协程泄漏。完整实验同时保存：网关和发生器 CPU/RSS/堆/协程/FD/网卡，PG CPU、事务/查询率、锁等待、连接池 active/idle/WaitCount/WaitDuration、PG 连接总量，Redis 命令延迟、吞吐、连接及超时，后台观察失败、未持久化 gap、扫描/重试/积压/恢复时序。Counter 要先处理重启 reset 再按实例求速率；不要相减后得到负增量，也不要把共享集群 gauge 叠加。未暴露的指标为 `UNAVAILABLE`，未运行的场景为 `NOT RUN`。

## 10k → 500k 分片目标

`--concurrency`、`--requests`、`--rate` 始终是**集群总数**，各分片按商和余数分配；不要手动除一次后又传 `--shards`。所有分片使用同一 run-id、参数与未来 UTC `--start-at`，索引从 0 到 shards-1。同步各发生器时钟。真实流量要经过实际入口和鉴权/账号池/计费路径；绕过入口的结果应另列。

| 集群目标在途请求 | 每发生器上限 2,000 时的最少分片数 | 本地交付是否实测 |
|---:|---:|---|
| 10,000 | 5 | NOT RUN |
| 50,000 | 25 | NOT RUN |
| 100,000 | 50 | NOT RUN |
| 300,000 | 150 | NOT RUN |
| 500,000 | 250 | NOT RUN |

这些是目标与资源分配，不是容量证明。运行前先按 1、8、32、128 等小规模验证发生器和网关预算，再逐级升压；任何阶段出现资源持续耗尽、结算不一致或异常积压就停止升级，保留证据并恢复。本工具不会自动启动 50 万并发。

```powershell
# 示例：10k 总目标，第 0/5 分片；在每台发生器运行，修改索引，统一计划时间。
.\capacity-loadtest.exe run --concurrency 10000 --requests 0 --duration 10m --ramp 1m --shards 5 --shard-index 0 --start-at 2026-11-07T12:00:00Z --run-id cluster-test-a --environment ack-budget-v1 --out results/shard-0.json
# 五份报告收齐后：
.\capacity-loadtest.exe merge --in results/shard-0.json --in results/shard-1.json --in results/shard-2.json --in results/shard-3.json --in results/shard-4.json --out results/cluster-test-a.json
```

上面的日期只是格式示例，执行时换成下一小时内、足够启动全部发生器的未来时间。`merge` 要求完整且不重复的分片，同一 run-id/配置/计划时间，并拒绝启动偏差超过 1 秒的运行。合并 QPS 用所有成功数除以最早开始至最晚结束的墙钟窗口。分片 peak 之和仅为上界，报告 `peak_in_flight_is_upper_bound=true`；证明全局同时达到目标必须有入口/各 Pod 的同一时间序列，不能只相加不同时间的峰值。

可选 Kubernetes Indexed Job 使用同一发生器镜像，镜像只用于测试，不改变网关镜像或部署角色：

```powershell
docker build --build-arg GO_IMAGE=golang:1.27.4-alpine -t modurelay-capacity-loadtest:local .
# 多架构构建由实际 builder 指定 --platform；本地交付未执行镜像构建。
# 编辑 job.example.yaml 的所有 REPLACE_*、镜像地址、网关地址与现有 Secret 引用。
kubectl apply -f job.example.yaml
.\collect-job.ps1 -JobName modurelay-capacity-example -Namespace loadtest -OutDir results/cluster-job-a
$mergeArgs = @('merge', '--out', 'results/cluster-job-a.json')
Get-ChildItem results/cluster-job-a/shard-*.json | ForEach-Object { $mergeArgs += @('--in', $_.FullName) }
.\capacity-loadtest.exe @mergeArgs
```

示例 Job 5 分片、10k 总目标，扩到下一等级时同步修改 completions/parallelism/`--shards`/总并发。示例内存与 CPU 是待验证预算，不是已验证每 Pod 容量。API Key 取现有 Secret；不在 YAML 中创建明文凭据。禁止自动重试失败分片，以免改变请求总量和重复收费风险。发生器启动/故障时可能非零退出；完整 JSON 留在 stdout，收集脚本校验每个分片。OOM/强杀/日志截断造成报告缺失时不能宣称容量通过。及时收集结果；Job 示例 1 小时后可清理。未执行 Kubernetes/ACK 真实规模验证。

## 容量模型与资源预算

500,000 个长 SSE 在途请求不等于 500,000 QPS，也不一定等于 500,000 TCP 连接（HTTP/2 可复用）。分别计量开放连接、活跃请求、实际完成率与结算事务率。稳定窗口可用 Little's law `C ≈ λ × W` 校验：`C` 为平均在途请求，`λ` 为每秒完成数，`W` 为平均持续秒数。例如仅按假设 `C=500000, W=60s` 推得约 8,333 完成/秒；这是说明单位的算例，不能替代实测。

| 预算 | 每一级测试必须记录并验证 |
|---|---|
| 请求/结算 | 平均和 P95/P99 持续时间、SSE 时长、开始/完成 QPS、成功计费比例；`结算 TPS = 完成 QPS × 实际计费比例` |
| 每请求 DB 开销 | SQL 次数、写入/索引/WAL、事务时长、锁等待；观察/对账后台 SQL 单独统计，不能按连接数估算 DB TPS |
| PG 总连接 | 所有 Pod 的 primary/read replica/advisory pools、后台专用池（若实际存在）、其他客户端、发布/迁移和保留连接；总和小于各 PG 实例可用 max_connections 并留故障余量，不能只看主池 |
| 后台预算 | 并发、每轮 batch/时间/重试上限、对账 SQL 吞吐、cursor/backlog、锁持有时间；共享池内资源不能重复当作额外连接池相加 |
| Redis | 所有 Pod 连接池总和、其他客户端、maxclients 与故障余量；真实命令率/延迟、连接超时与 CPU；不按 PostgreSQL 配额套用 |
| Pod 内存/CPU | 基础 RSS + 实测每在途请求增量 + 上游/入口缓冲 + 结算/后台突发 + runtime 余量；TLS、压缩、JSON 和 stream 占比同基线 |
| FD/端口 | client/upstream sockets、DB/Redis、探针/日志等 FD 总量低于进程和节点限制；额外核对发生器临时端口、NAT/conntrack、HTTP/2 stream limits |
| ALB/Ingress | ACK/阿里云当前实例与 listener 的并发、CPS、带宽、空闲超时、SSE 心跳、连接排空和节点配额；向实际控制台/配额数据核实，不预填容量 |
| 上游 | 每账号/组织/出口的 RPM、TPM、并发和账单限制；连接池、重试/切换放大量；不能把供应商限流误判成网关 CPU 极限 |
| 扩缩容 | 先测每 Pod 稳态上限与余量，再估算 `ceil(目标在途请求 / 安全每Pod在途数)`；HPA 指标、maxSurge、终止排空、leader 接管和结算恢复都实测 |

每 Pod 的 `DATABASE_MAX_OPEN_CONNS` 和 `REDIS_POOL_SIZE` 会随副本数放大；不能把单实例示例值直接复制到数百 Pod。真实 DB/Redis 预算来自当前部署配置与监控。读副本连接预算属于相应实例。CPU/HPA 不是长 SSE 连接容量的充分指标。容量表应同时写计划值、实测峰值、持续时长、硬限制、余量和 PASS/FAIL/UNKNOWN。

## 隔离故障注入与恢复验收

下面只适用于新建的**可丢弃测试数据库/Redis 和测试网关**。不得把现有开发/生产连接指向故障夹具。先记录前述基线、专用租户余额/订阅、现有 gaps 与 leader，确定恢复观察窗口；开始真实压测前把测试网关连接配置改到 loopback 代理（同 Pod/同宿主网络），上游仍是隔离服务。代理透明传输 TCP，不记录正文；TLS 校验与主机名映射沿用测试环境设计。

```powershell
# 单独终端：隔离 PG 原端口 15432，代理端口 15433；10 秒后增加每方向每 TCP chunk 100 ms，10 秒后解除，60 秒后退出。
.\capacity-loadtest.exe fault-proxy --listen 127.0.0.1:15433 --upstream 127.0.0.1:15432 --mode delay --latency 100ms --fault-after 10s --fault-duration 10s --duration 1m --max-connections 64 --out results/pg-latency.json
# 短暂断开已建立连接并拒绝故障窗口内的新连接：
.\capacity-loadtest.exe fault-proxy --listen 127.0.0.1:15433 --upstream 127.0.0.1:15432 --mode disconnect --fault-after 10s --fault-duration 5s --duration 1m --max-connections 64 --out results/pg-disconnect.json
# Redis 使用另外的测试端口，例如原端口 16379、代理 16380，分别执行 delay 与 disconnect。
```

代理默认最多 64 条活跃连接、每连接两个 32 KiB relay buffer，延迟/断连在截止后自动解除。它不理解 SQL/Redis 命令；100 ms 表示每个方向每个 TCP chunk 的额外等待，不能声称每条 SQL 恰好增加 100 ms。代理进程退出会再关闭连接，应使完整恢复测量在 `--duration` 内完成，或将代理持续时间设得足够长。不要把代理的 max-connections 拒绝计为正常网关容量上限。

| 场景 | 操作与必须保存的证据 |
|---|---|
| PG 延迟/断连 | 使用上述两个代理窗口；记录 API/SSE 真实 TTFT/错误、观察失败、未持久化 gap、后台退避/重试/错误历史、恢复与结算核验 |
| DB 主池接近上限 | 仅在隔离网关把 `DATABASE_MAX_OPEN_CONNS` 降至受控值（例如 4），真实请求增加并发；从 app 池 WaitCount/WaitDuration 证明等待，外部 psql 连接数不能冒充 Go 池占用 |
| 确定性池/锁压力 | 在隔离库显式事务中以 1 秒 lock_timeout 获取 `usage_billing_dedup` 的 ACCESS EXCLUSIVE 锁，`SELECT pg_sleep(5)` 后 `ROLLBACK`；故意阻塞计费最多 5 秒，保存等待/恢复/逐请求账本证据，切勿在真实库执行 |
| Redis 延迟/断连 | 用独立代理端口重复 delay/disconnect；验证不会因 Redis 分区产生双执行者，记录限流/账号池/幂等/leader 的真实行为，不预设全部可用 |
| 对账积压 | 用受控真实完成流量制造高结算比例，在 PG 故障解除后保留积压；核对 cursor、检查范围、已扫描/未完成状态，不能用伪造财务数据或删除 gaps 消除告警 |
| 重复调度/leader 意外退出 | 测试集群至少两个 Pod，确定实际持锁 leader，负载中强制删除该测试 Pod；核对同一时段只有正确执行者、旧连接释放、接管时间、持久化游标续扫及无双扣；找不到 leader 证据则 UNKNOWN |
| 普通 Pod kill/restart | 在测试 namespace 删除指定网关 Pod，记录 SSE 中断、替代 Pod ready、错误恢复窗口、在途请求的结算归属和 compensation 恢复 |
| HPA/手动扩缩容 | 从受控少量副本升到下一等级，再缩容/滚动重启；记录实际 desired/ready、资源、连接迁移/排空、入口限额和 leader；已有 SSE 不会凭副本增加自动迁移 |
| 历史不可验证缺口 | 保留原记录与最后错误，确认任务运行恢复后完整性状态仍为未知/需人工；不能以任务心跳成功、后台扫描未完成或观察成功抹平历史证据 |

每轮故障解除后核对所有发出请求（包括超时和断连）的余额、订阅、使用记录、dedup/归档、outbox/intent 最终状态。保留相同 Key 重放与不同 Key 同 Request ID 的幂等测试证据。确认无新增双扣/遗漏、积压能在预算内收敛、不可证明的数据仍告警，再进入下一个故障。任务健康和数据完整性分别验收。

本地交付只运行本地 HTTP 和 TCP echo 夹具；上表真实数据库、Redis、Pod、leader、HPA、完整网关/财务链路及各规模级别均须在实际隔离环境补测。没有这些证据时，报告必须列 UNKNOWN / NOT RUN，不能声明生产就绪。
