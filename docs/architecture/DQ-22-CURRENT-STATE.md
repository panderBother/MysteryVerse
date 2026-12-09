# DQ-22 Provider Governance Current State

> 日期：2026-11-27
> 仓库基线：`562e7330154f241f879aeb152b9c511afdf3d4c2`
> DQ-21：IMPLEMENTED / HOSTED-CI VERIFIED（Run `45968540075`）
> DQ-22：PROPOSED
> 本文件是审计记录，不是 DQ-22 批准或生产验证。
>
> 当前逐项 Owner Approval 入口：
> `docs/architecture/decisions/DQ-22-APPROVAL-REVIEW.md`。所有实际原子项仍为
> `PENDING`。

## 1. 审计范围

已检查：

- `ai_service/src/mysteryverse_ai/providers/`
- `ai_service/src/mysteryverse_ai/config.py`
- `ai_service/src/mysteryverse_ai/agent_runtime/`
- `ai_service/src/mysteryverse_ai/context/builder.py`
- `ai_service/src/mysteryverse_ai/observability/`
- `ai_service/src/mysteryverse_ai/persistence/`
- `ai_service/tests/test_providers.py`
- `ai_service/tests/test_agent_runtime.py`
- `ai_service/tests/test_context_memory.py`
- `ai_service/tests/test_config.py`
- `packages/contracts/json-schema/mysteryverse.schema.json`
- `docs/DATABASE_DESIGN.md`
- `docs/architecture/gate-ai-checklist.md`
- DQ/ADR 决策文档和 Task 12–15 验证报告

## 2. 现有实现

### 2.1 Provider 抽象

`ai_service/src/mysteryverse_ai/providers/models.py` 定义：

- `ModelProvider`：异步 `generate` 与 `stream` 接口。
- `ProviderRouter`：Runtime 依赖的最小调用接口。
- `ModelRequest`、`ProviderResult`、`ProviderUsage`、`ProviderError`。

当前 Provider 实现：

| 实现 | 能力 | 限制 |
| --- | --- | --- |
| `MockProvider` | 确定性回复、可控错误/延迟/Usage、流式片段 | 仅测试/本地 |
| `OpenAICompatibleProvider` | `/chat/completions` 非流式与 SSE 流、Token Usage、HTTP 错误分类 | 仅 HTTP MockTransport 验证，无真实供应商合同 |
| `RetryingProvider` | 有限次数指数退避重试 | 无 jitter、Retry-After、熔断、fallback |

`providers/factory.py` 只按 `model_provider` 选择这两个 Provider，并包装一层
`RetryingProvider`。

### 2.2 配置与凭据

`Settings` 当前包含：

- `model_provider`：只允许 `mock|openai_compatible`。
- 单一 `model_name`。
- `model_base_url`。
- `model_api_key: SecretStr | None`。
- `model_timeout_ms`、`model_max_retries`、`model_retry_backoff_ms`。
- `allow_restricted_model_context`，默认 `false`。

当前能力：

- API Key 不进入日志或生成类型。
- 开发环境可由环境变量注入。
- `openai_compatible` 启动时要求 API Key。

当前缺口：

- 没有 Provider/Model Registry。
- 没有凭据引用 ID 或生产 KMS 注入。
- 没有 Provider Key 作用域、轮换、撤销和访问审计。
- 没有模型白名单；`model_name` 是单一自由字符串配置。

### 2.3 Runtime 调用边界

`AgentRuntime` 通过 `ProviderRouter.generate` 发起推理：

- 输入来自 Go 已授权的 `AgentRequest` 与 Context Builder。
- 输出必须随后经过任务级输出 Schema 校验。
- Provider 返回内容不会直接修改 Go 权威状态。
- Runtime 累计 `AgentUsage` 并生成 model/tool/validate Trace Step。

当前 Provider 请求由 Runtime 构造，没有从浏览器传入模型选择字段。

### 2.4 数据敏感度

`ContextBuilder` 默认过滤 `D3/D4`：

- D3/D4 `recent_messages` 不送入模型。
- 只有显式 `allow_restricted_model_context=true` 才允许。
- 该配置不是 DQ-15、ADR-008 或私密内容政策的批准。

当前尚未实现：

- Provider 级 D0-D4 外发矩阵。
- 数据区域和跨境策略。
- Provider 数据保留/训练政策配置。
- Prompt/Completion 保留和删除策略。

