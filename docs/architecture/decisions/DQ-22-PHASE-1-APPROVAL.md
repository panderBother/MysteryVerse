# DQ-22 Phase 1 Approval

> 状态：PROPOSED / PENDING OWNER APPROVAL
> 日期：2026-11-27
> 原始 Decision ID 来自 `docs/architecture/DQ-22-APPROVAL-CHECKLIST.md`。
> 本文件不批准任何决策。
>
> 完整 19 项 DQ-22 Owner Approval 材料见
> `docs/architecture/decisions/DQ-22-APPROVAL-REVIEW.md`。本文件保留为 Phase 1
> 详细记录，不替代全量审批包。

## 1. 审批摘要

Phase 1 包含现有清单中的五项：

- `DQ-22-01A`
- `DQ-22-01B`
- `DQ-22-01C`
- `DQ-22-02A`
- `DQ-22-02B`

提示词中提到的 `DQ-22-02C` 不存在于仓库审批清单，不能新增或推测其含义。

## 2. DQ-22-01A

| 字段 | 内容 |
| --- | --- |
| Decision ID | DQ-22-01A |
| 决策标题 | Provider Registry 权威源 |
| 状态 | PROPOSED |
| 背景 | 当前只有 Settings Provider enum 与单一 model_name，无 Registry |
| 当前实现 | `model_provider` 仅 mock/openai_compatible；无 Provider/Model 版本 |
| 可选方案 | 静态 Registry / DB Registry / 静态 Registry + DB Active Pointer |
| 推荐方案 | 版本化静态 Registry；预留 DB Active Pointer |
| 推荐理由 | 可审计、可回滚、无额外运行时依赖，CI 可完整校验 |
| 数据库影响 | 首版无新增；若启用 Active Pointer，需要独立迁移和审计 |
| API / Contracts 影响 | 若 Provider/Route Summary 跨服务则进入 Contracts；无 Secret |
| 安全 / 数据治理影响 | 限制任意 Provider/Model 字符串进入调用链 |
| 上游依赖 | DQ-18 Registry 原则、DQ-21 Run/Step 标识 |
| 下游依赖 | Adapter、Capability、Route、Budget、Usage |
| 验收标准 | Registry 可校验；未知项拒绝；版本可追踪；Run 固定 Registry Version |
| 回滚 / 变更策略 | Registry 使用新版本回退；Active Pointer 只切换已批准版本 |
| 需要负责人审批 | 是 |

## 3. DQ-22-01B

| 字段 | 内容 |
| --- | --- |
| Decision ID | DQ-22-01B |
| 决策标题 | 自定义 / 动态 Adapter |
| 状态 | PROPOSED |
| 背景 | 当前 Factory 只构造内置 Mock/OpenAI-compatible Adapter |
| 当前实现 | 无插件加载；Adapter 没有版本或 Registry 绑定 |
| 可选方案 | reviewed built-in / 运行时注册 / 远程插件 |
| 推荐方案 | 只允许代码评审后的 built-in Adapter |
| 推荐理由 | 避免供应链、代码执行、权限和版本漂移风险 |
| 数据库影响 | 无；Adapter 定义留在版本化 Registry |
| API / Contracts 影响 | Adapter 元数据仅内部；跨服务摘要需另行定义 |
| 安全 / 数据治理影响 | 禁止动态代码执行和未评审外发实现 |
| 上游依赖 | DQ-22-01A Registry |
| 下游依赖 | Adapter Conformance、真实 Provider 接入 |
| 验收标准 | 未注册/动态 Adapter 拒绝；凭据经 Resolver；不能自行 fallback |
| 回滚 / 变更策略 | 禁用 Adapter 版本；旧 Run 固定原 Adapter Version |
| 需要负责人审批 | 是 |

## 4. DQ-22-01C

