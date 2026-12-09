# DQ-22 Provider Governance Implementation Roadmap

> 状态：PROPOSED / PLANNING ONLY
> 日期：2026-11-28
> 前置审批包：`docs/architecture/decisions/DQ-22-APPROVAL-REVIEW.md`
> 实施授权：未取得

## 1. 路线图约束

本文件只定义 DQ-22 获批后的候选实施顺序。它不是批准记录，不是实施授权，也不
证明任何 Provider、KMS、Region、预算或 Usage 能力已经生产可用。

硬约束：

- 任何阶段开始前，该阶段依赖的原子 Decision ID 必须为 `APPROVED`。
- `NEEDS_REVISION` 必须先修订并重新审批。
- `REJECTED` 对应能力不得实现。
- `PENDING`、DQ-20 `BLOCKED`、ADR-001/004/005/008 `Proposed` 继续作为门禁。
- 不得将真实 Key、KMS URI、生产证书、Prompt/Completion 正文写入仓库或日志。
- 不得接入真实 Provider、发送 D2/D3/D4、启用自动 Fallback、创建正式 Usage
  Migration 或宣称 Production Verified，除非对应阶段取得明确授权并完成验证。
- 不得修改 DQ-21 已验证的 Run/Step/Checkpoint/Fencing/Recovery 核心语义。
- 不得宣称 Exactly-once。

## 2. 阶段总览

| 阶段 | 名称 | 主要审批项 | 可否独立实施 | 退出条件 |
| --- | --- | --- | --- | --- |
| Phase 0 | Approval Gate | 全部相关原子项 | 是 | 逐项审批与实施授权记录 |
| Phase 1 | Provider Registry | `01A`、`01B`、`01C` | 批准后可以 | Registry/Adapter/Capability 测试通过 |
| Phase 2 | Credential Management | `02A`、`02B` | Phase 1 后可以 | Resolver/轮换/撤销测试通过 |
| Phase 3 | Routing Policy | `03A`、`03B` | Phase 1 + Data Policy 批准后 | Route 版本与兼容性测试通过 |
| Phase 4 | Budget & Concurrency | `04A`、`04C`，部分 `04B` | Registry/Route 契约稳定后 | 硬预算与并发测试通过 |
| Phase 5 | Retry / Circuit Breaker / Fallback | `03C`、`04B`、`06A`、`06B` | Phase 3/4 后 | 有限重试、熔断、Fallback 测试通过 |
| Phase 6 | Usage & Cost Audit | `07A`、`07B`、`07C` | DQ-21 + Pricing 设计后 | Migration/Trace/Audit 测试通过 |
| Phase 7 | Data Governance Enforcement | `05A`、`05B`、`05C` | 可与 Phase 3-6 并行实施部分能力 | D0-D4/Region/Retention 强制执行 |
| Phase 8 | Real Provider Verification | 所有生产相关项 | 必须最后 | 合同、KMS、Region、预算、审计与真实调用证据 |

说明：

- Phase 编号表示依赖顺序，不强制串行开发全部能力。
- Phase 7 的 Policy/Schema 部分必须早于 Phase 8；它与 Phase 3-6 的代码实现可并行，
  但不得为了排期绕过审批。
- Phase 6 的 Usage Migration 必须在任何生产费用核算和正式 Provider 结算前完成。
- Phase 8 不是“打开开关”，而是完整生产验证与 Release 门禁。

## 3. Phase 0 Approval Gate

### 前置审批

- 19 个实际原子项逐项状态明确。
- 负责人确认 `DQ-22-02C` / `DQ-22-06C` 是否为遗漏项。
- 若需要新 ID，先补审批材料，不得先实现后补文档。
- 明确本次实施授权范围，区分“批准政策”和“批准实施”。

### 实施范围

- 只记录审批结果、解释和生效范围。
- 创建或更新 ADR-011 草案时仍保持 Proposed，直到负责人批准。
- 形成 Contracts、Migration、Runtime 的变更清单与责任人。

### 预计涉及模块

- `docs/architecture/decisions/`
- `docs/decisions/`
- `packages/contracts/`
- `ai_service/src/mysteryverse_ai/providers/`
- `ai_service/src/mysteryverse_ai/config.py`
- `backend/migrations/`

### 数据库变更

- 无。

### 测试要求

- 文档链接、Decision ID、状态一致性检查。
- 审批范围与依赖图检查。

### 验收标准

