# DQ-22 Phase 1 Approval Package

> 状态：PROPOSED / AWAITING OWNER APPROVAL
> 日期：2026-11-27
> 原始 Decision ID 来自 `DQ-22-APPROVAL-CHECKLIST.md`，没有重新编号。
>
> 完整 19 项 DQ-22 Owner Approval 材料见
> `docs/architecture/decisions/DQ-22-APPROVAL-REVIEW.md`。本文件保留为 Phase 1
> 详细记录，不替代全量审批包。
> 本文件不批准任何决策。

## 1. 范围

Phase 1 只包含：

- `DQ-22-01A` Provider Registry 权威源。
- `DQ-22-01B` Adapter 扩展策略。
- `DQ-22-01C` Capability Schema。
- `DQ-22-02A` 生产 Credential Source。
- `DQ-22-02B` Credential Lifecycle。

不包含 Route Policy、Fallback、Budget、Data Region、Circuit Breaker 和 Usage
持久化；这些仍属于后续阶段。

## 2. DQ-22-01A

| 字段 | 内容 |
| --- | --- |
| 标题 | Provider Registry 权威源 |
| 当前状态 | PROPOSED |
| 推荐方案 | 版本化静态 Registry；预留 DB Active Pointer |
| 其他方案 | DB Registry；运行时动态发现 |
| 方案取舍 | 静态 Registry 无额外运行时依赖、可审计、易回滚；但启停需要发布。DB Pointer 可后置，不复制能力定义 |
| 影响 | Runtime 配置、CI、Provider/Model 生命周期 |
| 上游依赖 | DQ-18 Registry 原则、DQ-21 Run/Step 版本记录 |
| 下游依赖 | Route Policy、Adapter/Model 选择、Budget/Usage |
| 验收标准 | Registry 可校验、未知项拒绝、版本可追踪、Run 可固定 Registry Version |
| 需负责人审批 | 是 |

## 3. DQ-22-01B

| 字段 | 内容 |
| --- | --- |
| 标题 | 自定义 / 动态 Adapter |
| 当前状态 | PROPOSED |
| 推荐方案 | 只允许代码评审后的 built-in adapter |
| 其他方案 | 运行时动态注册；远程插件加载 |
| 方案取舍 | built-in 牺牲扩展速度，换取供应链和权限可控 |
| 影响 | Provider Factory、CI、Supply Chain、Runtime |
| 上游依赖 | DQ-22-01A Registry |
| 下游依赖 | Adapter conformance、真实 Provider 接入 |
| 验收标准 | 未注册/动态 Provider 拒绝；Adapter 不能自行读取凭据或 fallback |
| 需负责人审批 | 是 |

## 4. DQ-22-01C

| 字段 | 内容 |
| --- | --- |
| 标题 | Model Capability Schema |
| 当前状态 | PROPOSED |
| 推荐方案 | 平台维护版本化 Capability Schema |
| 其他方案 | Provider 自报；不建模 |
| 方案取舍 | 平台维护成本更高，但避免把 Provider 自报能力当可信事实 |
| 影响 | Registry、Route Policy、Schema/Region 校验 |
| 上游依赖 | DQ-22-01A |
| 下游依赖 | 模型白名单、Budget、Fallback、Provider 数据政策 |
| 验收标准 | Capability Schema 版本化；不支持能力明确拒绝；测试与真实验证分离 |
| 需负责人审批 | 是 |

## 5. DQ-22-02A

| 字段 | 内容 |
| --- | --- |
| 标题 | 生产凭据来源 |
| 当前状态 | PROPOSED |
| 推荐方案 | KMS/Secret Manager Secret Reference |
| 其他方案 | 环境变量；配置文件；KMS 加密数据库凭据 |
| 方案取舍 | Reference 增加 KMS 集成复杂度，但提供轮换、撤销和权限隔离 |
| 影响 | Runtime、Credential Resolver、部署、安全审计 |
| 上游依赖 | DQ-19 KMS 抽象；DQ-22-02B |
| 下游依赖 | 真实 Provider、Rotation、Admin |
| 验收标准 | Registry/日志无 Secret；只允许 Resolver 读取；生产 KMS 单独验证 |
| 需负责人审批 | 是 |

## 6. DQ-22-02B

| 字段 | 内容 |
| --- | --- |
| 标题 | Credential Lifecycle |
| 当前状态 | PROPOSED |
| 推荐方案 | 按 Provider+Environment+Purpose 分域；ACTIVE/ROTATING/REVOKED/EXPIRED；读取审计 |
| 其他方案 | 单一长期 Key；手工替换 |
| 方案取舍 | 生命周期管理增加运维复杂度，但降低泄露和轮换风险 |
| 影响 | Credential Resolver、Admin、Audit、运行中 Run |
| 上游依赖 | DQ-22-02A |
| 下游依赖 | Provider 调用、真实 Provider 验证、安全事件响应 |
| 验收标准 | 轮换重叠可控；Revoke 后调用失败；旧版本失效；读取/失败/管理操作可审计 |
| 需负责人审批 | 是 |

## 7. Phase 1 汇总

| Decision ID | 推荐结论 | 当前状态 | 审批 |
| --- | --- | --- | --- |
| DQ-22-01A | 静态版本化 Registry + 预留 DB Active Pointer | PROPOSED | 待确认 |
| DQ-22-01B | 仅 reviewed built-in Adapter | PROPOSED | 待确认 |
| DQ-22-01C | 平台版本化 Capability Schema | PROPOSED | 待确认 |
| DQ-22-02A | 生产 Secret Reference | PROPOSED | 待确认 |
| DQ-22-02B | 完整 Credential Lifecycle | PROPOSED | 待确认 |

## 8. 审批记录

```text
DQ-22-01A: PENDING
DQ-22-01B: PENDING
DQ-22-01C: PENDING
DQ-22-02A: PENDING
DQ-22-02B: PENDING
```

只有负责人逐项改为 `APPROVED` 后，才可以进入实现计划和契约冻结。
