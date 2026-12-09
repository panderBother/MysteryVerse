# DQ-22 Phase 1 Dependencies

> 状态：PROPOSED
> 日期：2026-11-27

## 1. 第一阶段内部依赖

```text
DQ-22-01A Registry
    ├── DQ-22-01C Capability
    └── DQ-22-01B Adapter
             ↓
       DQ-22-02A Credential Source
             ↓
       DQ-22-02B Credential Lifecycle
```

规则：

- Adapter 必须引用已注册 Provider/Model/Capability。
- Credential Reference 必须绑定 Provider 和 Purpose。
- Adapter 不能自行选择 Credential 或越过 Resolver。

## 2. 第一阶段到后续阶段

| 后续能力 | 依赖 Phase 1 内容 |
| --- | --- |
| Route Policy | Registry、Capability、Adapter/Model allowlist |
| Fallback | Capability compatibility、Provider Region、Credential status |
| Budget/Quota | Provider/Model identity、Route Version |
| Data Governance | Provider Region、Credential Environment、Capability sensitivity |
| Circuit Breaker | Provider/Model/Adapter identity |
| Usage Audit | Provider/Model/Adapter/Credential Version 关联 |
| 真实 Provider 接入 | Phase 1 + DQ-22 剩余阶段 + KMS 验证 |

## 3. 外部决策依赖

| 决策/能力 | 状态 | Phase 1 影响 |
| --- | --- | --- |
| DQ-18 Contracts Registry | APPROVED / VERIFIED | Registry/Usage DTO 治理规则 |
| DQ-19 mTLS/KMS abstraction | APPROVED / TEST-VERIFIED | Credential Resolver 可复用安全边界；生产 KMS NOT VERIFIED |
| DQ-21 Run/Step | APPROVED / HOSTED-CI VERIFIED | 可记录 Registry/Adapter/Credential Version |
| DQ-22 | PROPOSED | 本阶段审批目标 |
| DQ-20 MCP | BLOCKED | Tool Interface 只预留，不接外部 MCP |
| ADR-008 | Proposed | 私密 Context 不因 Provider 接入自动解禁 |
| ADR-001/004/005 | Proposed | Phase 1 不冻结 Memory/Event/Control |
| AI DM | BLOCKED | Phase 1 通过也不能进入 AI DM |

## 4. 可独立实施前的批准顺序

1. 负责人批准 `DQ-22-01A`。
2. 负责人批准 `DQ-22-01C`。
3. 负责人批准 `DQ-22-01B`。
4. 负责人批准 `DQ-22-02A`。
5. 负责人批准 `DQ-22-02B`。

若任一项被 Revise，需先更新该项候选方案和依赖。

## 5. 可做但尚未获实施授权

Phase 1 获批前可继续：

- 编写 Registry/Capability fixture 方案。
- Mock Adapter conformance 方案。
- Credential Resolver 接口草图。
- KMS Mock/契约测试设计。

这些只用于评审，不得成为正式 Schema 或生产接入。

## 6. 必须继续禁止

- 创建或读取真实 API Key。
- 接入真实 OpenAI/其他 Provider。
- 生产 KMS。
- Route Policy、Budget、Fallback。
- `llm_usage_records` 正式迁移。
- AI DM。
- DQ-20 MCP。
