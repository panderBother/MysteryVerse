# DQ-22 Provider Governance Approval Checklist

> 状态：PROPOSED
> 日期：2026-11-27
> 勾选不代表已批准；只有负责人逐项确认后才可更新决策状态。
>
> 详细 Owner Approval 材料与当前审批位置见
> `docs/architecture/decisions/DQ-22-APPROVAL-REVIEW.md`。本文件保留为原子 ID
> inventory，不新增提示词中未出现的 Decision ID。

## 1. 原子决策清单

| ID | 待批准事项 | 推荐方案 | 可选方案 | 影响面 |
| --- | --- | --- | --- | --- |
| DQ-22-01A | Provider Registry 权威源 | 版本化静态 Registry；预留 DB Active Pointer | DB Registry / 动态发现 | Runtime、配置、CI |
| DQ-22-01B | 自定义 Adapter | 只允许代码评审后的 built-in adapter | 运行时插件 / 远程加载 | Supply chain、安全 |
| DQ-22-01C | Capability Schema | 平台维护版本化能力描述 | Provider 自报 / 不建模 | 路由、Schema、数据边界 |
| DQ-22-02A | 生产凭据来源 | KMS/Secret Manager Secret Reference | 环境变量 / 配置文件 | 安全、部署、Runtime |
| DQ-22-02B | 凭据生命周期 | 按 Provider+Environment+Purpose 分域；轮换/撤销/审计 | 单一长期 Key | 安全、运维、审计 |
| DQ-22-03A | 路由白名单 | 服务端版本化 Route Policy | 客户端指定 / LLM 动态路由 | API、Runtime、审计 |
| DQ-22-03B | 用户模型选择 | MVP 不允许任意模型；最多允许批准 Profile | 任意 Model / Provider 选择 | API、产品体验 |
| DQ-22-03C | Fallback | 默认关闭；最多一个预注册兼容候选 | 多级自动 fallback / 禁止任何 fallback | 可靠性、Schema、数据边界 |
| DQ-22-04A | 预算范围 | Run 级 Token/费用/时长/调用次数 + Provider 全局并发 | 仅 Token / 多层用户房间预算 | Runtime、DB、API |
| DQ-22-04B | Retry/Timeout | 分层 deadline、Retry-After、jitter、有限次数 | 固定退避 / 无限重试 | Runtime、Provider、告警 |
| DQ-22-04C | 预算耗尽行为 | 返回稳定 `BUDGET_EXHAUSTED`/`QUOTA_EXCEEDED` | 自动降级 / 忽略预算 | API、Go 契约、UX |
| DQ-22-05A | D0-D4 外发矩阵 | D0/D1 条件允许；D2 默认阻断；D3/D4 禁止 | 全部允许 / 全局禁止真实模型 | 安全、Context、Provider |
| DQ-22-05B | 数据区域/跨境 | 环境级允许 Region；禁止未批准跨境 | 不限区域 / 用户选择区域 | 部署、合规、路由 |
| DQ-22-05C | Prompt/Completion 保留 | 默认不持久化正文；只存 Hash/摘要/Usage | 短期加密正文 | DB、隐私、Trace |
| DQ-22-06A | 故障治理 | Retry + Circuit Breaker + Provider/Model 维度状态 | 只重试 / 不熔断 | Runtime、Redis/配置、告警 |
| DQ-22-06B | 失败/降级分类 | 稳定错误码；fallback 受 Route Policy 限制 | 通用 Provider error / 无限降级 | API、Go、AI error model |
| DQ-22-07A | Trace 关联 | `run_id + step_id + provider_id + model_key + route_version` | 仅 run_id / 仅 model name | Contracts、DB、Observability |
| DQ-22-07B | Usage/Cost 持久化 | 实现 `llm_usage_records` 和 Pricing Version | 只写 Trace / 不记录成本 | Migration、DB、Reporting |
| DQ-22-07C | Provider 审计访问 | 受控管理员/审计角色；不暴露 Prompt/Completion | 全部开发可读 / 无审计 | Admin API、Security |

本清单不存在 `DQ-22-02C` 和 `DQ-22-06C`。若负责人认为需要第三个 Credential
或 Failure 原子项，必须先定义决策范围并补充审批材料，不得自行编号或实现。

## 2. 逐项确认

### DQ-22-01 Provider Registry