- 每个实施阶段都有明确批准 ID。
- 未批准项仍保持 PENDING。
- 不存在“先实施、后补批准”的记录。

### 回滚策略

- 无运行时回滚；只允许撤回未生效的实施授权记录并重新审批。

### 禁止事项

- 在本阶段创建真实 Key/KMS/Provider 配置。
- 在本阶段创建正式 Usage Migration。
- 在本阶段修改 Provider/Runtime 行为。

## 4. Phase 1 Provider Registry

### 前置审批

- `DQ-22-01A`
- `DQ-22-01B`
- `DQ-22-01C`
- DQ-18 Contracts Registry 治理规则保持已验证。

### 实施范围

- 版本化静态 Registry 作为唯一 Provider/Model 定义源。
- Provider、Model、Adapter、Capability、Region、Sensitivity、Pricing reference
  的不可变版本化结构。
- reviewed built-in Adapter Registry；禁止运行时插件。
- Registry version、capability version 与 conformance fixture。
- 可选 DB Active Pointer 设计，但只能切换已批准版本。

### 预计涉及模块

- `packages/contracts/registry/`
- `packages/contracts/json-schema/`
- `packages/contracts/scripts/`
- `ai_service/src/mysteryverse_ai/providers/`
- `ai_service/src/mysteryverse_ai/config.py`
- `ai_service/tests/`
- `docs/DATABASE_DESIGN.md`（仅 Active Pointer 获批时）

### 数据库变更

- 默认无 DB 表变更。
- 若批准 Active Pointer：新增 Registry Version/Pointer/Audit 迁移，不保存 Secret。
- Run/Step 仅增加必要的 Registry/Capability/Adapter 版本引用。

### 测试要求

- Schema 校验、重复项、未知项、非法状态。
- Adapter conformance、Streaming/JSON/Tool 能力声明一致性。
- Registry 版本不可变、未知 Capability 拒绝。
- CI 漂移与 fixture replay。
- 未登记 Provider/Model 无法构造请求。

### 验收标准

- Registry 可由 CI 可重复生成/校验。
- 业务代码不再直接信任任意 `model_name`。
- Run/Step 能记录实际 Registry/Provider/Model/Adapter/Capability Version。
- Provider 自报能力不能覆盖平台声明。

### 回滚策略

- 切换 Active Pointer 到上一已批准 Registry Version。
- 禁用或撤回 Adapter/Capability Version。
- 禁止原地修改已发布 Registry 版本。

### 禁止事项

- DB 定义任意新 Provider/Model。
- 远程加载 Adapter 代码。
- Registry 存储 Secret Value。
- 让模型/用户修改 Registry。

## 5. Phase 2 Credential Management

### 前置审批

- `DQ-22-02A`
- `DQ-22-02B`
- DQ-19 KMS/Service Security 基础。
- 若负责人补充 `DQ-22-02C`，该 ID 必须单独批准。

### 实施范围

- Credential Resolver 接口与 Secret Reference。
- `Provider + Environment + Purpose` 分域。
- `ACTIVE / ROTATING / REVOKED / EXPIRED` 生命周期。
- 最小权限 Resolver/Admin/Auditor 边界。
- 轮换、撤销、过期和访问审计。
- 开发/测试环境变量隔离例外，不进入生产路径。

### 预计涉及模块

- `ai_service/src/mysteryverse_ai/security/`
- `ai_service/src/mysteryverse_ai/providers/`
- `ai_service/src/mysteryverse_ai/config.py`
- `backend/internal/platform/`（若 Admin/audit 边界涉及 Go）
- `packages/contracts/json-schema/`
- `backend/migrations/`

### 数据库变更

- Credential Metadata：ID、Reference、Version、Provider、Environment、Purpose、
  状态、时间戳、审计 Correlation。
- 不新增 Secret Value 列。
- 具体表名与字段先进入独立 DATABASE_DESIGN 候选评审。

### 测试要求

- Secret 不进入日志、Trace、DTO、DB、备份。
- Resolver-only access、非授权 Adapter 拒绝。
- 轮换重叠、撤销、过期、KMS 故障 fail-closed。
- 跨环境/跨 Purpose 越权测试。
- 访问和操作审计。

### 验收标准

- 普通 Provider 代码无法直接访问 Secret Manager。
- Revoke 后新调用立即失败，运行中 Run 的后续调用被阻断。
- Credential Version/Reference 可关联 Run/Step，但无 Secret Value。
- KMS 只是 policy verified；真实生产 KMS 需 Phase 8 单独验证。

