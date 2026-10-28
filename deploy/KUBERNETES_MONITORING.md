# Kubernetes 监控接入：Pod 自动发现、CPU/内存、ServiceMonitor 与 RBAC

只开启 `OPS_MONITORING_MODE=kubernetes` 或只抓应用 `/metrics`，不会产生 Pod CPU/内存指标。完整链路需要 **应用实例指标 + kubelet/cAdvisor + kube-state-metrics（KSM）**。`kubectl top` 使用的 metrics-server 不能替代这条 Prometheus 链路。

以下示例统一使用应用 namespace `default`、应用 ServiceAccount `modurelay`、监控 namespace `monitoring`、Prometheus ServiceAccount `prometheus`、cluster 标签 `modurelay`。部署时按实际名称替换；不需要在页面反复填写这些部署常量。

## 1. 先配置应用身份和 Pod 自动发现

在现有 Deployment 上合并 [环境变量补丁](kubernetes/monitoring-env-patch.yaml)，确认容器名、Prometheus URL 和 Secret：

```sh
kubectl -n default patch deployment modurelay --type=strategic \
  --patch-file deploy/kubernetes/monitoring-env-patch.yaml
```

`POD_NAMESPACE`、`POD_NAME`、`POD_UID` 使用 Downward API；`OPS_MONITORING_CLUSTER_NAME` 必须与指标上的 `cluster` 一致。应用 ServiceAccount 需挂载标准集群内 token 和 CA。赋予 [当前 namespace 的 Pods 只读权限](kubernetes/monitoring-pods-rbac.yaml)，并确认 RoleBinding 绑定的是 Deployment **实际使用的** ServiceAccount；应用不需要读取所有 namespaces、nodes、Secrets 或创建 ServiceMonitor。

页面根据部署身份固定 namespace，并自动发现本服务 Pod；没有 KSM 时也能通过标准 Pods API / 应用抓取目标发现 Pod。Pod 发现独立于 `OPS_MONITORING_KUBERNETES_RESOURCES_ENABLED` 资源采样开关。应用用当前 Pod 的稳定 `app.kubernetes.io/name`（及已有的 `instance/component`）或 `app` 标签识别同服务 Pod；没有稳定标签时只匹配同一个 controller UID，不猜 Deployment 名。建议在 Deployment 的 Pod 模板中保留这些应用标签。

发现 Pod 成功不等于 CPU/内存采集已接通。`service` 采用实际应用 scrape 标签（本例 `modurelay-metrics`），不要用 `LOG_SERVICE_NAME=modurelay` 替代；Prometheus 不可用时不会凭日志服务名构造筛选值。

## 2. 选择已有 Prometheus 的接入方式

### 已有 Prometheus Operator / kube-prometheus-stack

先检查已有的 kubelet/cAdvisor 和 KSM Targets。已存在且正常的采集器直接复用，**不要再部署第二套 KSM 或对同一个目标新增重复 ServiceMonitor**。

应用的 `/metrics/instance` 需要独立的 [ServiceMonitor 示例](kubernetes/monitoring-servicemonitor.yaml)，前提是已安装 `monitoring.coreos.com` CRD：

```sh
kubectl -n default apply -f deploy/kubernetes/metrics-service.yaml
kubectl apply -f deploy/kubernetes/monitoring-servicemonitor.yaml
```

应用之前，调整 `metadata.labels.release` 以匹配 Prometheus 的 `spec.serviceMonitorSelector`；确认 `serviceMonitorNamespaceSelector` 选中 `monitoring`。ServiceMonitor 的 `namespaceSelector` 选中应用 namespace，`selector` 匹配 **Service 的标签**，`endpoints.port` 对应 Service 的 `metrics` 端口名。应用 Secret 中相同的 `metrics-token` 必须由部署方同步到 ServiceMonitor 所在的 `monitoring` namespace；Operator 读取它生成抓取配置，不是让应用读取跨 namespace Secret。不要把 token 写进 YAML 或 Git。

此 ServiceMonitor **只抓 `/metrics/instance`，会逐 Pod 抓取**；不要再启用普通配置里的 `modurelay-instance` job。共享 Gauge `/metrics` 仍使用 [应用配置](prometheus.cluster.yml) 的 `modurelay-cluster` 单 Service 静态目标，并通过现有 Operator 的 `additionalScrapeConfigs` 接入。该字段引用的 Secret 内容是 scrape job **列表**，只复制 `- job_name: modurelay-cluster` 这一项，不含顶层 `scrape_configs:`；token 文件需按 Prometheus 的 Secret 挂载路径调整。不要把 `/metrics` 作为第二个逐 Pod endpoint 加到 ServiceMonitor，否则共享 Gauge 会被重复采集。

已有的 **kubelet `/metrics/cadvisor` 和 KSM** ServiceMonitor 应确认：