### 2.5 预算、超时与故障

当前已有：

- `timeout_ms` 单次 Provider 调用。
- Parent `budget_ms` 参与调用 timeout。
- 有限 `max_retries` 和固定指数退避。
- 429/5xx 被标为 retryable。
- Runtime `max_steps` 限制循环。
- Provider Timeout/Unavailable 会转为 Agent failed/timeout 响应。

当前缺失：

- 单 Run 输入/输出 Token 总预算。
- 成本预算和价格表。
- 调用次数、并发限制、用户/房间/系统配额。
- 429 Retry-After 感知。
- Retry jitter。
- Circuit Breaker。
- 有限 fallback 和跨 Provider 兼容检查。
- 预算耗尽专用状态与 Go 错误映射。

### 2.6 Usage 与审计

当前能记录：

- Trace Step 的 model name、Token、耗时、状态和错误码。
- 最终 `AgentUsage.input_tokens/output_tokens/cost_usd`。
- `cost_usd` 字段存在，但 Provider 不计算价格/费用。
- DQ-21 MySQL Step execution metadata 可保存 model name 与 Token。

当前缺口：

- `DATABASE_DESIGN.md` 设计了 `llm_usage_records`，但
  `00009_ai_runtime_persistence.sql` 没有创建该表。
- `agent_runs` 正式迁移没有 Provider/Model Route 字段。
- `AgentTraceStep` 没有独立 `provider_id` 字段。
- 没有 Provider 请求 ID、首 Token 延迟、缓存 Token、成本币种等正式持久化。
- 没有独立 Provider 审计和访问权限模型。

### 2.7 测试覆盖

现有测试：

- Mock Provider 生成与流。
- Retryable 错误重试。
- OpenAI-compatible completion/SSE 使用 `httpx.MockTransport`。
- Runtime timeout/Provider failure/结构化输出。
- D3/D4 Context 默认过滤。
- Config 要求 OpenAI-compatible API Key。
- 敏感字段脱敏。

未覆盖：

- 真实供应商调用。
- Provider registry/allowlist。
- 模型路由、fallback、circuit breaker。
- 费用计算、预算、quota、并发限制。
- 数据区域和 Provider 数据政策。
- `llm_usage_records` 真实持久化。

## 3. 能力状态

| 能力 | 状态 | 依据 |
| --- | --- | --- |
| Provider-neutral interface | IMPLEMENTED / VERIFIED | Mock + HTTP adapter tests |
| Mock Provider | IMPLEMENTED / VERIFIED | Deterministic tests |
| OpenAI-compatible adapter | IMPLEMENTED / TEST-VERIFIED | MockTransport only |
| Real Provider integration | NOT VERIFIED / BLOCKED | DQ-22 未批准 |
| Provider registry/versioning | NOT_IMPLEMENTED | 仅 Settings enum |
| Model capability/whitelist | NOT_IMPLEMENTED | 单一 model_name |
| Production KMS credential injection | NOT_IMPLEMENTED / NOT VERIFIED | 环境变量 SecretStr |
| Model routing/fallback | NOT_IMPLEMENTED | 无 Router policy |
| Token/cost/quota budget | NOT_IMPLEMENTED | 仅 timeout/max tokens |
| Circuit breaker/rate limit | NOT_IMPLEMENTED | 仅 bounded retry |
| Data region/outbound policy | NOT_IMPLEMENTED / BLOCKED | 仅 D3/D4 Context 默认过滤 |
| Usage audit persistence | PARTIAL | Trace/Step metadata；正式 usage table 缺失 |

## 4. 必须先解决的问题

这些是后续实施前置项，本次不修改：

1. Provider/Model 唯一注册与版本来源。
2. 生产凭据引用和 KMS 注入协议。
3. Route Policy 和 fallback 上限。
4. Run 级 Token/成本/调用次数预算。
5. D0-D4 外发矩阵与区域政策。
6. `llm_usage_records` 迁移和 Provider 审计字段。
7. Provider 调用与 DQ-21 Run/Step 的稳定关联键。

## 5. 边界结论

- DQ-21 的 Hosted CI 验证不能证明任何真实 Provider 可用。
- MockTransport 只证明客户端解析逻辑。
- 生产 KMS 未验证，不能将环境变量 SecretStr 描述为完整凭据治理。
- DQ-22 当前保持 `PROPOSED`。