### 回滚策略

- 普通轮换切回上一 ACTIVE Credential Version。
- REVOKED/EXPIRED 状态不可逆。
- Resolver 切换与审计保留；不得回滚到已泄露 Key。

### 禁止事项

- 真实 Secret 进入 Git、Registry、MySQL、日志、Trace、CI Artifact。
- Adapter 自行读取环境变量/KMS。
- 自动把已撤销 Key 恢复为有效。

## 6. Phase 3 Routing Policy

### 前置审批

- 已批准 `DQ-22-01A/01C`。
- 已批准 `DQ-22-03A`。
- `DQ-22-05A/05B` 的 Policy 方向至少已批准；若未批准，只能做无真实外发的纯
  fixture 路由，不能接入 Provider。
- `DQ-22-03B` 决定是否开放质量 Profile。

### 实施范围

- 服务端版本化 Route Policy。
- `task_type + quality_profile -> registered candidates`。
- Capability、Region、Sensitivity、Credential status、Budget 的候选过滤。
- Route Version 写入 Run/Step/Trace。
- 禁止任意 Provider/Model 直通。
- 可选受控 quality profile；不开放任意用户模型选择。

### 预计涉及模块

- `packages/contracts/json-schema/ai-outputs/` 或 Provider governance Schema
- `ai_service/src/mysteryverse_ai/providers/`
- `ai_service/src/mysteryverse_ai/agent_runtime/`
- `ai_service/src/mysteryverse_ai/context/`
- `backend/internal/ai/client/`（请求字段）

### 数据库变更

- 首版 Route Policy 可静态版本化。
- 若动态 Active Pointer：Route Policy Version/Activation/Audit 表。
- Run/Step/Trace 增加实际 Route Version 和候选选择摘要。
- 不得与 Go 游戏权威状态表混写。

### 测试要求

- 任意 Provider/Model 请求被拒绝。
- 未登记 Route/Profile 拒绝。
- Capability、Region、Sensitivity、Credential、Budget 组合过滤。
- Route Version 固定与回放。
- 跨服务 Go/Python DTO 兼容。

### 验收标准

- 调用方不能覆盖 Route 选择。
- 每个实际调用能追踪 Route Key/Version/Candidate。
- 未满足安全条件时 fail-closed。
- Fallback 未实现前不会发生跨 Provider 切换。

### 回滚策略

- 切回上一已批准 Route Policy Version。
- 关闭 Profile 入口并恢复默认 Route。
- 已开始 Run 保持原版本或显式失败，不静默漂移。

### 禁止事项

- LLM 动态路由。
- 客户端指定任意 Provider/Model。
- Route 只按价格选择而忽略 Region/Sensitivity。
- 未审批 Route 直接用于真实数据外发。

## 7. Phase 4 Budget & Concurrency

### 前置审批

- `DQ-22-04A`
- `DQ-22-04C`
- `DQ-22-04B` 与 timeout/retry 相关的批准范围
- `DQ-22-03A` Route Version 与 `DQ-22-07A` 关联字段方向。

### 实施范围

- Run 级输入/输出/总 Token 硬预算。
- Run 级费用预算、总时长、模型调用次数。
- Provider 全局并发和速率限制。
- 调用前 check、预留、调用后结算。
- 预算耗尽稳定错误码。
- Provider concurrency lease/rate limit coordination。

### 预计涉及模块

- `ai_service/src/mysteryverse_ai/providers/`
- `ai_service/src/mysteryverse_ai/agent_runtime/`
- `ai_service/src/mysteryverse_ai/persistence/`
- `ai_service/src/mysteryverse_ai/security/`（Redis 协调基础）
- `packages/contracts/`
- `docs/DATABASE_DESIGN.md`

### 数据库变更

- Run 预算快照/Usage 关联字段。
- 调用次数/费用累计或从 Usage 聚合的权威设计。
- Provider 并发配额可放 Redis 协调，但权威预算/审计必须可从 MySQL 恢复。
- 不提前创建未经 `07B` 批准的完整 Usage 表（本阶段若需要最小预算表，必须
  单独批准）。

### 测试要求

- Token、费用、时长、调用次数分别耗尽。
- 并发下不超额；多实例配额一致。
- Redis 不可用 fail-closed 或明确定义降级。
- 预算耗尽不触发未批准 Fallback。
- Usage 部分写入与失败状态可追踪。
- 边界值与竞态测试。

