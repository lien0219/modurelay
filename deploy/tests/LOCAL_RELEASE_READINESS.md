# 本地发布前演练

这套检查可以在 Docker Desktop / 本地 Linux 完成，不要求修改版本号、推送镜像或访问生产数据。通过表示**候选代码和本地运行路径已验证**，不是目标机房容量或自动故障切换签收。

## 制品与自动化检查

1. 用实际 Dockerfile 构建临时标签，例如 `docker buildx build --load --platform linux/amd64 -t modurelay-local/precheck:<run-id> .`。以镜像 ID / digest 记录结果，不把工作区改动归到旧 Git 标签。验证 `/app/sub2api --version`、`psql --version`、`pg_dump --version` 和镜像内资源。
2. `python3 deploy/tests/docker-build-context-test.py` 通过 BuildKit 检查必要源文件、合成测试产物和嵌套 `.env` 的边界。测试通过不代表整个任意工作区都可以包含密钥；构建源内仍不要放真实凭据。
3. 在 `backend/` 运行 `go test -tags=unit ./...`、`go test -tags=integration ./...`、`go vet -tags=unit ./...` 和 `golangci-lint run ./...`。集成测试使用 Docker；另给 `MODURELAY_MONITORING_TEST_DSN` 指定临时 PostgreSQL，确认计费、迁移和准入用例**确实运行**。CI 与本地对 `SKIP` 均应保留原因，不以进程退出 0 代替覆盖确认。
4. 跑 `deploy/loadtest/` 的 `go test -race ./...`，以及主前端的 lint、typecheck、build、Vitest。Infinite Canvas 先跑独立构建及浏览器测试，再用 `VITE_MODURELAY_INTEGRATION=true` 构建并以 `E2E_EXPECT_MODURELAY_PROXY=true` 运行视频生命周期浏览器用例。后者验证请求走应用代理且应用会话与供应商授权分开，供应商调用为受控模拟。
5. 用 CI 对应平台运行 `deploy/tests/` 的 Compose、资源和退出预算检查及 release-helper 测试。`apple-container-test.sh` 需要 macOS；本机 Windows/Linux 不能替代该平台验收。

## 运行与故障矩阵

每次创建唯一的 Compose project、kind 名称、kubeconfig、测试网络/数据库和临时 Key。只对通过镜像/标签/上下文确认的模拟资源操作，不读取当前线上环境的 `.env`，也不连接真实上游。

| 场景 | 验收内容 |
|---|---|
| 单机 default Compose | 旧版本准备一份账本 → 候选应用迁移 → 停流回退 → 再升级。保留同一测试卷及认证配置；每次启动核对健康、内置页面、未鉴权拒绝、低并发 SSE 终止事件和账本。回退演练**不适用**于已绑定严格集群 profile 的主库。 |
| PostgreSQL 备份恢复 | 用候选镜像自带 `pg_dump` 导出，恢复到单独的测试库，按请求和 API Key 核对余额、用量、去重凭证和未结项。不能清新表模拟回退。 |
| 多节点滚动 | 两个副本接入后启动已出首包的长流，同时通过 Service 发短请求。记录新版本 Ready、旧流结束和旧配额归还三个独立条件。`kubectl rollout status` 成功不代表旧进程或其配额已完全退出。 |
| 节点强停 | 分开记录故障摘流时间、存活副本成功数、故障副本断流数及恢复后探测。仅在确认旧进程已隔离、可区分同一 Pod UID 的新旧 grant ID 时才可回收该条准入配额；**未知计费预留不可随之释放**。 |
| PostgreSQL 主备切换 | 分别测计划与突停，先验证复制并记录旧主停止、已确认 WAL 在候选主库、写入口唯一。无主时不可继续接入新的付费写请求。确认已持久但未消费的任务在新主上只产生一次结算，不靠人工重放扣费。 |
| Redis 暂停及恢复 | 注入故障后先观察依赖确实不可用，记录新请求拒绝/超时，验证已确认账务和预留不丢不重，恢复后实测业务请求。暂停单个主节点不等于验证 Redis 自动选主。 |

压测用受控 SSE 上游，不以 HTTP 200 代替语义输出与终止事件。`--audit-log` 的 `billing_correlation_id` 和 `gateway_request_id` 分别关联计费和预留。覆核所有成功请求只对应一笔用量与扣费凭证、拒绝未扣费、持久队列能排空；故障未决项单列并保留。发生无法解释的资金差异时立即中止后续升压。

## 留存结果

每个场景分别记录 `PASS`、`FAIL`、`SKIP` 或 `NOT RUN`，附候选镜像摘要、运行命令、负载与采样时间、客户端结果、独立账务核对和剩余问题。只有单机数据及服务恢复证明时，不对节点失联时延、云入口或生产数据库 RPO/RTO 下结论。部署切换见 [K8s 示例](../kubernetes/app/README.md)；更大规模验证见 [容量验收方案](../loadtest/BILLING_CAPACITY_ROLLOUT.md)。
