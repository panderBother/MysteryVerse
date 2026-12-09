# DQ-22 Provider Governance Decision Review

> 状态：PROPOSED，未批准
> 日期：2026-11-27
> 本文件只提供架构候选方案、取舍和推荐，不构成实施授权。

## DQ-22-01 Provider Registry

### 候选方案

| 方案 | 优点 | 缺点 |
| --- | --- | --- |
| A. 版本化静态 Registry | 可评审、可复现、无额外基础设施、易做 CI diff | 启用/禁用需要发布配置 |
| B. Database Registry + active pointer | 可热切换、可审计历史 | 增加 DB/Admin API/权限与缓存复杂度 |
| C. 运行时动态插件/远程发现 | 扩展快 | 供应链、代码执行和版本漂移风险过高 |

### 推荐

采用 **A 作为 MVP，预留 B**：

- Provider、Model、Capability、Route Policy 进入版本化 Registry。
- Runtime 只加载与当前 Commit/配置一起评审的条目。
- Provider/Model 不允许任意字符串直接进入模型请求。
- Provider Adapter 只能来自代码审查过的 built-in adapter 集合。
- 后续如需热启用/禁用，再通过 B 增加 Active Pointer，不改变 Registry Schema。

Provider 能力描述至少包括：

- Provider ID、Adapter、Endpoint Authority。
- Model Key、上下文窗口、最大输出。
- JSON Object/JSON Schema、Streaming、Tool support。
- 数据区域、可用环境、Sensitivity Allowlist。
- 成本币种/价格版本、并发和速率等级。

风险：

- 静态 Registry 更新依赖发布流程。
- Provider 自报能力不可信，能力必须由平台维护和测试。

依赖：

- DQ-18 Registry 治理原则。
- DQ-22 批准。

## DQ-22-02 Credential Governance

### 候选方案

| 方案 | 优点 | 缺点 |
| --- | --- | --- |
| A. 环境变量 `SecretStr` | 本地简单 | 无引用、轮换、撤销和细粒度权限 |
| B. KMS/Secret Manager Secret Reference | 生产可审计、可轮换 | 需要真实 KMS 部署与网络依赖 |
| C. 配置文件加密 | 无外部依赖 | 密钥再托管问题、轮换困难 |

### 推荐

采用 **B 作为生产候选，A 仅保留本地/测试**：

- Registry 只保存 `credential_ref`，不保存 Secret Value。
- Provider Key 按 `environment + provider + purpose` 分域。
- Runtime 通过统一 Secret Provider 解析引用。
- Key 有版本、状态、创建/轮换/撤销时间和访问审计。
- 日志和响应只允许记录 Key Reference/Key ID，不记录 Secret。
- Production KMS 当前 `NOT VERIFIED`；批准 DQ-22 不等于生产 KMS 已验证。

## DQ-22-03 Model Routing

### 候选方案

| 方案 | 优点 | 缺点 |
| --- | --- | --- |
| A. 服务端版本化 Route Policy | 可审计、可回归、可限制成本 | 策略维护成本 |
| B. 按请求自由指定 Provider/Model | 灵活 | 越权、成本失控、Schema 漂移 |
| C. LLM 动态路由 | 潜在自适应 | 不可预测、难审计、容易形成隐式权限 |

### 推荐

采用 **A**：

- Go/Python 调用方只提供 `task_type + quality profile`，不能指定任意模型。
- Route Policy 将任务映射到 allowlist 候选模型。
- 用户不直接选择模型；如未来提供选项，也只能选择已批准 profile。
- 每条 Route Policy 有 `route_key + version`，Run/Step 记录实际版本。
- Fallback 默认关闭；启用时最多一个候选，且必须通过相同输出 Schema fixture。
- 不允许跨数据区域 fallback，不允许 fallback 到 D3/D4 不允许的 Provider。

## DQ-22-04 Budget and Quota

### 候选方案