### 验收标准

- 任一预算耗尽后不再发起新模型调用。
- 多 Worker 并发测试证明 Provider 限制生效。
- `BUDGET_EXHAUSTED`/`QUOTA_EXCEEDED` 稳定、retryable=false。
- Go 能收到结构化失败摘要。

### 回滚策略

- 调回上一批准预算 Profile。
- 禁用未批准并发策略并恢复安全上限。
- 不删除已发生 Usage/审计；已开始 Run 的阈值变更需显式政策。

### 禁止事项

- 仅事后统计而不阻止超支。
- 无限重试或并发。
- 用 Fallback 重置预算。
- 把 Redis 作为唯一权威预算/Usage 账本。

## 8. Phase 5 Retry / Circuit Breaker / Fallback

### 前置审批

- `DQ-22-04B`
- `DQ-22-06A`
- `DQ-22-06B`
- `DQ-22-03C`
- 若负责人补充 `DQ-22-06C`，该 ID 必须单独批准。
- DQ-18 Schema compatibility 能力。

### 实施范围

- 分层 deadline、Retry-After、jitter、有限 retry。
- Provider + Model + Region 维度 Circuit Breaker。
- 稳定错误 taxonomy。
- Fallback 默认关闭，最多一次，候选预注册且 Schema/Region/Sensitivity/Budget
  兼容。
- Fallback state、attempt、最终 Provider/Usage 可审计。

### 预计涉及模块

- `ai_service/src/mysteryverse_ai/providers/retrying.py`
- `ai_service/src/mysteryverse_ai/providers/`
- `ai_service/src/mysteryverse_ai/agent_runtime/`
- `ai_service/src/mysteryverse_ai/observability/`
- `packages/contracts/`

### 数据库变更

- Step Attempt/Route/Usage 记录 retry/fallback 原因和候选。
- Circuit Breaker 短期状态可放 Redis，不作为长期审计权威。
- 若引入阈值配置表，必须有版本与审计。

### 测试要求

- 429 Retry-After、5xx、timeout、jitter、deadline。
- 4xx 安全/策略错误不 retry。
- Circuit Breaker open/half-open/close 与多实例协调。
- Fallback 默认关闭、最多一次、Schema/Region 不兼容拒绝。
- 重复副作用防护与 Attempt 审计。
- 故障注入和取消。

### 验收标准

- 无无限重试/无限 Fallback。
- 每次重试与 Fallback 都受剩余预算和 deadline 约束。
- 输出 Schema 不因 Fallback 改变。
- 所有失败可归类并关联 Run/Step。

### 回滚策略

- 关闭 Fallback 并恢复 primary-only。
- 恢复上一批准 Retry/Circuit Profile。
- 保留失败 Attempt/审计，不删除故障证据。

### 禁止事项

- 多级自动 Fallback。
- 跨 Region 或敏感级别 Fallback。
- 对不可重试安全错误重试。
- 在副作用未幂等时重复执行。

## 9. Phase 6 Usage & Cost Audit

### 前置审批

- `DQ-22-07A`
- `DQ-22-07B`
- `DQ-22-07C`
- `DQ-22-05C`
- DQ-21 Retention/Audit 基础。

### 实施范围

- 正式 `llm_usage_records` Migration。
- Run/Step/Provider/Model/Route/Registry/Region 关联。
- Token、Cost、Currency、Pricing Version、request status、error code、latency。
- Append-only 或独立保护的审计策略。
- 受控 Admin/Auditor 查询与导出。
- Retention/Delete/Backup/Restore 边界。

### 预计涉及模块

- `backend/migrations/`
- `ai_service/src/mysteryverse_ai/persistence/`
- `ai_service/src/mysteryverse_ai/agent_runtime/`
- `ai_service/src/mysteryverse_ai/observability/`
- `packages/contracts/json-schema/`
- `backend/internal/`（若 Go Admin 查询）
- `docs/DATABASE_DESIGN.md`
- `docs/API_DESIGN.md`

### 数据库变更

- 新增 `llm_usage_records` 或经审批的等价表结构。
- Pricing Version/Currency。
- 必要索引：Run/Created、Provider/Model/Created、Trace/Request。
- 不保存 Prompt/Completion/Secret。
- Migration Up/Down/Up 与历史数据兼容策略。

### 测试要求

