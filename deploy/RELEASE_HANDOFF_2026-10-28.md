# 产品与运维交付说明：发票、Kubernetes 监控及私有 GHCR

整理日期：2026-10-28（Asia/Taipei）。交付分支：`hwlv-1028`。

本次更新修复历史充值与余额兑换的开票统计，完善监控刷新和 Pod 自动发现，并支持私有 GHCR 镜像的版本检查。

**代码交付和 CI 验证已经完成；本次没有执行生产镜像发布或生产部署。上线前仍需完成以下配置、数据库迁移核对及现场验收。**

## 1. 交付范围与提交记录

| 提交 | 内容 |
| --- | --- |
| `20c2f28da` | 发票额度、监控刷新与 Pod 发现、私有 GHCR 鉴权、部署说明及回归测试 |
| `046d6d13f` | 升级 Go HTML 解析相关漏洞依赖，解决前端 CI 内存不足 |
| `4e19c96f2` | 隔离计费内存测试，避免其他测试后台分配造成误报，保留原测试上限 |

功能代码基线 `4e19c96f2` 的两个工作流、共 7 个任务已全部通过：

- [CI](https://github.com/lien0219/modurelay/actions/runs/40630426605)：后端单元测试、集成测试、Go lint、部署脚本、发布辅助测试、前端构建及 Chromium 浏览器 E2E。
- [Security Scan](https://github.com/lien0219/modurelay/actions/runs/40630426575)：前后端安全扫描。

以上是该代码基线的验证记录；后续文档提交和 PR 合并结果的检查状态，以对应 GitHub Checks 为准。

本次功能发布版本号升级为 `0.4.10`（`backend/cmd/server/VERSION` 与 `deploy/IMAGE_VERSION` 保持对齐；最新 `main` 为 `e0216898b`，已有发布为 `v0.4.9`）；本文引用的 `0.4.3 → 0.4.8` SQL 文档是历史迁移范围说明，不是本次正式发版版本承诺。

## 2. 给产品的功能说明

| 原问题 | 本次处理结果 |
| --- | --- |
| 发票未计入历史充值和兑换 | 纳入历史有效余额充值、已使用的独立余额兑换；支付订单与其关联兑换码不会重复计算 |
| 刷新后页面跳回顶部 | 数据刷新时保留原有内容，减少页面高度变化；同页面筛选参数更新不再强制滚动到顶部 |
| namespace 等条件需要手填 | Kubernetes 监控根据应用部署身份确定范围，自动发现本服务 Pod，通过 Pod 下拉选择 |
| Pod CPU、内存没有数据 | 完善查询范围识别，补齐 Prometheus、cAdvisor、KSM、ServiceMonitor 与 RBAC 接入说明；需要运维完成采集配置 |
| 私有化后版本检查报 401 | 增加应用内部 GHCR 凭据支持，并显示明确的凭据不完整、鉴权失败及权限不足提示 |

### 2.1 已确认的开票口径

**到账额度（含赠送）＋独立余额兑换，按同数值人民币 1:1 开票。**

例如充值到账 800、独立余额兑换 200，在没有退款、负向调整及申请占用时，对应人民币 1,000 元可开票额度。平台额度即使以美元符号展示，也按上述已确认的业务规则使用同数值人民币开票，不按实时汇率换算。

- 免费余额兑换码也计入；订阅、并发类兑换不计入。
- 支付订单关联的兑换码不重复累计，其额度由支付订单状态决定。
- 退款、退款占用及负向余额兑换会影响可开票额度。
- 待处理、处理中、已开票申请占用额度；驳回或撤销后释放。单次申请最低仍为 300 元。
- 历史有效记录按新口径计算，不批量改写历史订单或已有发票金额。
- 当前账户余额不等于可开票额度。管理员审核时可查看支付订单及余额变动明细，核对充值、兑换和赠送来源。
- 已使用的余额兑换记录受到保护，不能通过删除等操作破坏开票来源。退款或负向兑换若与已占用的发票额度冲突，会被拦截；已开票记录需联系财务处理。

### 2.2 刷新与监控的验收边界

本次滚动修复针对页面内的数据刷新和同页面筛选更新，未新增浏览器 F5 或重新打开页面后的滚动位置持久化功能。

Pod 自动发现成功不等于 CPU/内存采集已接通；资源指标的现场验收必须同时检查第 4 节的采集链路。

## 3. 运维配置：私有 GHCR 版本检查

### 3.1 新增配置

私有 GHCR 包需要在应用运行环境同时提供：

```dotenv
UPDATE_GHCR_USERNAME=<令牌所属的 GitHub 用户名>
UPDATE_GHCR_TOKEN=<具有 read:packages 权限的 PAT classic>
```

所属账号必须有目标镜像包的读取权限；组织要求 SSO 时，需要为令牌授权 SSO。公开镜像可以两项都留空；只填写其中一项会提示配置不完整。

| 部署方式 | 配置位置和操作 |
| --- | --- |
| 生产 Docker Compose | 写入服务器部署目录的 `.env`；[生产模板](docker-compose.prod.yml) 已通过 `env_file: ./.env` 注入 |
| 其他仓库内 Compose 模板 | 使用本次更新后的模板，已增加两个变量的显式透传 |
| Kubernetes | 将两项放入 Secret，通过环境变量注入应用 Deployment；监控环境补丁不包含这两项 |

**先部署包含本次修复的程序，并重建应用容器或滚动更新 Pod，使环境变量生效。仅修改旧版本的 `.env` 不能补上鉴权能力。**

凭据仅保存在服务器或 Secret 中，不写入前端、镜像或 Git 仓库。

### 3.2 三类凭据用途不同

| 配置 | 用途 |
| --- | --- |
| 宿主机 `docker login` / Kubernetes `imagePullSecrets` | 供部署环境拉取私有镜像 |
| 应用 `UPDATE_GHCR_USERNAME`、`UPDATE_GHCR_TOKEN` | 供应用内部检查镜像版本、读取回退候选 |
| 应用 `UPDATE_GITHUB_TOKEN` | 供私有 GitHub Release 元数据及下载访问使用 |

宿主机登录成功不会自动给应用提供版本检查凭据；源码仓库和 GHCR 镜像包的可见性也需分别核对。

配置模板：[通用环境示例](.env.example)、[生产环境示例](production.env.example)。完整操作见 [生产部署说明的私有 GHCR 章节](PRODUCTION_CICD_CN.md#私有-ghcr-镜像的版本检查)。

## 4. 运维配置：Kubernetes 监控

### 4.1 应用身份及既有参数核对

下列主要是既有监控参数的部署核对，已有正确配置可继续使用：

| 配置 | 要求 |
| --- | --- |
| `OPS_MONITORING_MODE` | 明确使用 `kubernetes` 模式 |
| `OPS_MONITORING_CLUSTER_NAME` | 与应用、cAdvisor、KSM 实际采集样本的 `cluster` 一致 |
| `OPS_MONITORING_PROMETHEUS_URL` | 应用实际可访问的 Prometheus / Query 地址 |
| `OPS_METRICS_ENABLED` | `true` |
| `OPS_METRICS_TOKEN` | 经 Secret 注入，应用各副本一致，与 Prometheus 抓取配置一致 |
| `POD_NAME`、`POD_NAMESPACE`、`POD_UID` | 经 Downward API 注入，不写死 Pod 身份 |
| Pod 标签 | 保留 `app.kubernetes.io/name` 或 `app` 等稳定应用标签 |
| 应用 ServiceAccount | 确认实际使用的账号，以及集群内 token、CA 挂载 |

Prometheus 查询接口需要认证时，另配置 `OPS_MONITORING_BEARER_TOKEN`。

环境示例见 [monitoring-env-patch.yaml](kubernetes/monitoring-env-patch.yaml)。应用的 Pod 发现范围固定在其自身 namespace，不因 Events 的跨 namespace 配置而扩大。

### 4.2 CPU / 内存采集必须接通完整链路

需要 **应用实例指标 + kubelet `/metrics/cadvisor` + kube-state-metrics（KSM）**。

仅开启 Kubernetes 模式、只抓应用指标、只安装应用 ServiceMonitor，或只有 metrics-server，均不能完成这条链路。

| Prometheus 类型 | 接入方式 |
| --- | --- |
| 已有 Operator / kube-prometheus-stack | 使用 [ServiceMonitor 示例](kubernetes/monitoring-servicemonitor.yaml) 逐 Pod 抓 `/metrics/instance`，复用已有 cAdvisor、KSM 采集 |
| 普通 Prometheus | 将 [应用 jobs](prometheus.cluster.yml) 和 [资源 jobs](prometheus.kubernetes-resources.yml) 合并到现有 `scrape_configs`；无需 ServiceMonitor CRD |

同一目标选择一种接入方式，避免重复采集。共享指标 `/metrics` 保持单 Service 抓取，不能作为逐 Pod endpoint 重复采集。Operator 环境通过 `additionalScrapeConfigs` 接入该共享 job，具体格式见完整指南。

应用 ServiceMonitor 前，应核对 CRD、`release` 标签及 Prometheus 选择器、目标 namespace、Service selector 和端口。ServiceMonitor 所在 namespace 必须另有对应抓取 Token Secret，由运维同步相同的 `metrics-token`。

### 4.3 RBAC 分工

| 身份 | 权限 | 配置文件 |
| --- | --- | --- |
| 应用 ServiceAccount | 应用 namespace 的 core `pods`: `get,list` | [Pods RBAC](kubernetes/monitoring-pods-rbac.yaml) |
| 应用 ServiceAccount，开启 Events 时 | 应用 namespace 的 core `events`: `get,list` | [Events RBAC](kubernetes/monitoring-events-rbac.yaml)，已包含 Pods 权限，可替代上一项 |
| Prometheus ServiceAccount | 应用 namespace 的 core `services,endpoints,pods`、discovery.k8s.io `endpointslices`: `get,list,watch` | [Prometheus RBAC](kubernetes/monitoring-prometheus-rbac.yaml) |
| Prometheus，直接抓 kubelet 时 | 集群级 core `nodes`: `get,list,watch`；`nodes/metrics`: `get` | 同上文件的 ClusterRole / Binding |
| 新建受限 KSM 的 ServiceAccount | 应用 namespace 的 core `pods`、apps `deployments,replicasets`、autoscaling `horizontalpodautoscalers`: `list,watch` | [KSM RBAC](kubernetes/monitoring-kube-state-metrics-rbac.yaml) |
| Prometheus Operator | ServiceMonitor 及其引用 Secret 的读取权限 | 由现有 Operator 安装包维护 |

这些示例不创建 ServiceAccount，也不修改 Deployment 的 `serviceAccountName`，必须绑定实际账号。已有权限直接复用；不要把 Prometheus 或 Operator 权限授予应用。专用 KSM 权限只适用于文档中的受限采集参数，不应直接缩减现有全局 KSM 的权限。

### 4.4 现场容易遗漏的事项

- 替换示例中的 `default`、`monitoring`、`modurelay`、ServiceAccount 名称、Prometheus/KSM 地址及 `release` 标签。
- KSM、cAdvisor 和应用指标必须使用一致的实际 `cluster` 标签；仅设置 Prometheus `externalLabels` 不够。
- 建议 15 秒抓取，保留被监控对象的 `namespace/pod/uid/container/id` 等标签，核对 `honorLabels` 及 Operator 的 `overrideHonorLabels`。
- 保留 Pod 身份、创建时间及容器启动时间指标；新 Pod 的 CPU 可能需要经过默认 5 分钟查询窗口。
- Pod 未设置或未完整设置 Limit 时，使用率百分比为 Unknown 属于预期。需要包含 init、sidecar、Pod-level、overhead、resize 的有效 Limit 采样时，另开启 `OPS_MONITORING_KUBERNETES_RESOURCES_ENABLED=true`；它不是 CPU/内存用量采集开关。
- 需要 Kubernetes Events 时再开启 `OPS_MONITORING_KUBERNETES_EVENTS_ENABLED=true`，并授予对应权限。

完整配置、PromQL、权限检查和排错方法见 [Kubernetes 监控接入说明](KUBERNETES_MONITORING.md)；现场验收见 [集群监控说明](CLUSTER_MONITORING.md)。

## 5. 数据库与发布注意事项

### 5.1 新增迁移 282

[282_invoice_recharge_sources.sql](../backend/migrations/282_invoice_recharge_sources.sql) 在 `payment_orders.recharge_code` 上增加非空值部分索引 `idx_payment_orders_recharge_code`，用于识别关联支付订单的兑换码，避免重复计入额度。

- 应用启动时按迁移记录自动执行缺失迁移。
- 282 不新增表或字段，不改写历史充值及发票金额。
- **该迁移使用普通索引创建，大表执行期间可能阻塞写入。需评估数据量、安排迁移窗口，并准备可恢复的数据库备份。**
- 从较旧版本升级时，还需核对之前缺失的迁移，不能只关注 282。迁移范围见 [历史 SQL 变更说明及 282 补充](SQL_CHANGES_0.4.3_TO_0.4.8.md)。

上线后执行只读核对：

```sql
SELECT to_regclass('public.idx_payment_orders_recharge_code');
SELECT filename
FROM public.schema_migrations
WHERE filename = '282_invoice_recharge_sources.sql';
```

### 5.2 发布与回退

功能分支推送不会自动发布生产镜像。按现有流程合并、构建后，确认发布工作流成功，记录实际镜像 SHA / digest，再更新应用并验收。不要仅凭版本显示判断是否包含本次修复。

镜像回退不会回退数据库迁移或已经发生的业务数据，执行前需核对目标版本兼容性和备份。正式发布、版本标签及回退流程见 [生产 CI/CD 说明](PRODUCTION_CICD_CN.md)。

CI 增加的 **4 GiB Node 堆上限只作用于前端构建检查**，不代表生产服务新增了 4 GiB 内存要求。Go 漏洞依赖升级随新程序交付，不需要额外业务环境变量；计费内存测试隔离仅修改测试，不改变生产计费逻辑。

## 6. 上线验收清单

- [ ] 发布工作流成功，实际运行镜像与发布 SHA / digest 一致，应用健康检查通过。
- [ ] 数据库迁移 282 已记录成功，索引存在；较旧版本的其他缺失迁移也已核对。
- [ ] 历史充值、赠送及独立余额兑换按确认口径计入，同笔支付及关联兑换不重复统计。
- [ ] 退款、负向调整及发票申请占用的额度计算正确，已开票历史金额未被改写。
- [ ] 页面内数据刷新不再跳顶，namespace 自动确定，本服务 Pod 可下拉选择。
- [ ] 应用实例、KSM、工作节点 cAdvisor Targets 正常；CPU/内存指标及对象标签完整。
- [ ] 私有 GHCR 版本检查成功；错误凭据显示明确提示，不误报“已是最新版本”。
- [ ] 核对新 Pod CPU 窗口及未配置 Limit 的 Unknown 情况，避免误判为采集故障。
