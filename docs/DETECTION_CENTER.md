# ModuRelay Provider Verification Engine

检测中心位于管理端现有 `/admin/detection-center` 页面和 `/api/v1/admin/detection-center` 路由下。它把一次检测拆成协议适配、能力探针、证据收集、来源分类、脱敏报告和历史存储几个边界，保留原有管理员权限和页面入口。

## 支持的输入

- OpenAI Chat Completions、Responses、两套独立流式探针、两套工具调用探针、两套结构化输出探针、Responses reasoning、Usage 和错误语义。
- Anthropic Messages、SSE、Tool Use、Structured Outputs、Adaptive Thinking、Citations、Prompt Caching、Context Management 和负向字段探针。
- Gemini Native，以及 OpenAI/Anthropic 兼容网关。
- Azure OpenAI v1 和旧版 deployment + `api-version` 路径。
- AWS Bedrock Runtime 的 InvokeModel / InvokeModelWithResponseStream、Converse / ConverseStream、Anthropic Messages 负载、Tool Use、Usage，以及 Bedrock Mantle 的 OpenAI 兼容路径。ConverseStream 同时校验 AWS EventStream CRC、增量事件和终止事件。
- API key、Bearer、Azure API key、Azure bearer、Bedrock API key 和 AWS SigV4。SigV4 请求使用现有 Bedrock signer；不会把 Secret Access Key 写入日志或报告。

模型列表发现只说明“列表可见”。真实推理探针单独判断“当前 Key 可调用”和“模型实际完成推理”。来源分类也单独判断：模型名、HTTP 200、Request ID、响应头、签名或协议行为都不能单独证明上游来源。

## 来源等级

| 等级 | 含义 |
| --- | --- |
| `verified_official` | 官方端点与协议一致，并且获得权威服务侧身份证据。当前可执行的服务侧路径是用户明确授权后用 AWS SigV4 调用 AWS STS `GetCallerIdentity`；STS 成功仍要求目标端点属于受信任的 AWS 官方域名。 |
| `endpoint_verified` | 历史报告兼容值；当前检测在缺少权威服务侧身份凭据时按 fail-closed 规则返回 `unable_to_confirm`。 |
| `compatible_unverified` | 协议或模型行为兼容，但目标来源不是官方域名或没有服务侧证明。 |
| `unable_to_confirm` | 证据不足、互相矛盾或检测失败，系统拒绝强行归因。 |

来源授权复选框只表示操作者允许执行可选的服务侧检查。授权本身不会提升等级。Azure、OpenAI、Anthropic 和 Bedrock API Key 在缺少资源侧/账户侧证明时不会被标记为 `verified_official`。

## 安全边界

- Base URL 必须是公开 HTTPS；userinfo、query、fragment、私网地址和重定向均被拒绝。
- 目标主机在请求前解析并固定 IP，连接阶段再次使用固定地址，降低 DNS rebinding 风险。
- 单次响应上限为 4 MiB；检测任务有超时、并发信号量和客户端取消传播。
- API Key、AWS Access Key、Secret、Session Token、Cookie 和 Bearer 值只存在于当前请求生命周期。历史报告只保存脱敏内容。
- 报告写入 PostgreSQL `detection_reports`，保存 JSONB 原始脱敏报告、摘要、规则版本和 SHA-256 完整性值。读取历史或导出前会重新校验完整性。
- 深度/来源模式在启动前校验预算下限；预算不足会返回 400，不会通过减少断言来“凑通过”。

## API 端点

- `POST /api/v1/admin/detection-center/discover`：发现协议和模型。
- `POST /api/v1/admin/detection-center/run`：执行标准、深度或来源模式检测。
- `GET /api/v1/admin/detection-center/history`：分页读取历史摘要，可按协议、模型和来源等级筛选。
- `GET /api/v1/admin/detection-center/history/:id`：读取经过完整性校验的脱敏报告。
- `GET /api/v1/admin/detection-center/history/:id/export?format=json|csv|md|pdf`：导出报告。
- `POST /api/v1/admin/detection-center/compare`：比较 2 至 5 份历史报告的探针状态和置信度。

PDF 导出是无外部依赖的单页文本 PDF；JSON、CSV 和 Markdown 包含相同的脱敏结论。所有格式都包含报告 ID、规则版本、协议、模型、来源等级和完整性 SHA-256。复制摘要只包含摘要字段，不复制凭证。

## 迁移和运行

迁移文件为 `backend/migrations/283_detection_reports.sql`，应用启动时由现有迁移 runner 执行。旧数据库没有检测历史时会自动创建表和索引；该迁移不改写既有业务数据。

管理员需要为深度或来源检测准备真实上游预算。缺少真实凭证时可以运行本地 Mock/对抗测试，但 Mock 结果不能被描述为官方 API 实测或生产来源证明。

## 已知限制

- 未提供真实 OpenAI、Anthropic、Azure、Gemini 或 AWS 凭证时，官方 API 实测状态为 `NOT RUN`。
- Bedrock Runtime 的模型目录需要账户侧目录权限，因此发现接口要求显式填写 Model ID；这不等价于模型列表失败。
- Bedrock Converse 与 ConverseStream 是否可用仍取决于模型、区域和账户授权；检测中心在不支持时报告 `Unavailable` 或 `Not Applicable`，不会把 InvokeModel 成功推断为 Converse 成功。
- Provider 可能因模型、区域、账户权限或 beta 版本返回 `Not Applicable`、`Unavailable` 或 `Inconclusive`。这些状态不会被折算为失败或成功。
- AWS STS 身份证明的是调用者身份；只有和受信任 AWS Bedrock 域名、协议及实际推理证据组合后，才可能得到官方来源结论。

## 标记基准集

`backend/internal/detection/benchmarks/cases.json` 是可重复运行的官方形状、兼容网关和对抗样本标签集。当前 12 个保留样本的合成基线为：Precision 100%、Recall 75%、False Positive Rate 0%、False Negative Rate 25%、Coverage 91.67%、Abstention Rate 8.33%。这组结果不代表真实云服务准确率，也没有达到任务要求的 99% 目标；真实标签和官方凭证缺失时，最终报告必须保持 `NOT RUN` 或 `无法确认`。
