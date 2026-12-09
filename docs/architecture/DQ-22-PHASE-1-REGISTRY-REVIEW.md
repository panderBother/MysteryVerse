# DQ-22 Phase 1 Registry Review

> 状态：PROPOSED
> 日期：2026-11-27
> 对应原子决策：`DQ-22-01A`、`DQ-22-01C`
> 本文件不是批准记录。

## 1. 当前实现

当前没有 Provider/Model Registry：

- `Settings.model_provider` 只允许 `mock|openai_compatible`。
- `Settings.model_name` 是单一自由字符串。
- `build_provider()` 根据环境变量直接构造 Adapter。
- Runtime 没有 `provider_id`、`model_key`、`registry_version` 或 `route_version`。
- Test/CI 只验证 Mock 和 OpenAI-compatible MockTransport。

因此 Provider/Model 关系、能力和状态均由环境配置隐式表达，没有可审计的 Registry。

## 2. Registry 权威源比较

| 方案 | 审计 | 回滚 | 多实例一致性 | 发布流程 | 运行成本 | 故障恢复 |
| --- | --- | --- | --- | --- | --- | --- |
| 版本化静态 Registry | Commit/审批可追踪 | Git revert/新版本 | 同一部署版本一致 | 常规发布 | 启动加载，低 | 无额外依赖 |
| DB Registry | 行级审计强 | Active Pointer 回滚 | 依赖缓存和一致性 | Admin 操作 | 查询/缓存复杂 | 依赖 DB/Admin |
| 静态 Registry + DB Active Pointer | 定义审计 + 动态启用 | 指针回滚且定义不变 | 需要缓存失效协议 | 发布 + 运维切换 | 中 | DB 故障可保留默认 |

### 推荐

MVP 采用 **版本化静态 Registry + 可选 DB Active Pointer**：

1. Registry Definition 由代码/配置评审并绑定 Commit。
2. Provider/Model 的新增、能力变化和 Adapter 映射必须走代码评审。
3. 首版 Active 状态可由静态 `active` 字段控制。
4. 如未来需要热启用/禁用，DB 只保存 Active Pointer，不复制能力定义。
5. Runtime 读取 Registry 后构建不可变快照。

优点：

- 无 Admin API/DB Schema 依赖即可先完成治理。
- CI 可以做 Registry diff、兼容性和 fixture 验证。
- 多实例从同一制品加载，避免配置漂移。

缺点：

- 启用/禁用需要发布。
- Registry 变更不能由运营即时调整。

## 3. Provider / Model 实体

### 推荐模型

Provider 与 Model 为独立实体：

```text
ProviderDefinition
  provider_id
  adapter_id
  endpoint_authority
  region_scope
  trust_level
  capabilities
  credential_ref
  status

ModelDefinition
  model_key
  provider_id
  model_version
  context_window
  max_output_tokens
  supports_json_object
  supports_json_schema
  supports_streaming
  supports_tool_interface
  pricing_ref
  sensitivity_allowlist
  status
```

规则：

- 一个 Provider 可以有多个 Model。
- Model Key 在 Registry 中全局唯一，不能仅使用供应商自由字符串。
- Provider 与 Model 各自版本化。
- Model 能力由平台维护，不信任 Provider 自报。
- Capability Schema 有独立 SemVer。
- Model 使用 `provider_id + model_key + model_version` 唯一定位。

## 4. Capability Schema

`DQ-22-01C` 推荐能力字段：

| 字段 | 说明 |
| --- | --- |
| `chat_completion` | 必需 |
| `structured_json_object` | 是否支持 JSON Object mode |
| `structured_json_schema` | 是否支持严格 JSON Schema |
| `streaming` | 是否支持流式输出 |
| `tool_interface` | 是否具备工具调用协议；不代表 DQ-20 已批准 |
| `context_window` | 上下文 Token 上限 |
| `max_output_tokens` | 输出上限 |
| `usage_metadata` | 是否返回 Token/缓存/推理 Usage |
| `region` | 允许调用区域 |
| `sensitivity_allowlist` | D0-D4 允许范围 |
| `pricing_ref` | 价格版本引用 |

能力验证分层：

1. Registry Schema 校验。
2. Fixture 驱动的 Adapter Conformance Test。
3. 真实 Provider 灰度 Smoke；只有批准后执行。
4. 持续回归与能力降级告警。

## 5. Registry 生命周期

候选状态：

```text
REGISTERED
ACTIVE
DISABLED
DEPRECATED
RETIRED
```

建议：

- `REGISTERED`：定义存在，不能用于新 Run。
- `ACTIVE`：可被 Route Policy 选择。
- `DISABLED`：停止新调用；已有 Run 是否继续由安全原因决定。
- `DEPRECATED`：仍可运行，仅用于兼容窗口；新 Run 不默认选择。
- `RETIRED`：禁止新调用；历史 Run 只读审计。

安全例外：

- 若 Disabled/Revoked 因凭据泄露、数据区域违规或供应商安全事件，正在执行的 Run
  也应停止 Provider 调用并进入可审计失败状态。
- 普通维护性 Disable 不强制终止已开始 Run，但禁止新 Step 选择该 Model。

## 6. Run 与 Registry Version

推荐：

- Run 创建时固定 `provider_registry_version + route_policy_version`。
- Step 记录实际 `provider_id + model_key + model_version + adapter_version`。
- 已开始 Run 的 Registry Version 不随新发布变化。
- 新 Run 使用当前 Active Registry，除非 Go 显式固定兼容版本。
- Registry 更新只影响新 Run/新 Step；正在执行的 Step 使用已解析配置。

现有 DQ-21 `agent_runs` 没有 Provider Registry/Route 字段，本 Task 不修改 Schema；
如 DQ-22 批准，需要独立迁移设计。

## 7. 白名单与扩展

推荐：

- 只允许代码评审并随发布制品提供的 Adapter。
- Provider/Model 必须显式注册。
- 自定义 Model 不允许绕过 Registry。
- 运行时动态加载 Provider 代码禁止。
- 未知 Provider/Model 返回稳定 `UNSUPPORTED_PROVIDER`/`UNSUPPORTED_MODEL`。
- Registry 不按 Provider 返回值动态扩权。

## 8. 决策映射

| Decision ID | 推荐结论 | 状态 |
| --- | --- | --- |
| `DQ-22-01A` | 版本化静态 Registry；预留 DB Active Pointer | PROPOSED；需审批 |
| `DQ-22-01C` | 平台维护版本化 Capability Schema | PROPOSED；需审批 |

## 9. 验收标准

- Registry Schema 可被 CI 校验。
- 同一 Provider/Model 版本重复注册会失败。
- 未知 Provider/Model、Disabled 和 Retired 被拒绝。
- 一个 Provider 可注册多个 Model。
- Run/Step 可记录 Registry/Route/Model/Adapter 版本。
- 已启动 Run 不受后续 Registry 发布静默改变。
- Provider 自报能力不能覆盖 Registry。