- Migration、唯一/幂等策略、金额精度、Token/成本。
- Run/Step/Trace 关联。
- Append-only/不可篡改访问策略。
- Admin 角色、跨租户、敏感字段屏蔽。
- Retention/Cleanup/Backup/Restore。
- 失败/重试/Fallback 的 Usage 不重复计算。

### 验收标准

- 一次模型调用可被 Usage 完整关联。
- 费用可按 Pricing Version 复算。
- 审计访问受角色控制且无正文。
- CI 在真实 MySQL 上通过 Migration 与集成测试。

### 回滚策略

- Migration Down 时保护审计数据或采用向前修复。
- Pricing 以新版本修正，不改写历史。
- 审计访问权限收紧可立即生效。

### 禁止事项

- 未批准就建正式 Usage Migration。
- 在 Usage 中保存 Prompt/Completion。
- 让开发人员无审计地读取全部 Provider 数据。
- 用 Trace 文本代替结构化 Usage。

## 10. Phase 7 Data Governance Enforcement

### 前置审批

- `DQ-22-05A`
- `DQ-22-05B`
- `DQ-22-05C`
- DQ-15 SecretPayload/AAD 仍保持未批准时，D2 继续阻断。
- ADR-008 PlayerContext 仍 Proposed 时，不得持久化或外发私密上下文。

### 实施范围

- D0-D4 矩阵强制执行。
- Provider Region allowlist、跨境阻断。
- Go 授权 Context 与 Provider policy 双重检查。
- Prompt/Completion 默认不持久化；Hash/摘要/Usage。
- 日志/Trace/错误/Admin/Backup 数据分级和脱敏。
- D3/D4 硬阻断；D2 默认阻断。

### 预计涉及模块

- `ai_service/src/mysteryverse_ai/context/`
- `ai_service/src/mysteryverse_ai/security/`
- `ai_service/src/mysteryverse_ai/observability/`
- `ai_service/src/mysteryverse_ai/providers/`
- `packages/contracts/json-schema/`
- `backend/internal/ai/client/`
- `docs/architecture/security-and-permissions.md`

### 数据库变更

- Run/Step/Usage 增加 sensitivity class、policy version、region、blocked reason 摘要。
- 不增加 Prompt/Completion 正文字段，除非另获独立批准。
- D2+ 私密正文持久化必须先完成 DQ-15/ADR-008。

### 测试要求

- D0-D4 表驱动测试。
- 客户端伪造 sensitivity/region 无效。
- D2/D3/D4 默认阻断与 fail-closed。
- 日志、Trace、错误、Usage、Admin、Backup 脱敏。
- Region/Fallback 不越界。
- Provider policy version 审计。

### 验收标准

- D0/D1 仅在全部授权条件下外发。
- D2 默认阻断，D3/D4 无外发路径。
- Region、Retention、Training policy 可审计。
- 无敏感正文进入普通日志/Trace/Usage。

### 回滚策略

- 立即收紧到默认阻断。
- 降低 Allowlist/Region 只在新政策版本下生效。
- 清理误存正文需单独审批，不能删除审计元数据。

### 禁止事项

- 用 `allow_restricted_model_context` 代替正式政策。
- 未批准发送 D2/D3/D4。
- 在 Provider 请求/响应日志保存正文。
- 用用户输入决定 Region/Sensitivity。

## 11. Phase 8 Real Provider Verification

### 前置审批

- 本路线图 Phase 1-7 的相关原子项已批准并完成目标测试。
- DQ-22 整体进入负责人批准的实施范围。
- Provider 合同、Region、KMS/Secret Manager 目标和生产数据政策明确。
- DQ-20 仍不能因 Phase 8 自动解禁；外部 MCP 需单独批准。
- ADR-008 和 DQ-15 未批准时，D2+ 仍禁止外发。
- AI DM 仍是独立门禁；Provider 验证不等于 AI DM 获准。

### 实施范围

- 真实 Provider Adapter conformance。
- 生产 KMS/Secret Manager Reference 与轮换/撤销演练。
- Region/跨境政策验证。
- 预算、rate limit、circuit breaker、有限 Fallback 验证。
- Usage/Cost/Audit 真实记录。
- 低敏 D0/D1 合同测试；不默认发送私密内容。
- Release/Rollback/Incident playbook。

### 预计涉及模块

- `ai_service/src/mysteryverse_ai/providers/`
- `ai_service/src/mysteryverse_ai/config.py`
- `ai_service/src/mysteryverse_ai/security/`
- `ai_service/src/mysteryverse_ai/observability/`
- `ai_service/src/mysteryverse_ai/persistence/`
- `deploy/`
- `.github/workflows/`
- `docs/architecture/`

