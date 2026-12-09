# DQ-22 Phase 1 Registry Review

> 状态：PROPOSED
> 日期：2026-11-27
> 原始 Decision ID：`DQ-22-01A`、`DQ-22-01C`
> 本文件不是批准记录。

## 1. 当前实现

- `Settings.model_provider` 只允许 `mock|openai_compatible`。
- `Settings.model_name` 为单一自由字符串。
- `providers/factory.py` 通过环境配置直接构造 Adapter。
- Runtime 没有 Provider Registry、Model Registry、Registry Version 或 Route Version。
- 当前没有 Provider/Model 能力白名单。

## 2. Registry 权威源

| 方案 | 优点 | 风险 |
| --- | --- | --- |
| 版本化静态 Registry | 可审计、可回滚、无额外运行时依赖、易 CI 校验 | 启停需发布 |
| DB Registry | 可热更新、管理方便 | DB/Admin/缓存复杂度、配置漂移 |
| 静态 Registry + DB Active Pointer | 兼顾定义可审计和启停灵活性 | 需要缓存失效和幂等切换 |

推荐：

- MVP 采用版本化静态 Registry 作为唯一权威定义源。
- 预留 DB Active Pointer，仅允许切换已注册版本，不允许 DB 定义新的 Provider/Model。
- Registry 有独立 SemVer；生效版本固定到 Run。

## 3. Provider / Model 关系

推荐 Provider 和 Model 是独立实体：

- Provider 描述 Adapter、Endpoint、Region、Credential Reference 和信任边界。
- Model 描述 `provider_id + model_key + model_version`、上下文窗口、输出上限和能力。
- 一个 Provider 允许多个 Model。
- Model Version 独立于 Provider Version 和 Registry Version。
- 能力由平台维护，不允许 Provider 自报结果直接成为可信配置。

候选能力字段：

- Chat Completion、Streaming。
- JSON Object/JSON Schema。
- Tool Interface 预留。
- Context Window、Max Output。
- Usage Metadata。
- Region 和 D1-D4 Sensitivity Allowlist。

## 4. Registry 生命周期

候选状态：

```text
REGISTERED -> ACTIVE -> DISABLED -> DEPRECATED -> RETIRED
```

- `REGISTERED`：已登记，不可用于新 Run。
- `ACTIVE`：可被 Route Policy 选择。
- `DISABLED`：停止选择；普通维护不自动终止已启动的 Run。
- `DEPRECATED`：兼容期内保留，新 Run 不默认选择。
- `RETIRED`：禁止新调用，仅历史只读。

安全例外：

- 安全泄密、区域违规或供应商事故可立即阻断运行中 Run 的新 Provider 调用。

## 5. 版本与运行中 Run

- 新 Run 固定 `provider_registry_version` 与后续 `route_policy_version`。
- Step 记录实际 Adapter/Provider/Model Version。
- Registry 发布只影响新 Run/新 Step。
- 已有 Run 不允许被新 Registry 静默改变。
- 普通 Disable 与安全 Revoke 使用不同状态和语义。

当前 DQ-21 Schema 没有这些字段；本 Task 不修改 Schema。

## 6. 白名单与扩展

推荐：

- Provider/Model 必须显式注册。
- 未知 Provider/Model 直接拒绝。
- 自定义 Model 不能绕过 Registry。
- 首版只允许代码评审过的 built-in Adapter。
- 运行时动态加载 Provider 代码禁止。

## 7. 决策映射

| Decision ID | 推荐方案 | 当前状态 |
| --- | --- | --- |
| `DQ-22-01A` | 版本化静态 Registry + 预留 DB Active Pointer | PROPOSED |
| `DQ-22-01C` | 平台维护版本化 Capability Schema | PROPOSED |

## 8. 验收标准

- Registry 定义可由 CI 校验。
- 重复 Provider/Model、未知项和非法状态被拒绝。
- 一个 Provider 可注册多个版本化 Model。
- Run/Step 可追溯 Registry/Provider/Model Version。
- 已启动 Run 不因 Registry 发布静默变化。
- Provider 自报能力不能覆盖平台配置。