- [ ] 批准版本化静态 Registry 为 MVP 唯一选择源。
- [ ] 批准 Provider/Model 必须显式登记，业务代码不得任意指定。
- [ ] 批准 Capability Schema 由平台维护。
- [ ] 批准只允许 reviewed built-in adapters。

### DQ-22-02 Credential Governance

- [ ] 批准生产只使用 KMS/Secret Manager Reference。
- [ ] 批准开发环境允许隔离环境变量。
- [ ] 批准 Provider Key 分域、轮换、撤销和访问审计。
- [ ] 确认真实 KMS 当前仍为 `NOT VERIFIED`，批准政策不等于验证基础设施。

### DQ-22-03 Routing

- [ ] 批准服务端版本化 Route Policy。
- [ ] 批准 MVP 用户不能任意指定 Provider/Model。
- [ ] 批准 fallback 默认关闭，最多一个兼容候选。
- [ ] 批准 fallback 不得越过 Region/Sensitivity 策略。

### DQ-22-04 Budget

- [ ] 批准 Run 级 Token、费用、时长、调用次数预算。
- [ ] 批准 Provider 全局并发/速率限制。
- [ ] 批准预算耗尽专用失败状态。
- [ ] 确认用户/房间/租户配额是否进入 MVP 或后置。

### DQ-22-05 Data

- [ ] 批准 D0/D1 条件外发。
- [ ] 批准 D2 默认阻断，等待 DQ-15/ADR-008/Provider policy。
- [ ] 确认 D3/D4 即使有通用开关也不得自动外发。
- [ ] 批准 Region allowlist 和跨境禁止。
- [ ] 批准默认不持久化 Prompt/Completion 正文。

### DQ-22-06 Failure

- [ ] 批准 Retry/Circuit Breaker 维度与上限。
- [ ] 批准 Retry-After、jitter 和 deadline 处理。
- [ ] 批准 fallback 不改变任务输出 Schema。
- [ ] 批准错误码和 Go 二次校验边界。

### DQ-22-07 Observability

- [ ] 批准 Provider/Model/Route/Run/Step 稳定关联字段。
- [ ] 批准 Token、Cost、Currency、Pricing Version 和延迟记录。
- [ ] 批准 `llm_usage_records` 迁移。
- [ ] 批准审计访问角色和敏感字段屏蔽。

## 3. 批准会产生的影响

| 领域 | 批准后可能出现的变化 |
| --- | --- |
| Contracts | 需要 Provider/Model/Route/Usage DTO，若跨服务则进入 `packages/contracts` |
| Database | 新增或补齐 `llm_usage_records`、Provider Audit、Pricing Version |
| Runtime | 增加 Registry、Route Policy、Budget、Circuit Breaker、Fallback |
| API | 可能新增 Provider/Model/Usage 查询；不得暴露 Secret |
| Security | KMS Reference、ACL、Region、D0-D4 外发矩阵 |
| CI | Registry fixture、Provider fake、schema compatibility、budget/failure tests |
| Admin | Provider 启停、Key 状态和 Usage 审计 |

## 4. 建议批准方式

不建议一次性口头批准整份 DQ-22。建议按原子 ID 确认：

1. 先批准 Registry/Capability/Routing。
2. 再批准 Credential/Data Policy。
3. 最后批准 Budget/Failure/Usage 持久化。

任何一项未批准，对应能力必须保持 `PROPOSED` 或 `BLOCKED`。

## 5. 审批结果模板

```text
DQ-22-01A: APPROVED / REJECTED / NEEDS_REVISION / PENDING
DQ-22-01B: ...
DQ-22-01C: ...
DQ-22-02A: ...
DQ-22-02B: ...
DQ-22-03A: ...
DQ-22-03B: ...
DQ-22-03C: ...
DQ-22-04A: ...
DQ-22-04B: ...
DQ-22-04C: ...
DQ-22-05A: ...
DQ-22-05B: ...
DQ-22-05C: ...
DQ-22-06A: ...
DQ-22-06B: ...
DQ-22-07A: ...
DQ-22-07B: ...
DQ-22-07C: ...
```

Phase 1 仅包含 `DQ-22-01A`、`01B`、`01C`、`02A`、`02B`，详细审批包见
`DQ-22-PHASE-1-APPROVAL.md`。