| 方案 | 优点 | 缺点 |
| --- | --- | --- |
| A. Run 级硬预算 + Provider 全局速率 | 风险可控、实现直接 | 用户/房间公平性有限 |
| B. 多层用户/房间/租户预算 | 公平和运营能力强 | 需要额外配额服务与数据模型 |
| C. 事后仅统计费用 | 实现简单 | 无法阻止超支 |

### 推荐

MVP 采用 **A，逐步增加 B**：

- 每次 Run 限制最大输入 Token、输出 Token、总调用次数、总费用和总时长。
- 预算检查在调用前执行，调用后再次结算。
- Provider 有全局并发和速率上限。
- 429 尊重 Retry-After；不得无限重试。
- 预算耗尽返回稳定 `BUDGET_EXHAUSTED`/`QUOTA_EXCEEDED`，不伪造成功。
- 用户、房间、租户配额需要单独批准数据模型与 Go ownership。

## DQ-22-05 Data Governance

### 推荐矩阵

| 数据级别 | 真实 Provider 默认 | 条件 |
| --- | --- | --- |
| D0 | 允许 | Provider/Region 已批准 |
| D1 | 条件允许 | Go 授权 Context + Provider policy |
| D2 | 默认禁止 | DQ-15/ADR-008 与 Provider policy 明确批准 |
| D3 | 禁止 | 需要独立高风险批准和专有处理 |
| D4 | 禁止 | 不允许发送到第三方模型 |

政策要求：

- Provider 有明确 Region、跨境、保留、训练/再使用政策。
- D3/D4 不得因 `allow_restricted_model_context=true` 自动获准。
- Prompt/Completion 不进入普通日志；只存 Hash/摘要/Usage。
- 原始 Prompt/Completion 的持久化必须独立批准。
- 删除和保留周期与 DQ-21 Audit/Usage 关联。

## DQ-22-06 Failure Governance

### 推荐

- 只重试明确的 retryable failure：timeout、429、5xx、暂时网络错误。
- 4xx 参数/安全/数据策略错误不重试。
- Retry 有上限、deadline、backoff、jitter 和 Retry-After。
- Circuit Breaker 按 Provider + Model + Region 维度。
- Fallback 只进入预注册兼容候选，默认不启用。
- Fallback 不得改变 task output Schema，不得越过数据区域。
- 所有失败保留 Provider/Model/Route/Reason Category，不记录供应商原文。

## DQ-22-07 Observability and Audit

### 推荐关联键

```text
request_id
trace_id
run_id
step_id
provider_id
model_key
route_key
route_version
credential_ref
```

持久化内容：

- Provider/Model、Route Version。
- Input/Output/Cached/Reasoning Token。
- Cost Amount/Currency、Pricing Version。
- 首 Token/总耗时、调用状态、稳定错误码。
- Provider Request ID（如供应商提供）。

禁止：

- Prompt、Completion、完整 Context。
- API Key/Token。
- 私密剧本或线索正文。

`llm_usage_records` 目前只在数据库设计文档中存在，迁移和 Runtime 写入尚未实现，
必须作为 DQ-22 实施前置项。

## Candidate ADR Structure

如负责人批准，建议建立 `ADR-011-provider-governance.md`，包含：

1. Registry authority and lifecycle。
2. Credential reference and KMS boundary。
3. Route Policy and user selection boundary。
4. Budget/quota scopes。
5. D0-D4 outbound matrix and regions。
6. Retry/circuit/fallback limits。
7. Usage/audit persistence and linkage to DQ-21。

本文件不创建或批准 ADR-011。

## Phase 1 Detailed Review

Task 17 已将第一阶段原子决策展开：

- `docs/architecture/DQ-22-PHASE-1-REGISTRY-REVIEW.md`
- `docs/architecture/DQ-22-PHASE-1-ADAPTER-REVIEW.md`
- `docs/architecture/DQ-22-PHASE-1-CREDENTIAL-REVIEW.md`
- `docs/architecture/DQ-22-PHASE-1-APPROVAL.md`
- `docs/architecture/DQ-22-PHASE-1-DEPENDENCIES.md`

Phase 1 仍为 `PROPOSED / AWAITING OWNER APPROVAL`。
