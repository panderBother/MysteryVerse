# DQ-22 Phase 1 Adapter Review

> 状态：PROPOSED
> 日期：2026-11-27
> 对应原子决策：`DQ-22-01B`、`DQ-22-01C`（能力声明交叉）
> 本文件不是批准记录。

## 1. 当前实现

现有 `ModelProvider` 接口只有：

```text
provider_name
async generate(request, timeout_ms)
stream(request, timeout_ms)
```

现有 Adapter：

- `MockProvider`：确定性最终回复、错误/延迟、流式片段。
- `OpenAICompatibleProvider`：`/chat/completions`、SSE 流、Usage、HTTP 错误映射。
- `RetryingProvider`：Adapter 外层有限 retry。

当前缺口：

- 无 Adapter ID/Version。
- 无 Capability Descriptor。
- 无 Cancellation token 参数。
- 无完整错误分类。
- 无 JSON Schema/工具调用 capability negotiation。
- 无真实 Provider conformance suite。

## 2. Adapter Interface Contract

### 必须支持

| Contract | 说明 |
| --- | --- |
| Chat Completion | 单次非流式文本/结构化请求 |
| Timeout | 每次调用接受 parent deadline |
| Usage Metadata | 返回 Input/Output；可选 Cached/Reasoning |
| Error Normalization | 转为平台 `ProviderError` 分类 |
| Credential Injection | 仅由 Credential Resolver 注入 |
| Request Metadata Validation | 拒绝未注册 Model/Route |

### 可选支持

| Contract | 说明 |
| --- | --- |
| Streaming | 可选；不得成为 Runtime P0 依赖 |
| JSON Schema constrained output | 不具备时只能 JSON Object + 平台 Schema 校验 |
| Tool Interface | 只预留协议边界，不接入 DQ-20 MCP |
| Provider-specific capabilities | 必须显式描述，不能成为隐式假设 |

### 暂不支持

- 任意动态代码执行。
- MCP Server Discovery。
- 跨 Provider 内部 fallback。
- Adapter 自行预算控制。
- Adapter 直接读取 KMS/Secret Manager。
- Adapter 修改 authoritative game state。

## 3. 推荐数据结构

Adapter Descriptor 候选：

```text
adapter_id
adapter_version
provider_id
protocol_family
supported_operations
capability_schema_version
supports_streaming
supports_json_schema
supports_tool_interface
error_profile_version
conformance_suite_version
```

这些字段属于内部 Registry/Config，不直接成为跨服务公共 DTO。

## 4. 错误分类

| 平台错误 | 触发 | Retry | 说明 |
| --- | --- | --- | --- |
| `AUTHENTICATION_ERROR` | 401/无效 Key | 否 | 不得自动轮换凭证重试 |
| `AUTHORIZATION_ERROR` | 403/无权模型 | 否 | 记录 Provider/Model，不记录密钥 |
| `RATE_LIMITED` | 429/Retry-After | 有界 | 尊重 Retry-After |
| `AI_TIMEOUT` | 调用超时 | 有界 | 受 parent deadline 限制 |
| `PROVIDER_UNAVAILABLE` | 5xx/网络错误 | 有界 | Circuit Breaker 可介入 |
| `INVALID_REQUEST` | 4xx 参数错误 | 否 | 作为平台 Bug/配置错误 |
| `CONTEXT_LENGTH_EXCEEDED` | 上下文超限 | 否 | 不自动截断私密内容 |
| `UNSUPPORTED_CAPABILITY` | 模型能力不匹配 | 否 | Route/Registry 前置错误 |
| `UNKNOWN_PROVIDER_ERROR` | 未分类 | 默认否 | 安全默认不盲目重试 |

## 5. Retry 边界

Adapter 自身：

- 不作无限 retry。
- 不自行跨 Provider fallback。
- 可选择暴露 Retry-After 元数据。
- 不隐藏 Error；必须归一化后上抛。

外层 Retry：

- 仅重试明确 retryable 的 failure。
- 受 Run deadline、attempt count 和 budget 限制。
- 指数退避 + jitter。
- 对结构化输出修复不进行无界模型循环。

## 6. Adapter 安全边界

- 只允许 reviewed built-in adapter。
- Adapter 不能读取任意环境变量。
- Credential Resolver 是唯一凭据入口。
- Adapter 不能选择 Route Policy。
- Adapter 不能修改 Run Budget。
- Adapter 不能跨 Provider fallback。
- Adapter 不能写 Go authoritative tables。
- Adapter 不能绕过 Context sensitivity filter。
- Provider 返回内容一律视为不可信输出，由平台 Schema/规则校验。

## 7. 兼容性验证标准

真实 Provider 验收至少包含：

- 请求协议兼容。
- 响应解析兼容。
- Streaming 行为与结束原因。
- JSON/结构化输出能力。
- Tool Interface 行为（仅在批准范围内）。
- Usage Metadata。
- Timeout/Cancellation。
- 错误分类。
- Credential Reference 注入。
- 脱敏和日志检查。
- 固定 Prompt/Schema fixture 回归。
- 数据区域和 Provider 保留政策验证。

MockTransport 验证只覆盖 Adapter 客户端逻辑，不等于真实 Provider 兼容性。

## 8. 决策映射

| Decision ID | 推荐结论 | 状态 |
| --- | --- | --- |
| `DQ-22-01B` | 只允许 reviewed built-in adapter；禁止运行时插件 | PROPOSED；需审批 |
| `DQ-22-01C` | Capability Schema 由平台维护并做 conformance 测试 | PROPOSED；需审批 |

## 9. 验收标准

- Adapter Descriptor 有稳定 ID/Version。
- 未知/Disabled Adapter 被 Registry 拒绝。
- 错误分类 fixture 完整。
- 429、timeout、5xx 与 4xx/安全错误分类正确。
- Adapter 无法自行读取 Secret。
- Adapter 无法触发跨 Provider fallback。
- MockTransport 与真实 Provider 验证状态分开记录。