| 字段 | 内容 |
| --- | --- |
| Decision ID | DQ-22-01C |
| 决策标题 | Capability Schema |
| 状态 | PROPOSED |
| 背景 | 当前只有单一 model_name，无能力声明 |
| 当前实现 | 无 JSON Schema、Streaming、Tool、Region、Sensitivity 能力契约 |
| 可选方案 | 平台维护 / Provider 自报 / 不建模 |
| 推荐方案 | 平台维护版本化 Capability Schema |
| 推荐理由 | 防止 Provider 自报能力被当可信事实，支持路由和安全校验 |
| 数据库影响 | 首版无；历史 Route/Run 可引用 Capability Version |
| API / Contracts 影响 | Capability 是内部 Registry；对外 Provider 摘要需另行审批 |
| 安全 / 数据治理影响 | 明确 JSON/Streaming/Tool/Region/Sensitivity 支持边界 |
| 上游依赖 | DQ-22-01A |
| 下游依赖 | Route、Fallback、Budget、Data Governance |
| 验收标准 | Schema 校验、版本化、未知能力拒绝、Conformance 测试 |
| 回滚 / 变更策略 | 新 Capability Version；旧 Run 固定原版本 |
| 需要负责人审批 | 是 |

## 5. DQ-22-02A

| 字段 | 内容 |
| --- | --- |
| Decision ID | DQ-22-02A |
| 决策标题 | 生产凭据来源 |
| 状态 | PROPOSED |
| 背景 | 当前 Key 来自 `SecretStr` 环境配置 |
| 当前实现 | 有 SecretStr 防日志，无 KMS Reference |
| 可选方案 | 环境变量 / Secret Manager / KMS+Reference / KMS 加密 DB |
| 推荐方案 | 生产 KMS/Secret Manager Secret Reference |
| 推荐理由 | 支持权限、轮换、撤销与审计；避免 Registry/DB 存 Secret |
| 数据库影响 | 仅允许存 Reference/Version/Status，不存 Secret Value |
| API / Contracts 影响 | 内部 Credential DTO 不暴露 Secret；公共 API 不返回 |
| 安全 / 数据治理影响 | 唯一 Resolver、最小权限、读取审计 |
| 上游依赖 | DQ-19 KMS 抽象 |
| 下游依赖 | 真实 Provider、Credential Lifecycle、Admin |
| 验收标准 | Registry/日志无 Secret；Resolver 专属访问；KMS 单独验证 |
| 回滚 / 变更策略 | 切回上一 Active Credential Version；Revoked 不可回滚为有效 |
| 需要负责人审批 | 是 |

## 6. DQ-22-02B

| 字段 | 内容 |
| --- | --- |
| Decision ID | DQ-22-02B |
| 决策标题 | Credential Lifecycle |
| 状态 | PROPOSED |
| 背景 | 当前无 Credential Version、轮换或撤销机制 |
| 当前实现 | Key 替换依赖配置/部署 |
| 可选方案 | 单一长期 Key / 手工替换 / 完整生命周期 |
| 推荐方案 | Provider+Environment+Purpose 分域，支持 ACTIVE/ROTATING/REVOKED/EXPIRED |
| 推荐理由 | 提供可审计轮换和紧急撤销能力 |
| 数据库影响 | 候选 Credential Metadata；不保存 Secret |
| API / Contracts 影响 | Admin 操作和审计 DTO，需最小权限 |
| 安全 / 数据治理影响 | Revoke 阻断新调用；安全事件可阻断运行中调用 |
| 上游依赖 | DQ-22-02A |
| 下游依赖 | Provider Invocation、Key Rotation、Audit |
| 验收标准 | 轮换重叠、撤销、过期、失败审计和版本兼容测试 |
| 回滚 / 变更策略 | 切回上一有效 Version；Revoked/Expired 不允许恢复为有效 |
| 需要负责人审批 | 是 |

## 7. 审批记录

```text
DQ-22-01A: PENDING
DQ-22-01B: PENDING
DQ-22-01C: PENDING
DQ-22-02A: PENDING
DQ-22-02B: PENDING
```

负责人可选择：

- `APPROVED`
- `REJECTED`
- `NEEDS_REVISION`
- `PENDING`

本文件不会自行填写 `APPROVED`。
