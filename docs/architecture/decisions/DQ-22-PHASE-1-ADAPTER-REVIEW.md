# DQ-22 Phase 1 Adapter Review

> 状态：PROPOSED
> 日期：2026-11-27
> 原始 Decision ID：`DQ-22-01B`、`DQ-22-01C`（能力契约交叉）
> 本文件不是批准记录。

## 1. 当前实现

`ModelProvider` 当前只有 `generate` 与 `stream`，Adapter 没有显式 ID/版本或
Capability Descriptor。`RetryingProvider` 位于 Adapter 外层，执行有限固定退避。

## 2. Adapter 契约

### 必须支持

- Chat Completion。
- Timeout/Parent Deadline。
- Usage Metadata。
- 统一错误分类。
- Credential Resolver 注入。
- Registry/Route 元数据校验。

### 可选支持

- Streaming。
- JSON Schema constrained output。
- Tool Interface 预留。
- Provider-specific metadata。

### 暂不支持

- 运行时插件。
- Adapter 自读 Secret。
- Adapter 自主路由/fallback。
- Adapter 修改预算。
- Adapter 直接执行 MCP 工具。

## 3. Adapter Descriptor

候选内部字段：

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

## 4. 错误分类

| Error | Retry | 说明 |
| --- | --- | --- |
| Authentication Error | 否 | 不自动换 Key |
| Authorization Error | 否 | 权限/模型不可用 |
| Rate Limit | 有界 | 尊重 Retry-After |
| Timeout | 有界 | 受 parent deadline |
| Provider Unavailable | 有界 | Circuit Breaker 可介入 |
| Invalid Request | 否 | 配置/代码缺陷 |
| Context Length Exceeded | 否 | 不自动截断私密内容 |
| Unsupported Capability | 否 | Registry/Route 前置拒绝 |
| Unknown Error | 默认否 | 安全默认 |

## 5. 安全边界

- Adapter 仅从 Credential Resolver 接收短期 Handle。
- Adapter 不能读任意环境变量。
- Adapter 不能修改 Registry/Route。
- Adapter 不能无限 retry 或跨 Provider fallback。
- Adapter 不写 Go 权威数据。
- Provider 返回内容视为不可信，由平台 Schema/规则验证。

## 6. 兼容性验证

真实 Provider 验证必须覆盖：

- 请求/响应协议。
- Streaming。
- Structured Output。
- Tool Interface（若批准）。
- Usage Metadata。
- Timeout/Cancellation。
- 错误分类。
- Credential Injection。
- 数据区域和脱敏。
- 固定 Prompt/Schema fixture。

MockTransport 仅验证客户端解析，不等于真实 Provider 验证。

## 7. 决策映射

| Decision ID | 推荐方案 | 当前状态 |
| --- | --- | --- |
| `DQ-22-01B` | 只允许 reviewed built-in Adapter | PROPOSED |
| `DQ-22-01C` | Capability Schema 由平台维护并测试 | PROPOSED |

## 8. 验收标准

- Adapter ID/Version 稳定且可追踪。
- 未知/Disabled Adapter 被拒绝。
- 错误分类和 retry 边界 fixture 完整。
- Adapter 无法读取 Secret 或触发任意 fallback。
- 真实 Provider 验证与 Mock 验证状态分开。