### 数据库变更

- 只使用已批准 Migration；不得在 Release 时自动改 Schema。
- 真实 Usage/Audit 可在验证环境写入；生产数据需要同意与保留政策。
- Backup/Restore 和 Retention 独立验证。

### 测试要求

- 真实 Provider 最小低敏请求/响应。
- OpenAI-compatible 真实合同行为与错误映射。
- KMS 读取、轮换、撤销、故障 fail-closed。
- Region allowlist 与跨境阻断。
- 预算、限额、熔断、一次 Fallback。
- Usage/Cost/Trace 关联。
- Secret/Prompt 泄漏扫描。
- Provider 不可用、429、timeout、异常响应。
- Rollback 与运行中 Run 的兼容。

### 验收标准

- 只对 D0/D1 完成真实 Provider 验证。
- 真实 KMS/Secret Manager 有可复现证据，状态从 `NOT VERIFIED` 更新。
- 实际 Region 与合同一致。
- 费用/Token/请求状态可审计。
- 故障与 Fallback 不越过 Budget/Region/Sensitivity。
- Release 可回滚，未影响 DQ-21 权威状态与事件。
- 单独记录 Production Verification 结果，不等于 Exactly-once。

### 回滚策略

- 立即 Disable Provider/Route，回退上一批准 Registry/Route/Credential Version。
- 撤销 Secret，阻断新调用。
- 保留审计与 Usage，不删除异常证据。
- 执行 Release Rollback 和 Incident 记录。

### 禁止事项

- 未批准发送 D2/D3/D4。
- 将 MockTransport 测试当作真实 Provider 验证。
- 将 Hosted CI 验证当作 Production Verification。
- 开启无限 Retry/Fallback。
- 无合同、无 Region、无 KMS、无费用审计直接上线。
- 宣称 Exactly-once。

## 12. 跨阶段数据库与 Contracts 顺序

建议变更顺序：

1. Registry/Capability/Adapter Schema 与 fixture。
2. Credential Reference/lifecycle DTO 与 Migration 候选。
3. Route Policy/Version 字段。
4. Budget/Attempt/Trace 关联字段。
5. Failure taxonomy/契约错误码。
6. Usage/Cost Migration 与 Admin/Audit Contract。
7. Sensitivity/Region/Retention 字段与强制校验。
8. 真实 Provider Verification 证据。

任何跨 Go/Python/React 的字段必须在 `packages/contracts` 先定义并生成三端类型；
不得在三个服务各自手写一套长期独立 DTO。

## 13. 测试与证据门禁

每个阶段至少需要：

- Unit tests。
- 失败路径和权限测试。
- Contract/schema drift 测试。
- 真实 MySQL/Redis Integration（涉及状态、预算、Usage、审计时）。
- 多实例/并发测试（涉及 lease、rate limit、circuit breaker、budget 时）。
- 敏感信息泄漏测试。
- Git Diff 与文档状态检查。

证据必须可复现：

- 命令与版本。
- Test/CI Run ID。
- 使用的环境类型（Mock、Hosted CI、Staging、Production）。
- 未验证项明确标为 `NOT VERIFIED`。

## 14. 文档状态更新规则

每个阶段完成后才能更新：

- `docs/TASKS.md` 的实际变更、命令、结果、证据和剩余风险。
- `docs/architecture/DECISION-BASELINE.md` 的 DQ-22 门禁。
- `docs/architecture/gate-ai-checklist.md` 的逐项证据。
- ADR-011 的状态与决策文本（获批后）。
- Contracts/API/Database/UI 对应设计文档。

不得仅因代码存在就把 Decision 改为 APPROVED。Decision 状态由负责人批准，
实现状态由代码/测试证据决定，Production Verification 由真实环境证据决定。

## 15. 路线图完成定义

DQ-22 路线图整体不能以“代码写完”判定完成。完成定义至少包括：

- 所有 Approved 原子项都有实现、测试、文档和安全审查证据。
- 所有未批准项仍保持门禁，不被当作默认能力。
- 真实 Provider 数据边界、KMS、Region、Budget、Usage/Audit 有环境证据。
- Production Verification 单独完成，不沿用 Hosted CI 结论。
- DQ-20、ADR-001/004/005/008 与 AI DM 仍按各自门禁独立评估。
