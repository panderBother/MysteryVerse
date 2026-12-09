# DQ-22 Provider Governance Dependency Map

> 状态：PROPOSED
> 日期：2026-11-27
>
> 19 个实际原子决策的完整依赖图、审批顺序与门禁见
> `docs/architecture/decisions/DQ-22-APPROVAL-REVIEW.md`；获批后的实施顺序见
> `docs/architecture/decisions/DQ-22-IMPLEMENTATION-ROADMAP.md`。

## 1. 前置状态

| 决策 / 能力 | 当前状态 | 对 DQ-22 的影响 |
| --- | --- | --- |
| DQ-18 Contracts Registry | APPROVED / IMPLEMENTED / VERIFIED | Provider 相关跨服务 DTO 必须进入 Contracts |
| DQ-19 mTLS/HMAC/KMS abstraction | APPROVED / TEST-VERIFIED | 可复用安全模式；生产 KMS 仍 NOT VERIFIED |
| DQ-21 Run/Step/Checkpoint | APPROVED / HOSTED-CI VERIFIED | 可承载 Run/Step 关联、预算、Usage 和审计 |
| DQ-22 Provider Governance | PROPOSED | 禁止真实 Provider 和自动 fallback |
| DQ-20 MCP Trust | BLOCKED | 外部 MCP 不得接入，Provider 不共享 MCP Server 身份 |
| ADR-001 Memory | Proposed | 不影响纯 Provider adapter，但阻塞持久 AI Memory |
| ADR-004 Event Versioning | Proposed | 不阻塞 Provider，但阻塞正式游戏事件语义 |
| ADR-005 Game Control | Proposed | 不阻塞 Provider，但阻塞暂停/恢复协议 |
| ADR-008 PlayerContext | Proposed | 阻塞私密上下文持久化和 D2+ Provider 外发冻结 |
| AI DM | BLOCKED | Provider 政策完成也不自动开放 AI DM |

## 2. 依赖图

```mermaid
flowchart LR
    DQ18[DQ-18 Contracts]
    DQ19[DQ-19 Security/KMS]
    DQ21[DQ-21 Run/Step]
    DQ22[DQ-22 Provider]
    DQ20[DQ-20 MCP]
    ADR008[ADR-008 PlayerContext]
    PRIV[DQ-15 SecretPayload/AAD]
    AIDM[AI DM]

    DQ18 --> DQ22
    DQ19 --> DQ22
    DQ21 --> DQ22
    ADR008 --> DQ22
    PRIV --> DQ22
    DQ22 --> DQ20
    DQ18 --> AIDM
    ADR008 --> AIDM
    DQ22 --> AIDM
```

## 3. 可独立推进

在 DQ-22 获批准前可以继续评审/验证：

- Provider/Model Registry Schema 设计。
- Mock Provider 与 Registry allowlist 测试。
- Route Policy 数据结构与 fixture。
- Run 级 Token/调用次数预算原型。
- Retry jitter、Retry-After、Circuit Breaker 状态机。
- `llm_usage_records` DTO/DDL 草案。
- 脱敏、Trace 关联和失败错误码测试。

这些活动不得接入真实供应商，不得冻结正式政策。

## 4. 必须等待 DQ-22 批准

- 启用真实 Provider。
- 真实 API Key/Secret Reference 接入。
- 模型白名单和 Route Policy 作为强制契约。
- 真实 Token/费用预算和 quota。
- Provider fallback/circuit breaker 生产配置。
- `llm_usage_records` 正式迁移与 Runtime 写入。
- 用户可选模型或质量档位。

## 5. 必须等待其他门禁

| 能力 | 额外依赖 |
| --- | --- |
| D2 私密内容发送真实 Provider | DQ-15、ADR-008、DQ-22 数据政策 |
| D3/D4 内容发送 | 独立高风险批准；默认继续禁止 |
| 外部 MCP 数据经 Provider 处理 | DQ-20 + DQ-22 |
| Provider 使用 Persistent Memory | ADR-001 + DQ-22 |
| AI DM/NPC 业务 Agent | DQ-18 业务 Schema + ADR-008 + DQ-22 + GATE-AI |
| Provider 成本绑定游戏事件 | ADR-004/005；不得改变 Go 权威事件 |

## 6. Provider 与 DQ-21 的数据归属

| 数据 | 权威/归属 |
| --- | --- |
| Run/Step 生命周期 | Go/Python DQ-21 已验证；Run 元数据在 `mv_ai` |
| Provider/Model 调用记录 | `mv_ai.llm_usage_records` 设计存在，尚未迁移 |
| Provider Secret | 外部 KMS/Secret Manager；不进入 MySQL 或 Registry |
| Provider Registry | DQ-22 批准后确定；不得由模型自行修改 |
| Trace/Usage | Python 记录，按 Run/Step 关联；不是 Go 游戏状态 |
| 费用/预算 | Python Provider governance；Go 可读取摘要用于业务预算 |

## 7. 决策顺序建议

1. DQ-22-01 Provider Registry。
2. DQ-22-02 Credential Governance。
3. DQ-22-03 Model Routing。
4. DQ-22-04 Budget/Quota。
5. DQ-22-05 Data Governance。
6. DQ-22-06 Failure Governance。
7. DQ-22-07 Observability/Audit。
8. 再评估 DQ-20 外部 MCP。

DQ-20 不得先于 DQ-22 数据外发和 Provider 信任政策开放。

Phase 1 的详细依赖与审批映射见：

- `docs/architecture/DQ-22-PHASE-1-DEPENDENCIES.md`
- `docs/architecture/DQ-22-PHASE-1-APPROVAL.md`