- endpoint `interval: 15s`，`honorLabels: true`；保留被监控对象的 `namespace/pod/container`，不能让 exporter 所在的 namespace 或 Pod 名覆盖它们。Prometheus 的 `overrideHonorLabels: true` 会覆盖此设置，应检查最终生成配置和样本标签。
- 在两个 endpoint 的现有 `relabelings` 中追加下面的 cluster 标签。只设置 Prometheus `externalLabels` 不会给本地 PromQL 样本补上 `cluster`。
- kubelet 的路径是 `/metrics/cadvisor`，不是只有 `/metrics`；KSM 必须包含目标 namespace 的 Pods。指标白名单不能丢掉下一节列出的身份和创建时间指标。

```yaml
# 合并到现有 kubelet/cAdvisor 与 KSM ServiceMonitor 的相应 endpoints[]。
# 保留原有 port、path、TLS、鉴权和其他 relabelings。
interval: 15s
honorLabels: true
relabelings:
  - targetLabel: cluster
    replacement: modurelay
```

仅修改既有 ServiceMonitor，不会部署缺失的 exporter。若环境尚无 kubelet/KSM 接入，使用平台已支持的 kube-prometheus-stack 组件，或按下节配置普通 scrape jobs；同一目标二选一。ServiceMonitor 自身及 Secret 的读权限属于 **Operator 的 ServiceAccount**，采集目标的发现和访问权限属于 **Prometheus 的 ServiceAccount**，不要绑定给应用。Operator 安装所需权限由其安装包维护，参考 [Operator RBAC](https://prometheus-operator.dev/docs/platform/rbac/)；选择器和标签规则见 [Operator exporter 指南](https://github.com/prometheus-operator/prometheus-operator/blob/main/Documentation/user-guides/running-exporters.md)。

### 普通 Prometheus（无 Operator）

把 [应用双抓取 jobs](prometheus.cluster.yml) 和 [Kubernetes 资源 jobs](prometheus.kubernetes-resources.yml) 合并到现有 `scrape_configs` 列表，不要重复顶层 key，也不要覆盖已有配置。应用 job 的 token 文件需挂载到对应路径。此方式不需要 ServiceMonitor CRD。

资源配置假设已部署 KSM，指标 Service 地址为 `kube-state-metrics.monitoring.svc.cluster.local:8080`；按实际地址替换。需要专用最小权限 KSM 时，部署其官方发行版本，使用以下参数及 [namespace Role/RoleBinding](kubernetes/monitoring-kube-state-metrics-rbac.yaml)：

```yaml
args:
  - --namespaces=default
  - --resources=pods,replicasets,deployments,horizontalpodautoscalers
```

上述权限只适用于这些参数；不应缩减现有全局 KSM 的权限。KSM 的状态指标端口通常为 `8080`，`8081` 是自身 telemetry，不能混用。参数详见 [KSM 官方说明](https://github.com/kubernetes/kube-state-metrics/blob/main/docs/developer/cli-arguments.md)。

kubelet job 使用 node discovery，直接通过 HTTPS 抓各节点 `/metrics/cadvisor`。需网络可达 kubelet 端口、Webhook token authentication/authorization，以及能校验节点地址的 kubelet 服务端证书；若 CA 与 API server 不同，将正确 CA 挂载后修改 `tls_config.ca_file`。不要用 `insecure_skip_verify` 掩盖证书错误。该 job 需要 `nodes` 发现权限和 `nodes/metrics get`。如果平台只能通过 API server 的 `/api/v1/nodes/<node>/proxy/metrics/cadvisor` 访问，则另需 `nodes/proxy get`；本示例默认不授予它，因为该权限能访问更广的 kubelet API。依据：[Kubelet 认证与授权](https://kubernetes.io/docs/reference/access-authn-authz/kubelet-authn-authz/)。

## 3. RBAC 分工与检查

| 身份 | 范围 | 资源 / verbs | 用途与示例 |
| --- | --- | --- | --- |
| 应用 ServiceAccount | 应用 namespace | core `pods`: `get,list` | Pod 自动发现；可选有效 Limit 采样。[Pods RBAC](kubernetes/monitoring-pods-rbac.yaml) |
| 应用 ServiceAccount（可选） | 应用 namespace | core `events`: `get,list` | 仅启用 `OPS_MONITORING_KUBERNETES_EVENTS_ENABLED=true` 时需要。[兼容事件/资源 RBAC](kubernetes/monitoring-events-rbac.yaml) 同时包含 Pods 权限，可替代上一文件 |
| Prometheus ServiceAccount | 应用 namespace | core `services,endpoints,pods`；discovery.k8s.io `endpointslices`: `get,list,watch` | 发现应用实例。[Prometheus RBAC](kubernetes/monitoring-prometheus-rbac.yaml)；EndpointSlice 发现需对应权限 |
| Prometheus ServiceAccount（直接 kubelet job） | 集群 | core `nodes`: `get,list,watch`；`nodes/metrics`: `get` | node discovery 与 kubelet 指标；同上文件的 ClusterRole/Binding |
| 专用 KSM ServiceAccount | 应用 namespace | core `pods`；apps `deployments,replicasets`；autoscaling `horizontalpodautoscalers`: `list,watch` | 标准对象状态、身份、Limit、控制器关系。[KSM RBAC](kubernetes/monitoring-kube-state-metrics-rbac.yaml) |

这些示例绑定已存在的 ServiceAccount，不创建账号、不修改 Deployment 的 `serviceAccountName`。替换名称后，只应用实际需要的权限文件。若其他 ServiceMonitor 的目标位于 `monitoring` 或 `kube-system`，Prometheus 在那些 namespace 也需对应的 Service/Endpoints/EndpointSlice/Pods 发现权限；现有监控栈通常已提供，不要把本例的应用 namespace Role 当成全栈权限。

```sh
kubectl apply -f deploy/kubernetes/monitoring-pods-rbac.yaml
# 仅在 Prometheus 还没有这些权限时：
kubectl apply -f deploy/kubernetes/monitoring-prometheus-rbac.yaml
# 仅新建上述受限 KSM 时：
kubectl apply -f deploy/kubernetes/monitoring-kube-state-metrics-rbac.yaml
```

使用有相应权限的运维身份执行下面的只读检查；`--as` 检查本身要求操作者有 impersonate 权限：

```sh
kubectl auth can-i get pods -n default --as=system:serviceaccount:default:modurelay
kubectl auth can-i list pods -n default --as=system:serviceaccount:default:modurelay
kubectl auth can-i list endpoints -n default --as=system:serviceaccount:monitoring:prometheus
kubectl auth can-i list endpointslices.discovery.k8s.io -n default --as=system:serviceaccount:monitoring:prometheus
kubectl auth can-i list nodes --as=system:serviceaccount:monitoring:prometheus
kubectl auth can-i get nodes/metrics --as=system:serviceaccount:monitoring:prometheus
kubectl auth can-i list pods -n default --as=system:serviceaccount:monitoring:kube-state-metrics
```

CPU/内存**用量**来自 cAdvisor，不依赖应用读取 Pods 的资源采样开关。需要包含 init、sidecar、Pod-level、overhead 和 resize 的有效 Limit 时，另开启 `OPS_MONITORING_KUBERNETES_RESOURCES_ENABLED=true`；它与 Events 独立。未设置 Limit 或限额不完整时，百分比保持 Unknown，不能按节点总内存补出百分比。

## 4. 按实际数据逐层验收

在应用配置的同一 Prometheus / Query 地址执行以下 PromQL，将 cluster/namespace 替换为实际值。先确认 Targets 的应用实例、KSM、所有工作节点 cAdvisor 均为 UP，再检查指标：

```promql
up{job="modurelay-instance",cluster="modurelay",namespace="default"}
modurelay_instance_draining{cluster="modurelay",namespace="default"}
kube_pod_info{cluster="modurelay",namespace="default"}
kube_pod_created{cluster="modurelay",namespace="default"}
container_start_time_seconds{cluster="modurelay",namespace="default",container!="",container!="POD"}
container_cpu_usage_seconds_total{cluster="modurelay",namespace="default",container!="",container!="POD"}
container_memory_working_set_bytes{cluster="modurelay",namespace="default",container!="",container!="POD"}
kube_pod_container_info{cluster="modurelay",namespace="default"}
kube_pod_container_resource_limits{cluster="modurelay",namespace="default"}
```

CPU/内存查询会联合 `kube_pod_info`、`kube_pod_created`、`container_start_time_seconds`，以免同名 Pod 重建后混入旧 cgroup；这些指标与 `namespace/pod/uid/container/id` 标签不可随意裁剪。应用的 `modurelay_instance_draining` 用于本服务范围筛选，需要正确的 `service/cluster/namespace/pod` 标签。

| 现象 | 检查位置 |
| --- | --- |
| Pod 下拉为空 | Downward API 身份、当前应用 Pod 标签、应用 Pods RBAC；兜底 `up{job="modurelay-instance"}` 是否携带 namespace/pod/uid；页面错误提示 |
| Pod 能选，但 CPU/内存没有数据 | cAdvisor 与 KSM 缺一不可；检查上方身份/创建时间指标和 cluster 是否一致 |
| 去掉 `{cluster="..."}` 才有数据 | 给各来源的实际采集样本增加相同 cluster；仅 externalLabels 不够 |
| KSM namespace 变成 monitoring，业务 namespace 在 exported_namespace | 检查 honorLabels / overrideHonorLabels；修复目标标签与对象标签冲突 |
| 内存有值，新 Pod CPU 暂时为空 | CPU 需要至少两个样本，且新 Pod 创建后需经过完整查询窗口（默认 5m），避免跨 UID 计算 rate |
| 用量有值，百分比为空 | Pod Limit 未设置/不完整；或有效资源采样未启用、RBAC 拒绝、快照过期 |
| 指标间歇变 Unknown | 当前查询只接受 60 秒内新鲜样本，使用 15 秒抓取；60 秒抓取容易在边界丢点 |

完成配置后仍需在目标集群检查 TLS、网络策略、Operator 选择器、实际指标和资源标签。仓库示例及静态验证不能替代这些现场检查；完整验收见 [集群监控部署与验收](CLUSTER_MONITORING.md)。
