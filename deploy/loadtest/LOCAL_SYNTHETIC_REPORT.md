# 本地合成验证记录（2026-11-07）

本记录只验证 `deploy/loadtest` 发生器、协议解析、资源上界和结果比较流程。**未测试真实 ModuRelay 网关、真实模型、PostgreSQL/Redis、实际扣费或集群容量**。不存在本任务优化前后的真实 API 性能基线；不能把下面的合成吞吐当作优化收益。

环境来自本机实时读取：Windows 10 专业版 10.0.19045 / amd64，Intel Core i5-12490F，6 个物理核心、12 个逻辑 CPU，物理内存 17,010,700,288 bytes（约 15.84 GiB），Go 1.26.2，GOMAXPROCS=12。测试期间同机还运行编译/测试工具，未隔离 CPU 或网络资源。

执行：

```powershell
Set-Location D:\project\modurelay\deploy\loadtest
go test -race ./...
go vet ./...
go run . selftest --out-dir results/synthetic-v1-20261107 --requests 256 --concurrency 8
```

合成服务仅监听本进程的随机 loopback 端口，使用固定本地测试 Bearer 鉴权。每个 SSE 请求先发送心跳/metadata，Chat 还发送空 content、role 和 reasoning；等待 25 ms 才发送 `OK`，再等待 10 ms 完成。非流式等待 25 ms 后返回有效输出 JSON。流量时间为 2026-11-07 21:03:31–21:03:37（UTC+08:00）。六种场景每种 256 次、最大在途 8，共 1,536 次成功、0 次失败。

以下延迟均为固定直方图的 P99 **上界**，单位 ms；发生器和假服务运行在同一进程。

| 本地合成场景 | 成功/失败 | 成功 QPS | 响应头 P99 | 正文首字节 P99 | 语义输出 P99 | 请求完成 P99 |
|---|---:|---:|---:|---:|---:|---:|
| Chat SSE | 256 / 0 | 217.43 | 2.000 | 2.000 | 28.018 | 38.540 |
| Chat JSON | 256 / 0 | 311.50 | 27.191 | 27.191 | 27.191 | 27.191 |
| Completions SSE | 256 / 0 | 220.62 | 1.136 | 1.878 | 27.028 | 38.043 |
| Completions JSON | 256 / 0 | 308.81 | 28.215 | 28.215 | 28.215 | 28.215 |
| Responses SSE | 256 / 0 | 219.34 | 1.301 | 1.301 | 27.164 | 38.081 |
| Responses JSON | 256 / 0 | 311.81 | 27.272 | 27.272 | 27.272 | 27.272 |

采样 Go 堆峰值为 2,508,568–4,082,816 bytes，协程采样峰值每场景 46，结束采样为 5–9。这里包含本地假服务与 HTTP transport，并非独立发生器、网关或生产 Pod 的资源值。采样间隔 100 ms；短运行结果不能证明没有长期内存或协程泄漏。未测发生器 CPU/RSS、网关 CPU、DB CPU/QPS/锁/池峰值、Redis 延迟及实际网络带宽。

验证结果：

| 检查 | 结果与边界 |
|---|---|
| Go 单元测试与 Race | PASS；16 个顶层测试，含延迟首输出、非输出事件排除、截断/超限、HTTP 200 error、鉴权、重定向、限速/时限、分片、比较与本地 TCP 故障 |
| `go vet ./...` | PASS |
| Windows amd64 构建 | PASS |
| Linux amd64 / arm64 交叉构建 | PASS；未在目标架构执行，未构建或运行容器 |
| PowerShell 收集脚本语法 | PASS；未连接 Kubernetes 执行 |
| 本地分片 CLI | PASS；自动测试在鉴权假服务上执行两个分片、读回 JSON、合并后校验全部 32 个请求 |
| 可选 TCP 故障夹具 | PASS；只对本地 TCP echo 验证延迟、断连和自动恢复，没有连接 PG/Redis |
| 真实网关/财务一致性 | NOT RUN；需要独立数据库审计 |
| 10k / 50k / 100k / 300k / 500k | 全部 NOT RUN；分片预算计算通过不等于容量通过 |
| 远程 CI、Docker 镜像、Kubernetes/ACK、Pod/HPA/leader | NOT RUN |

另用同一份合成报告对自身比较，专门验证比较器输出及未知门槛的退出行为：

```powershell
.\capacity-loadtest.exe compare --baseline results/synthetic-v1-20261107/chat-sse.json --candidate results/synthetic-v1-20261107/chat-sse.json --min-samples 100 --out results/synthetic-v1-identity-comparison.json
```

进程退出码为 **1（预期）**。同配置、同样本的数值比较为 pass，`billing_integrity=unknown_external_database_audit_required`、`production_readiness=synthetic_only_no_gateway_or_billing_capacity_evidence`、`capacity_verification=unverified_at_target_scale`。这不是两版本对照；降低样本门槛仅为工具自测，不能用于 1% 回归验收。真实网关比较额外要求基线、候选具有不同 run-id。

原始本地 JSON 位于忽略提交的 `results/synthetic-v1-20261107/`，比较结果为 `results/synthetic-v1-identity-comparison.json`。后续复现使用新目录，工具不会覆盖已有证据。完整真实基线、容量预算、故障注入及逐请求计费验收步骤见 [README.md](README.md)。

## v2 合成复现（2026-11-07 22:35:50–22:35:51，UTC+08:00）

为覆盖本轮实现，重新运行了：

```powershell
go run . selftest --out-dir results/synthetic-v2-20261107 --requests 32 --concurrency 4 --output-delay 15ms --tail-delay 5ms
```

六个本地假服务场景共 192 次请求，全部成功；每场景 32 次、最大在途 4。该运行只验证发生器和 SSE 语义测量，不能作为真实网关基线或容量结果。固定直方图给出的 P99 上界如下（毫秒）：

| 场景 | 成功/失败 | 成功 QPS | 响应头 P99 | 正文首字节 P99 | 语义 TTFT P99 | 完成 P99 | 发生器堆峰值（采样） | 协程峰值（采样） |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Chat SSE | 32 / 0 | 152.839 | 1.005 | 1.005 | 38.195 | 46.183 | 1,927,064 | 26 |
| Chat JSON | 32 / 0 | 241.416 | 17.941 | 17.941 | 17.941 | 17.941 | 4,005,656 | 26 |
| Completions SSE | 32 / 0 | 163.679 | 8.219 | 8.219 | 22.398 | 30.199 | 2,264,792 | 26 |
| Completions JSON | 32 / 0 | 232.760 | 19.767 | 19.767 | 19.767 | 19.767 | 2,299,720 | 26 |
| Responses SSE | 32 / 0 | 172.360 | 3.001 | 3.001 | 24.384 | 29.750 | 2,002,760 | 26 |
| Responses JSON | 32 / 0 | 214.311 | 25.943 | 25.943 | 25.943 | 25.943 | 4,043,864 | 26 |

本轮 `internal_upstream_ttft` 和 `displayed_ttft` 仍为 `not_measured`。未测真实网关、provider、余额/订阅/账单审计、PostgreSQL/Redis QPS/锁/连接池、Docker 镜像、Kubernetes/ACK、Pod/HPA/leader 故障注入，以及 10k/50k/100k/300k/500k 目标规模；容量验证仍为 `unverified_at_target_scale`，生产发布条件仍未满足。原始 v2 JSON 位于忽略提交的 `results/synthetic-v2-20261107/`。
