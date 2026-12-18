# ModuRelay 应用部署：从单实例到 Kubernetes / 多主机集群

两个 profile 使用**同一镜像、同一 PostgreSQL 账本和同一业务代码**。不要通过副本数自动切换，也不要用 `RUN_MODE=simple` 作为低并发方案（会改变计费行为）。示例数值是冷启动/小流量联调起点，不是 40 万／6 万容量承诺。

| 选择 | 使用场景 | 默认行为 |
| --- | --- | --- |
| 原 Docker Compose / `app/base` | 单机、小流量或现有兼容部署 | 不启用全站持久配额及 311 灰度；保留正常标准计费。K8s base 默认 1 Pod。 |
| `app/cluster` / 外部依赖 + `DEPLOYMENT_PROFILE=cluster` | 需要多实例排空和全站预算保护 | 共享可写 PostgreSQL、共享 Redis；严格余额预留、已支持的持久结算、准入切分和实例指标同时开启。默认 3 Pod。缩到一个 Pod 仍使用此 profile。 |

`cluster` 是部署契约，不会让 311 覆盖尚未支持的订阅、Key/平台限额、媒体或 WebSocket 等路径。具体范围见 [账务和容量验收](../../loadtest/BILLING_CAPACITY_ROLLOUT.md)。
为已授权保留租户验收时可分别灰度批量余额准入（`BILLING_INFLIGHT_RESERVATION_RESERVED_USER_BATCH_ENABLED`）和 Redis 用户槽合批（`GATEWAY_ADMISSION_RESERVED_USER_SLOT_BATCH_ENABLED`），均默认关闭。两者不改变全站配额、原用户上限或账本，不能替代目标 Redis、数据库和上游容量验证。

不想维护专用用户 ID 的部署，可分别灰度**自适应合批**和**共享高并发容量**；这些是可选的、默认关闭的设置，不改变普通模式。变量、边界和回退见[运行手册](../../loadtest/BILLING_CAPACITY_ROLLOUT.md#不绑定用户-id-的集群调度)。本节的基础样例不自动开启它们。

## 部署顺序

1. **选定依赖与镜像。** 使用包含迁移 310–313 的构建，在 `base/kustomization.yaml` 填写实际镜像和 digest。两个模板默认使用不可解析的占位地址。在部署 overlay 中根据 `base/runtime.env.example` 设置数据库主库入口、数据库名、Redis、应用 URL、实际可信代理 CIDR（不信任任意公网来源）和允许的上游域名。Redis 可用共享的 standalone 主入口或 `REDIS_MODE=cluster`；后者必须使用 DB 0，所有 Pod 能访问发现到的节点。生产库推荐 `verify-full`，私有 CA 要挂载到应用和 Bootstrap Job 并配置 `PGSSLROOTCERT`；Redis TLS 使用可被容器信任、与节点地址匹配的服务端证书。不能把报表副本入口当主库，也不能用 transaction pooling 替代 session 锁连接。
2. **通过现有 Secret 管理流程提供密钥。** 同一命名空间创建 `modurelay-runtime`，包含 `DATABASE_PASSWORD`、`REDIS_PASSWORD`、`JWT_SECRET`、`TOTP_ENCRYPTION_KEY`；集群另需 `modurelay-monitoring` 的 `metrics-token`。有 Redis ACL 用户名时配置 `REDIS_USERNAME`。迁移现有环境须沿用现有 TOTP/加密材料及数据库中的 JWT（启动仍遵循数据库已有 JWT）；不要在切换时生成替代密钥或假设改 Secret 即完成轮换。使用版本化 Secret 或经过审计的滚动流程，环境变量不会自动更新已经运行的进程。
3. **初始化新站点或排空旧站点。** 空库先准备数据库、`modurelay-bootstrap-db` ConfigMap（Job 中列出的可写库连接参数）和独立的 `modurelay-initial-admin` Secret（`ADMIN_EMAIL`、`ADMIN_PASSWORD`），用 [Bootstrap Job 示例](bootstrap-job.example.yaml) 启动 `-bootstrap-db`，镜像和证书与应用一致。Job 成功后从常驻部署移除一次性管理员凭据；工作负载本身不运行安装向导，不持有初始密码。已有库升级无需执行建站 Job。**首次启用 cluster 模式必须先隔离旧入口、排空并停止同一资金范围的旧实例，核对未结项，不能滚动混用旧版、新版 default、cluster。**
4. **先渲染再发布。** 本地可执行以下命令，均不访问目标集群。检查 ConfigMap 哈希引用、资源、探针、Secret 引用和预算，再经部署审批选择一个 profile 发布；不要在同一命名空间同时应用两套相同名称资源，也不要给同一站点在另一命名空间留一个未保护的入口。

   ```sh
   kubectl kustomize deploy/kubernetes/app/base
   kubectl kustomize deploy/kubernetes/app/cluster
   ```

5. **接入站点入口和监控。** 模板只创建 `ClusterIP`，不自动开放公网、创建云负载均衡器或安装控制器。按目标 Ingress/Gateway/LB 设置 TLS、SSE 禁缓冲、WebSocket 升级、流空闲超时/最大请求时长及连接排空，和应用 keepalive/排空预算联调。对可能已发送给上游的有副作用请求，不允许代理自动跨 Pod 重放。公网不转发 `/metrics`、`/metrics/instance`，实例指标走带鉴权的 Pod 抓取。跨节点/可用区部署后检查实际放置：示例拓扑分散是优先调度，不保证分散或独立故障域。需要 Kubernetes API 资源采集时另行配置最小 RBAC，模板默认不挂 API token。

默认 `/app/data` 是有界、Pod 本地临时目录；由 Secret 和共享数据库承担核心站点状态，不能用该目录保存唯一的插件包、备份、业务文件、签名材料等。启用依赖本地文件的功能前设计其专用持久存储/备份和多副本同步方案，不能假设容器本地文件会在各 Pod 间复制。

已接入外部依赖的多主机 Compose 可用 `docker-compose.standalone.yml`；将镜像、profile、两类配额、计费、连接池和 Secret 同步下发到每个实例。完成建站后设 `SKIP_SETUP=true`，使用相同 writer/Redis，向负载均衡注册 `/ready` 并保留停止宽限。不要把各自带独立 PG/Redis 的 Compose 堆叠成一个站点。

## 滚动、缩容、故障

- 默认 `maxSurge=1`、`maxUnavailable=0`；`/ready` 负责接流，`/health` 负责存活。960 秒停止宽限覆盖默认应用的 945 秒预算。新 Pod 启动会验证 Redis（Cluster 检查各发现的主节点）并向 writer 申请配额；只有成功后才开放监听。不把共享依赖探测变成每个 Pod 的持续 liveness 查询。暂时没有未分配槽位时启动在有限时间内等待，其它真正错误不会无限重试；等待不等于容量，也不会回收旧配额。
- 滚动的 terminating Pod 仍可占用资源和配额。将稳态、surge、**可能同时排空的实例数**、故障替换余量分别预算；不能把 `replicas + maxSurge` 当物理上界。PDB 只约束受支持的自愿驱逐，不会预防节点失联、直接删 Pod 或负载均衡抖动。示例多出一份排空、一份故障恢复配额，只代表该情形的余量；并发多次滚动、排空慢或更多实例失联时仍会等待。不要为了让滚动继续就放松账务/准入策略。
- `313` 在第一次成功分配 cluster 配额时固定 writer 的最低部署 profile；即使所有配额已归还，**实现该检查的二进制**也无法用 default 重新对该 writer 接流。它不能隔离早已在服务的进程或旧版镜像。迁移以后禁止直接回退到不识别 pin 的镜像；需要下线此保护时做独立维护变更，先停新流量、排空并核对账务，不能通过删策略行、清 Redis 或用 TTL 回退。
- 需要停止/降级结算发布时，先阻断新请求，保持现有受保护实例运行，等在途和可结算队列排空并核对未结项。接流用 cluster profile 不允许改成 `drain_only` 或关闭严格预留；不要用一个不受保护的实例接管流量。
- 未知退出、强制终止、主库提交结果未知后保留领额。在管理员确认原进程及其入口已被 fencing（不能再提供服务）、检查 UID 与 grant ID 并完成影响核对前不可回收。不要以 Pod API 对象不存在、超时、Redis 键过期作为独占证明；准入配额也不是资金预留。已确认的数据库变更和去重记录要保留，**失效切换/PITR 必须评估旧主隔离和 WAL 丢失窗口**，无法证明时先暂停付费流量。
- 降低同一站点用量时直接减少 replicas 或下调每 Pod 配额的后续配置，**保留 cluster profile 和同一资金机制**。改变全站额度或保留租户身份时，如有活动配额，新值会被拒绝，需安排排空切换；仅普通单机安装可一直走 default。无 HPA 默认。自建 HPA 时最大副本数也必须受 DB/Redis/节点/配额上限约束，并按降载场景验证，CPU 不是 SSE、结算压力或租户热键的充分信号。

参考：[Kubernetes Deployment](https://kubernetes.io/docs/concepts/workloads/controllers/deployment/)、[Pod 终止流程](https://kubernetes.io/docs/concepts/workloads/pods/pod-lifecycle/#pod-termination-flow)、[PodDisruptionBudget](https://kubernetes.io/docs/tasks/run-application/configure-pdb/)。

本机 Docker 可先执行[发布前演练清单](../../tests/LOCAL_RELEASE_READINESS.md)，分别记录镜像、升级回退、故障恢复和账务结果。

## 超大并发规划和验收

- **接流额度不是在途。** 如果同一窗口目标是 400,000 总量（含 60,000 热点用户），以至少 340,000 普通请求 + 60,000 热点请求作为验收下限；要再容忍一 Pod 故障，就要求故障状态剩余的**可接流** Pod 满足两个独立门槛。示例 `reserved_user_id=0`，生效之前需指定已授权真实用户；不借用普通租户池。真实预留容量按 client/ingress 分流比例和最不均衡 Pod 验证，调整 LB 的长流策略，不用严格的按 Key/IP 固定到同一 Pod 抵消水平伸缩。
- **分别算连接数、RPS 和结算 TPS。** 给首包、完成速率、时长分布、最大等待、错误预算分别定 SLO；例如均值为 30 秒时，400,000 在途约需 13,333 完成/秒，60,000 约需 2,000 完成/秒，仅为估算。FD、入口配额、实测 Go 堆与连接内存、节点 conntrack 和出网端口、上游账号与模型配额均需高于实测需求，并留故障和滚动余量。
- **PostgreSQL**：每个启动或未退出 Pod 估算 `DATABASE_MAX_OPEN_CONNS + 16（锁池）+ billing_background 上限（默认 2，最多 4）`，再乘运行/等待/终止中的峰值实例数，另计运维、迁移 Job 与其它服务；独立报表池另算，副本回退需测主库负载。8 个 `billing_settlement` 写连接从示例的 24 个内切分，不再相加。 配置保留租户时，该池至少为 `BILLING_DURABLE_USAGE_SETTLEMENT_WORKERS + 3`，给发布隔离保留两个有界写入通道和一个健康检查连接；示例的 8 个连接满足此下限。示例算 6 个同时连接的实例，writer 上限预算是 6×42=252，**还没**包含运维余量；实际超额启动的 Pod 即使没领到配额也可能已经连接依赖。优先通过测量与压测降低每 Pod 池上限，而不是随副本线性增大池。
- **Redis**：cluster profile 下命令连接池每 Pod、每 Redis 节点受 `REDIS_POOL_SIZE` 硬上限，停留等待受 `REDIS_POOL_TIMEOUT_MS` 约束；还需计入订阅、发现等额外连接、后备容量和发生器/监控。`REDIS_SHARD_API_KEY_CONCURRENCY_STATS` 可单独灰度分散仅用于展示的 API Key 统计写入，须先升级所有统计读端；用户／账号／Live 限额没有因这项优化而分片。**单用户并发槽、余额及结算仍有热点**。逐步测量热点发起 TPS、429、对普通用户 TTFT/P99 的影响、主库/WAL 和结算队列；不能用加大等待队列换并发数字。
- **验收**：先用低流量验证同一账本、由 Pod 接流到真实持久结算；再测单 Pod、滚动、节点丢失、Redis/主库切换、结算积压等。最后在隔离的目标规格集群按 [验收方案](../../loadtest/BILLING_CAPACITY_ROLLOUT.md) 同窗口合计独立 cohort 的 `sse_overlap`，同时证明普通用户和热点用户在整个稳态保持期分别达标。已排队、纯心跳、空闲 WebSocket、配额和预置记录不计。真实上游限额验证和平台受控上游验证分别报结果；金额差异、重复扣费或不明记录不可用重试抹平。
