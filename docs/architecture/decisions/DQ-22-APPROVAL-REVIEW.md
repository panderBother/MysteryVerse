# DQ-22 Provider Governance Owner Approval Review

> 状态：PROPOSED / PENDING OWNER APPROVAL
> 日期：2026-11-28
> 文档类型：Owner Approval Readiness Review
> 仓库基线：`562e7330154f241f879aeb152b9c511afdf3d4c2`
> 适用门禁：DQ-22 Owner approval only

## 1. 审批摘要

本文件把当前仓库中实际存在的 19 个 DQ-22 原子决策整理成可供负责人逐项审批的
完整材料。它不批准任何决策，不改变 Provider、Runtime、数据库或真实凭据，也不
构成 Production Verification。

当前结论：

- 已实现并通过测试的能力是 Provider-neutral interface、Mock Provider、
  OpenAI-compatible HTTP Adapter、有限 Retry、timeout、Context D3/D4 默认过滤、
  Trace 脱敏和 DQ-21 Run/Step/Checkpoint 持久化基础。
- OpenAI-compatible Adapter 只经过 `httpx.MockTransport` 验证，没有真实供应商
  合同或真实 API Key 验证。
- Provider Registry、生产 Secret Reference、Route Policy、Budget、Circuit
  Breaker、Fallback、Region Policy、正式 `llm_usage_records` 和 Provider 审计
  权限尚未实现。
- DQ-22 当前仍为 `PROPOSED`。本文件所有审批位置均为 `PENDING`。
- 提示词列出了 `DQ-22-02C` 与 `DQ-22-06C`，但仓库审批清单不存在这两个 ID。
  本文件不会创建或推测它们；负责人必须先确认是否需要补充。

审批位置只允许使用：

- `APPROVED`：负责人明确批准当前推荐方案。
- `REJECTED`：负责人明确拒绝当前推荐方案。
- `NEEDS_REVISION`：方向可继续，但内容必须修改后重新审批。
- `PENDING`：尚无负责人决定，禁止据此实施。

## 2. 当前生产能力与缺口

| 能力 | 当前状态 | 证据 | 与 DQ-22 的关系 |
| --- | --- | --- | --- |
| Provider-neutral interface | IMPLEMENTED / TEST-VERIFIED | `ai_service/src/mysteryverse_ai/providers/models.py` | 可作为 Registry/Adapter 的基础 |
| Mock Provider | IMPLEMENTED / TEST-VERIFIED | `providers/mock.py`、`tests/test_providers.py` | 仅测试/本地，不是生产证明 |
| OpenAI-compatible Adapter | IMPLEMENTED / MOCK-TRANSPORT VERIFIED | `providers/openai_compatible.py` | 真实 Provider `NOT VERIFIED` |
| Retry | PARTIAL | `providers/retrying.py` | 缺 Retry-After、jitter、Circuit Breaker、Fallback |
| Credential configuration | PARTIAL | `Settings.model_api_key: SecretStr` | 无 KMS Reference、轮换、撤销、审计 |
| Provider/Model Registry | NOT_IMPLEMENTED | `Settings.model_provider`、单一 `model_name` | DQ-22-01 未批准 |
| Route Policy | NOT_IMPLEMENTED | 无路由策略对象或版本 | DQ-22-03 未批准 |
| Budget/Quota | NOT_IMPLEMENTED | 仅 timeout、max steps、max output tokens | DQ-22-04 未批准 |
| Data Governance | PARTIAL / BLOCKED | D3/D4 Context 默认过滤 | D2 及正式外发政策未批准 |
| Usage/Cost Audit | PARTIAL | Trace/Step Token 元数据 | `llm_usage_records` 未迁移、未写入 |
| Provider Audit Access | NOT_IMPLEMENTED | 无 Provider 审计角色/API | DQ-22-07C 未批准 |
| Production Deployment | NOT VERIFIED | 无生产发布/KMS/Region 证据 | 不能宣称 Production Verified |

### 2.1 不是既有事实的能力

以下能力只存在于候选设计，不得在实现或对外说明中当作已完成：

- 静态 Provider Registry 不是当前配置权威源。
- `model_name` 不是已批准的 Model 白名单。
- `SecretStr` 不是生产 KMS/Secret Manager 治理。
- `allow_restricted_model_context` 不是 D2/D3/D4 外发授权。
- Retry 不是 Circuit Breaker，也不是有限 Fallback。
- Trace 中的 Token 记录不是正式 Usage/Cost 账本。
- DQ-21 的 Hosted CI 成功不代表真实 Provider 或生产环境已验证。

## 3. 审批材料完整性

### 3.1 统一完整性标准

每个原子决策必须包含以下 12 项。第 5 节逐项提供：

1. 唯一 Decision ID。
2. 决策背景。
3. 当前实现状态。
4. 可选方案。
5. 推荐方案。
6. 推荐理由。
7. 对数据库的影响。
8. 对 API / Contracts 的影响。
9. 对安全和数据治理的影响。
10. 对后续任务的依赖。
11. 验收标准。
12. 回滚或变更策略。

### 3.2 实际原子 ID

| 决策域 | 实际 ID |
| --- | --- |
| Registry / Adapter / Capability | `DQ-22-01A`、`DQ-22-01B`、`DQ-22-01C` |
| Credential | `DQ-22-02A`、`DQ-22-02B` |
| Routing | `DQ-22-03A`、`DQ-22-03B`、`DQ-22-03C` |
| Budget / Retry | `DQ-22-04A`、`DQ-22-04B`、`DQ-22-04C` |
| Data Governance | `DQ-22-05A`、`DQ-22-05B`、`DQ-22-05C` |
| Failure Governance | `DQ-22-06A`、`DQ-22-06B` |
| Observability / Audit | `DQ-22-07A`、`DQ-22-07B`、`DQ-22-07C` |

总计 19 项。

### 3.3 已发现的审批材料缺口

| 缺口 | 当前证据 | 影响 | 处理要求 |
| --- | --- | --- | --- |
| 提示词包含 21 个编号，仓库只有 19 个 | 无 `DQ-22-02C`、无 `DQ-22-06C` | 负责人无法判断是否遗漏 Credential/Failure 原子项 | 负责人确认“不需要”或定义新项；不得自行补写 |
| 原 Approval Checklist 只有摘要 | `docs/architecture/DQ-22-APPROVAL-CHECKLIST.md` | 原表未逐项提供全部 12 个审批字段 | 以本文件作为详细审批包；Checklist 保留为 ID inventory |
| 存在两套 Phase 1 文档目录 | `docs/architecture/` 与 `docs/architecture/decisions/` | 可能出现链接和维护分叉 | 本文件只引用 `docs/architecture/decisions/`；不删除历史材料 |
| 缺失正式 ADR-011 批准记录 | DQ-22 Decision Review 仅提出候选 ADR | Provider 治理没有 Accepted ADR | 审批后单独创建并批准 ADR，不能在审批前冻结 |
| 生产 KMS/Region/发布未验证 | DQ-19/DQ-21 文档明确 `NOT VERIFIED` | 政策批准不等于基础设施验证 | 只可标记 Policy Approved；Production 仍 `NOT VERIFIED` |
| Usage 表仅存在于数据库设计 | `DATABASE_DESIGN.md` 有 `llm_usage_records`，迁移不存在 | 无法核算真实费用和供应商审计 | `DQ-22-07B` 批准后再新增迁移 |
| 当前 Trace/Step 字段不足以完整关联 Provider/Route | `00009_ai_runtime_persistence.sql` | 费用、区域、Provider Request ID 难以审计 | 通过 DQ-22-07 独立迁移补齐 |
| 没有负责人书面审批样本 | 当前所有 DQ-22 状态均为 PROPOSED | 无法区分“已讨论”和“已批准” | 使用第 12 节逐项记录 |

## 4. 原子决策状态总表

| Decision ID | 决策标题 | 推荐状态位置 | 当前审批状态 |
| --- | --- | --- | --- |
| `DQ-22-01A` | Provider Registry 权威源 | 第 5.1 节 | PENDING |
| `DQ-22-01B` | Adapter 扩展边界 | 第 5.2 节 | PENDING |
| `DQ-22-01C` | Capability Schema | 第 5.3 节 | PENDING |
| `DQ-22-02A` | 生产凭据来源 | 第 5.4 节 | PENDING |
| `DQ-22-02B` | 凭据生命周期 | 第 5.5 节 | PENDING |
| `DQ-22-03A` | Route Policy 权威与版本 | 第 5.6 节 | PENDING |
| `DQ-22-03B` | 用户模型选择权限 | 第 5.7 节 | PENDING |
| `DQ-22-03C` | Fallback 策略 | 第 5.8 节 | PENDING |
| `DQ-22-04A` | 预算范围与配额 | 第 5.9 节 | PENDING |
| `DQ-22-04B` | Timeout / Retry 策略 | 第 5.10 节 | PENDING |
| `DQ-22-04C` | 预算耗尽行为 | 第 5.11 节 | PENDING |
| `DQ-22-05A` | D0-D4 外发矩阵 | 第 5.12 节 | PENDING |
| `DQ-22-05B` | 数据区域与跨境策略 | 第 5.13 节 | PENDING |
| `DQ-22-05C` | Prompt / Completion 保留 | 第 5.14 节 | PENDING |
| `DQ-22-06A` | Retry / Circuit Breaker 状态治理 | 第 5.15 节 | PENDING |
| `DQ-22-06B` | 失败码与降级分类 | 第 5.16 节 | PENDING |
| `DQ-22-07A` | Provider Trace 关联 | 第 5.17 节 | PENDING |
| `DQ-22-07B` | Usage / Cost 持久化 | 第 5.18 节 | PENDING |
| `DQ-22-07C` | Provider 审计访问控制 | 第 5.19 节 | PENDING |

## 5. 原子决策逐项审批材料

### 5.1 DQ-22-01A Provider Registry 权威源

| 审批字段 | 内容 |
| --- | --- |
| Decision ID | `DQ-22-01A` |
| 决策背景 | 当前 Provider 与模型由 Settings enum 和单一 `model_name` 决定，缺少可审计的唯一注册源。 |
| 当前实现状态 | `NOT_IMPLEMENTED`。Factory 只识别 `mock` 与 `openai_compatible`；`model_name` 是自由字符串。 |
| 可选方案 | A. 版本化静态 Registry；B. DB-only Registry；C. 静态 Registry + DB Active Pointer。 |
| 推荐方案 | A 作为 MVP 权威定义源，预留 C 的 Active Pointer 能力。DB 只能切换已批准 Registry 版本，不能定义新 Provider/Model。 |
| 推荐理由 | 定义可代码评审、可 CI 校验、可复现并可回滚；同时为后续受控启停保留最小扩展点。 |
| 数据库影响 | 首版不要求新增 DB 表。启用 Active Pointer 时才需要 Registry Version/Active Pointer 审计迁移。 |
| API / Contracts 影响 | 内部 Registry DTO 先行；若 Provider/Model/Registry Version 跨服务，必须进入 `packages/contracts`。公共 API 不返回 Secret 或内部调用配置。 |
| 安全 / 数据治理影响 | 阻断任意 Provider/Model 字符串进入调用链；Registry 不保存 Secret，只保存 Credential Reference ID。 |
| 后续任务依赖 | 依赖 DQ-18 版本治理；被 `01B`、`01C`、`03A`、`04A`、`07A/07B` 依赖。 |
| 验收标准 | Registry Schema 可校验；重复/未知 Provider/Model 被拒绝；Registry Version 可追踪；Run/Step 固定实际版本；CI 可检测漂移。 |
| 回滚 / 变更策略 | 发布新 Registry Version，禁止原地改写旧版本；Active Pointer 只允许切回已批准版本；安全撤回通过显式状态和审计完成。 |
| 审批状态 | PENDING |

### 5.2 DQ-22-01B Adapter 扩展边界

| 审批字段 | 内容 |
| --- | --- |
| Decision ID | `DQ-22-01B` |
| 决策背景 | 当前只有内置 Mock 与 OpenAI-compatible Adapter；没有允许动态加载代码或远程插件的能力边界。 |
| 当前实现状态 | `PARTIAL`。Factory 只构造内置实现，但无 Adapter Version、Conformance Suite 或 Registry Binding。 |
| 可选方案 | A. 仅代码评审后的 built-in Adapter；B. 受控运行时 Adapter 注册；C. 远程插件/动态代码加载。 |
| 推荐方案 | A。Adapter 必须随应用版本发布，并通过统一 conformance tests。 |
| 推荐理由 | 避免供应链、代码执行、权限提升、数据外发和版本漂移风险；符合当前模块化单体部署。 |
| 数据库影响 | 无必需表；Adapter ID/Version 可写入 Run/Step 元数据或 Registry Version。 |
| API / Contracts 影响 | 无公开插件 API；跨服务若需要 Adapter 摘要，只暴露已登记 ID/Version，不暴露实现路径。 |
| 安全 / 数据治理影响 | 禁止模型、用户或远程配置加载任意代码；Adapter 不得自行读取 Secret 或选择 Route。 |
| 后续任务依赖 | 依赖 `01A`；被真实 Provider 接入、Conformance、Security Review 依赖。 |
| 验收标准 | 未登记 Adapter 拒绝实例化；Adapter Conformance 覆盖 generate/stream/error/timeout；不能绕过 Credential Resolver 或数据策略。 |
| 回滚 / 变更策略 | 禁用或撤回 Adapter Version；历史 Run 固定原 Adapter Version；禁止修改已发布 Adapter 行为而不升版本。 |
| 审批状态 | PENDING |

### 5.3 DQ-22-01C Capability Schema

| 审批字段 | 内容 |
| --- | --- |
| Decision ID | `DQ-22-01C` |
| 决策背景 | 当前没有模型能力、区域、JSON Schema、Streaming、Tool 或敏感等级支持声明，Route 无法安全选择模型。 |
| 当前实现状态 | `NOT_IMPLEMENTED`。只有单一 `model_name` 与 HTTP payload 的隐含假设。 |
| 可选方案 | A. 平台维护版本化 Capability Schema；B. Provider 自报能力且直接信任；C. 不建模能力。 |
| 推荐方案 | A。能力由平台登记并通过 conformance tests，Provider 自报只能作为待核验输入。 |
| 推荐理由 | 路由、Fallback、Schema 兼容、区域与数据治理都需要可信能力事实。 |
| 数据库影响 | 首版能力可随 Registry Version 存储；若形成动态 Registry，需 Capability Version 与审计字段。 |
| API / Contracts 影响 | Capability Schema 作为内部或 Contracts 受控 Schema；不允许自由 JSON 直接进入 Route。 |
| 安全 / 数据治理影响 | 明确 Sensitivity Allowlist、Region、Tool、Streaming 和 JSON 支持，防止能力误用越过安全边界。 |
| 后续任务依赖 | 依赖 `01A`；被 `03A/03C`、`05A/05B`、`06A`、真实 Provider 验证依赖。 |
| 验收标准 | Schema 版本化；未知能力拒绝；能力声明与 Adapter conformance 一致；Route/Fallback 只能读取已登记能力。 |
| 回滚 / 变更策略 | 发布新 Capability Version，旧 Run 固定旧版本；能力降级不得静默影响运行中 Run，安全撤回需要显式审计。 |
| 审批状态 | PENDING |

### 5.4 DQ-22-02A 生产凭据来源

| 审批字段 | 内容 |
| --- | --- |
| Decision ID | `DQ-22-02A` |
| 决策背景 | 当前 Provider Key 通过 `Settings.model_api_key: SecretStr` 从环境变量读取，无法满足生产轮换、撤销和访问审计。 |
| 当前实现状态 | `PARTIAL`。SecretStr 防止普通日志泄漏；无 Secret Reference、KMS 或唯一 Resolver。 |
| 可选方案 | A. 环境变量 SecretStr；B. 配置文件；C. KMS/Secret Manager Secret Reference；D. KMS 加密后存业务 DB。 |
| 推荐方案 | C。生产只保存 Reference ID/Version；Secret Value 留在 KMS/Secret Manager。A 仅用于隔离的 development/test。 |
| 推荐理由 | 支持最小权限、审计、轮换和撤销；避免 Secret 进入 Registry、MySQL、日志或 Trace。 |
| 数据库影响 | 只能持久化 Credential ID、Reference、Version、状态、时间和审计，不保存 Secret Value。 |
| API / Contracts 影响 | Credential Reference DTO 可跨内部服务；公共 API 永不返回 Secret；Admin 操作使用受控审计接口。 |
| 安全 / 数据治理影响 | 唯一 Credential Resolver、Service Identity、最小权限和读取审计；生产 KMS 当前仍 `NOT VERIFIED`。 |
| 后续任务依赖 | 依赖 DQ-19 KMS 抽象；被 `02B`、真实 Provider、Production Deployment 依赖。 |
| 验收标准 | Registry/DB/日志/Trace 无 Secret；普通 Adapter 不能直接读取 KMS；Resolver 权限与审计测试通过；KMS 故障 fail-closed。 |
| 回滚 / 变更策略 | 切回上一有效 Credential Version；Revoked/Expired 不得恢复为有效；Reference 变更必须产生审计。 |
| 审批状态 | PENDING |

### 5.5 DQ-22-02B 凭据生命周期

| 审批字段 | 内容 |
| --- | --- |
| Decision ID | `DQ-22-02B` |
| 决策背景 | 当前无 Credential Version、轮换重叠窗口、撤销、过期或访问审计。 |
| 当前实现状态 | `NOT_IMPLEMENTED`。替换 Key 依赖配置/部署变更。 |
| 可选方案 | A. 单一长期 Key；B. 手工替换；C. 按 Provider+Environment+Purpose 分域并管理完整生命周期。 |
| 推荐方案 | C。状态至少包含 `ACTIVE`、`ROTATING`、`REVOKED`、`EXPIRED`，生命周期操作可审计。 |
| 推荐理由 | 普通轮换可平滑过渡，安全事件可快速撤销，且不改变已批准 Route/Provider 定义。 |
| 数据库影响 | 需要 Credential Metadata 迁移；只含 Reference/Version/Status/审计时间，不含 Secret。 |
| API / Contracts 影响 | 需要内部 Resolver 与受控 Admin/Audit DTO；跨服务字段必须进 Contracts。 |
| 安全 / 数据治理影响 | Resolver-only Secret access；Revoke 阻断新调用；审计不得记录 Secret 或私密正文。 |
| 后续任务依赖 | 依赖 `02A`；被真实 Provider、Production KMS、Security Operations 依赖。 |
| 验收标准 | 轮换重叠、撤销、过期、Resolver 失败、旧 Version 拒绝和审计测试通过；Run/Step 可追踪 Credential Version。 |
| 回滚 / 变更策略 | 普通轮换切回上一 Active Version；Revoked/Expired 保持不可逆状态；回滚不得恢复已泄露 Secret。 |
| 审批状态 | PENDING |

### 5.6 DQ-22-03A Route Policy 权威与版本

| 审批字段 | 内容 |
| --- | --- |
| Decision ID | `DQ-22-03A` |
| 决策背景 | 当前 Runtime 直接使用单一 Provider/Model 配置，没有任务类型到模型候选的服务端路由。 |
| 当前实现状态 | `NOT_IMPLEMENTED`。不存在 Route Key、Route Version、候选列表或兼容性检查。 |
| 可选方案 | A. 服务端版本化 Route Policy；B. 调用方任意指定 Provider/Model；C. LLM 动态路由。 |
| 推荐方案 | A。Go/Python 调用方提交 `task_type` 与批准的质量 Profile，由服务端 Route Policy 选择已登记候选。 |
| 推荐理由 | 可审计、可回归、可限制成本，并防止用户、Prompt 或模型获得路由权限。 |
| 数据库影响 | 首版 Route Policy 可版本化配置；若动态激活，需要 Policy Version/Active Pointer 审计；Run/Step 需记录实际 Route Version。 |
| API / Contracts 影响 | 请求不得携带任意 Provider/Model；跨服务 Route Summary 必须进入 Contracts；错误码需稳定。 |
| 安全 / 数据治理影响 | 路由必须同时检查 Capability、Region、Sensitivity、Budget 和 Credential Status，不能只看价格或延迟。 |
| 后续任务依赖 | 依赖 `01A/01C`、`04A`、`05A/05B`；被 `03B/03C`、真实 Provider 和 Usage 依赖。 |
| 验收标准 | 未登记 Route/Model 拒绝；Route Version 可追踪；Run 固定版本；跨区域/敏感级别候选被过滤。 |
| 回滚 / 变更策略 | 发布新 Route Version 或切回已批准旧版本；已开始 Run 不静默换 Route；安全撤回显式审计。 |
| 审批状态 | PENDING |

### 5.7 DQ-22-03B 用户模型选择权限

| 审批字段 | 内容 |
| --- | --- |
| Decision ID | `DQ-22-03B` |
| 决策背景 | 当前浏览器请求没有模型选择字段，但未来产品可能希望提供质量档位或模型偏好。 |
| 当前实现状态 | `NOT_IMPLEMENTED / SAFE DEFAULT`。现有调用链不允许浏览器指定任意 Provider/Model。 |
| 可选方案 | A. MVP 不允许任意模型，最多允许已批准 Profile；B. 用户可选择任意 Provider/Model；C. 完全隐藏任何选择。 |
| 推荐方案 | A。MVP 默认不开放任意选择；如启用体验选项，只允许服务端已批准 Profile。 |
| 推荐理由 | 避免用户绕过成本、区域和敏感数据政策，同时保留受控产品体验空间。 |
| 数据库影响 | MVP 无必需表；若启用 Profile，可记录请求 Profile 与实际 Route Version，不保存模型秘密。 |
| API / Contracts 影响 | 最多新增受控 `quality_profile` 枚举；禁止 `provider_id`/任意 `model_name` 直通字段。 |
| 安全 / 数据治理影响 | Profile 不能提升 Sensitivity、Region、Tool 或 Budget 权限；权限始终在服务端。 |
| 后续任务依赖 | 依赖 `03A`、`04A`、`05A/05B`；影响 API、UI 与产品体验。 |
| 验收标准 | 任意 Provider/Model 参数被拒绝；非法 Profile 返回稳定错误；实际 Route 由服务端决定并审计。 |
| 回滚 / 变更策略 | 关闭 Profile API 并回退默认 Route；历史 Run 保留原 Profile/Route 记录。 |
| 审批状态 | PENDING |

### 5.8 DQ-22-03C Fallback 策略

| 审批字段 | 内容 |
| --- | --- |
| Decision ID | `DQ-22-03C` |
| 决策背景 | 当前 Retry 只重试同一 Provider 调用；没有跨模型或跨 Provider 降级，也没有兼容性门禁。 |
| 当前实现状态 | `NOT_IMPLEMENTED`。不存在 Fallback Candidate、次数上限或 Schema 兼容证明。 |
| 可选方案 | A. 默认关闭，最多一次预注册兼容候选；B. 多级自动 Fallback；C. 永久禁止 Fallback。 |
| 推荐方案 | A。Fallback 默认关闭；只有 Route Policy 明确启用且候选已预注册时才允许一次。 |
| 推荐理由 | 保留有限可用性提升，同时避免 Schema 漂移、重复副作用、区域违规和无限降级。 |
| 数据库影响 | Run/Step 需记录 Fallback Decision、Candidate、原因与次数；Usage 记录必须区分实际 Provider/Model。 |
| API / Contracts 影响 | 响应保持同一输出 Schema；需要稳定 Fallback 错误/状态字段；不得向客户端暴露供应商内部尝试细节。 |
| 安全 / 数据治理影响 | 候选必须通过 Sensitivity、Region、Credential Status 和 Capability 检查；禁止对同一副作用重复执行。 |
| 后续任务依赖 | 依赖 `01C`、DQ-18 Schema 兼容、`03A`、`04A`、`05A/05B`、`06A/06B`。 |
| 验收标准 | 默认拒绝 Fallback；最多一次；候选未登记/不兼容/跨区域时拒绝；Schema 不一致拒绝；副作用测试证明不重复。 |
| 回滚 / 变更策略 | 关闭 Route 的 Fallback 标志并恢复 primary-only；历史尝试保留审计，不删除失败证据。 |
| 审批状态 | PENDING |

### 5.9 DQ-22-04A 预算范围与配额

| 审批字段 | 内容 |
| --- | --- |
| Decision ID | `DQ-22-04A` |
| 决策背景 | 当前只有单次 timeout、max output tokens 与最大 Agent steps，无法阻止 Run 总 Token、费用、调用次数或并发超支。 |
| 当前实现状态 | `PARTIAL`。有 `budget_ms`、timeout 和 step 上限；无 Token/费用/调用次数/Provider 并发硬预算。 |
| 可选方案 | A. Run 级硬预算 + Provider 全局并发；B. 用户/房间/租户多层配额；C. 仅事后成本统计。 |
| 推荐方案 | A 作为 MVP；B 单独立项，不因 Provider 治理审批自动进入实现。 |
| 推荐理由 | 能以最小数据模型阻止主要超支，并为后续配额公平性保留扩展。 |
| 数据库影响 | 需要 Run 预算字段或预算记录、调用计数与 Usage 关联；若启用多层配额，另需独立 DB 设计。 |
| API / Contracts 影响 | 内部执行限制 DTO；Go 可接收预算摘要；预算耗尽错误码需稳定并纳入 Contracts。 |
| 安全 / 数据治理影响 | 预算检查 fail-closed；预算不能通过 Fallback 重置；Provider 全局并发限制防止资源耗尽。 |
| 后续任务依赖 | 依赖 `01A`、`03A`、DQ-21 Run/Step；被 `04C`、`06A`、`03C` 与生产调用依赖。 |
| 验收标准 | 输入/输出 Token、费用、时长、调用次数和并发边界测试通过；边界前后不产生超支调用；并发测试可证明配额生效。 |
| 回滚 / 变更策略 | 调低默认硬上限并保留可配置项；Rollback 不得关闭审计或删除历史 Usage；已开始 Run 的预算变更需明确策略。 |
| 审批状态 | PENDING |

### 5.10 DQ-22-04B Timeout / Retry 策略

| 审批字段 | 内容 |
| --- | --- |
| Decision ID | `DQ-22-04B` |
| 决策背景 | 当前 RetryingProvider 使用固定指数退避和有限次数，但没有分层 deadline、jitter 或 Retry-After。 |
| 当前实现状态 | `PARTIAL`。`model_max_retries` 与 backoff 存在；无 429 Retry-After 感知和全局 deadline 协调。 |
| 可选方案 | A. 分层 deadline、Retry-After、jitter、有限次数；B. 固定退避；C. 无限重试。 |
| 推荐方案 | A。Run/Step/Provider 各有 deadline，只重试明确 retryable 错误，遵守 Retry-After 并使用 jitter。 |
| 推荐理由 | 防止重试风暴和超时预算穿透，同时保留对瞬态故障的有限恢复能力。 |
| 数据库影响 | Step Attempt 应记录 attempt、deadline、retry reason 与等待时间；不得保存 Prompt/Secret。 |
| API / Contracts 影响 | 稳定错误码与 retryable 信息；客户端不得控制底层无限重试参数。 |
| 安全 / 数据治理影响 | 4xx 安全/策略错误禁止重试；跨 Provider Fallback 不属于本项；每次尝试都受同一数据政策。 |
| 后续任务依赖 | 依赖 `04A`；被 `06A`、`03C`、Provider Invocation 依赖。 |
| 验收标准 | Retry-After、jitter、deadline、最大次数、不可重试 4xx 和超时取消测试通过；Attempt 记录可审计。 |
| 回滚 / 变更策略 | 恢复上一批准 Retry Profile 版本；不得通过增大次数绕过预算；历史 Attempt 保留。 |
| 审批状态 | PENDING |

### 5.11 DQ-22-04C 预算耗尽行为

| 审批字段 | 内容 |
| --- | --- |
| Decision ID | `DQ-22-04C` |
| 决策背景 | 当前没有 Token/费用预算，因此也没有稳定预算耗尽状态。 |
| 当前实现状态 | `NOT_IMPLEMENTED`。仅可能超时或 step 上限失败。 |
| 可选方案 | A. 稳定 `BUDGET_EXHAUSTED`/`QUOTA_EXCEEDED`；B. 自动降级到更便宜模型；C. 忽略预算并继续。 |
| 推荐方案 | A。预算耗尽立即停止新模型调用并返回稳定、可追踪失败。 |
| 推荐理由 | 不伪造成功，不绕过预算，不让 Fallback 变成隐性超支路径。 |
| 数据库影响 | Run/Step 记录预算快照、耗尽维度和最终状态；Usage 保留已发生费用。 |
| API / Contracts 影响 | 错误码、retryable=false、失败维度与 request_id 进入 Contracts；Go 可映射业务错误。 |
| 安全 / 数据治理影响 | 预算耗尽不得触发未批准 Provider/Fallback；失败不能暴露 Prompt、费用内部阈值或 Secret。 |
| 后续任务依赖 | 依赖 `04A`；与 `03C`、`06B`、Go 错误映射联动。 |
| 验收标准 | Token、费用、时长、调用次数耗尽分别测试；不发出额外调用；错误码稳定；部分 Usage 仍可审计。 |
| 回滚 / 变更策略 | 调整预算阈值或错误映射版本，不改变已记录失败事实；不得将失败 Run 伪装为成功。 |
| 审批状态 | PENDING |

### 5.12 DQ-22-05A D0-D4 外发矩阵

| 审批字段 | 内容 |
| --- | --- |
| Decision ID | `DQ-22-05A` |
| 决策背景 | 当前 Context Builder 默认过滤 D3/D4，但没有批准的 D0-D4 真实 Provider 外发矩阵。 |
| 当前实现状态 | `PARTIAL / BLOCKED`。`allow_restricted_model_context` 存在，但不是 D2/D3/D4 审批依据。 |
| 可选方案 | A. D0/D1 条件允许，D2 默认阻断，D3/D4 禁止；B. 全部允许；C. 真实模型全局禁止。 |
| 推荐方案 | A。每次调用必须同时满足 Go 授权、Provider Capability、Region 和 DQ-22 Policy。 |
| 推荐理由 | 保留低敏 AI 能力，同时为私密剧本和角色内容提供 fail-closed 边界。 |
| 数据库影响 | Usage/审计需记录数据等级摘要和 Policy Version，不保存正文；D2 解禁前不得新增明文正文存储。 |
| API / Contracts 影响 | 内部 Context/Trace 使用受限枚举；跨服务需 Contracts 字段；不得让客户端自报 sensitivity。 |
| 安全 / 数据治理影响 | D3/D4 禁止真实 Provider；D2 必须等待 DQ-15、ADR-008 和 Provider policy；日志不记录正文。 |
| 后续任务依赖 | 依赖 DQ-15、ADR-008、`01C`、`05B`；被 `03A/03C`、真实 Provider、AI DM 依赖。 |
| 验收标准 | D0-D4 矩阵测试；客户端伪造等级无效；D3/D4 无例外外发；D2 默认拒绝；审计只保留安全摘要。 |
| 回滚 / 变更策略 | 提高限制立即生效并可阻断新调用；降低限制必须新政策版本和负责人批准；历史决策保留审计。 |
| 审批状态 | PENDING |

### 5.13 DQ-22-05B 数据区域与跨境策略

| 审批字段 | 内容 |
| --- | --- |
| Decision ID | `DQ-22-05B` |
| 决策背景 | 当前没有 Provider Region、部署 Region、数据出境或跨境路由政策。 |
| 当前实现状态 | `NOT_IMPLEMENTED / BLOCKED`。`model_base_url` 不包含区域信任语义。 |
| 可选方案 | A. 环境级 Region allowlist，禁止未批准跨境；B. 不限区域；C. 用户选择区域。 |
| 推荐方案 | A。Route/Fallback 只能选择当前环境已批准 Region 的 Provider/Model。 |
| 推荐理由 | 将区域作为硬性安全属性，防止成本和可用性策略绕过数据边界。 |
| 数据库影响 | Run/Step/Usage 记录实际 Region 和 Policy Version；若动态 Region，需审计配置。 |
| API / Contracts 影响 | 内部 Provider 摘要包含 Region；客户端不得直接选择 Region；错误码区分 REGION_BLOCKED。 |
| 安全 / 数据治理影响 | 跨境、Fallback、D2/D3/D4 均受硬限制；Provider 合同与保留政策需可审计。 |
| 后续任务依赖 | 依赖 `01C`、`05A`；被 `03A/03C`、真实 Provider、DQ-20 数据边界依赖。 |
| 验收标准 | 跨 Region 候选过滤；Fallback 不越区；实际 Region 可追踪；未配置 Region fail-closed。 |
| 回滚 / 变更策略 | 收紧 Region 可立即阻断；扩大 Region 必须新 Policy Version 与负责人批准；保留历史审计。 |
| 审批状态 | PENDING |

### 5.14 DQ-22-05C Prompt / Completion 保留

| 审批字段 | 内容 |
| --- | --- |
| Decision ID | `DQ-22-05C` |
| 决策背景 | 当前普通日志不记录 Payload，但未批准 Prompt/Completion 的持久化、保留和删除政策。 |
| 当前实现状态 | `PARTIAL`。有脱敏和 `log_payloads=false` 默认，无独立内容保留政策。 |
| 可选方案 | A. 默认不持久化正文，只存 Hash/摘要/Usage；B. 短期加密正文；C. 完整持久化。 |
| 推荐方案 | A。原始 Prompt/Completion 持久化必须独立高风险批准；默认只存 Hash、摘要、Usage 和合规元数据。 |
| 推荐理由 | 降低私密剧本、角色本和用户数据泄漏面，并保留可审计成本与质量指标。 |
| 数据库影响 | `llm_usage_records` 不保存正文；若未来保存正文，需独立加密、KMS、AAD、保留和删除设计。 |
| API / Contracts 影响 | Admin/Audit 不暴露正文；Trace/Contracts 使用摘要与引用，不使用任意内容字段。 |
| 安全 / 数据治理影响 | 日志、Trace、DB、备份均不得默认包含正文；删除/保留需与 DQ-21 Audit/Retention 一致。 |
| 后续任务依赖 | 依赖 `05A`、DQ-21 Retention；被 Usage Audit、Provider 审计和 DQ-20 依赖。 |
| 验收标准 | 默认无 Prompt/Completion 入库；脱敏测试覆盖日志/Trace/错误；Hash/摘要可关联；保留清理测试通过。 |
| 回滚 / 变更策略 | 收紧为不保留可立即生效；扩大正文保留必须新决策、加密协议和迁移；删除策略不得删除审计元数据而留下正文。 |
| 审批状态 | PENDING |

### 5.15 DQ-22-06A Retry / Circuit Breaker 状态治理

| 审批字段 | 内容 |
| --- | --- |
| Decision ID | `DQ-22-06A` |
| 决策背景 | 当前有有限 Retry，但没有 Provider/Model/Region 维度 Circuit Breaker 或速率限制。 |
| 当前实现状态 | `PARTIAL`。Retry 仅固定指数退避；无 jitter、Retry-After、熔断和并发保护。 |
| 可选方案 | A. Retry + Circuit Breaker + Provider/Model 状态；B. 只重试；C. 不熔断且无限重试。 |
| 推荐方案 | A。按 Provider + Model + Region 维护有限状态，失败阈值、恢复探测和并发限制可配置。 |
| 推荐理由 | 防止故障放大、重试风暴和跨实例不一致，同时允许受控恢复。 |
| 数据库影响 | 短期熔断状态可放 Redis；持久审计/状态摘要可关联 Run/Step；Redis 不是权威 Usage/审计。 |
| API / Contracts 影响 | 稳定错误/降级状态；Admin 可查询摘要；不得暴露供应商原文或 Secret。 |
| 安全 / 数据治理影响 | 熔断不能绕过数据政策；安全阻断优先于可用性；并发限制不能让租户饥饿失控。 |
| 后续任务依赖 | 依赖 `01A`、`03A`、`04A/04B`；被 `03C`、真实 Provider、告警依赖。 |
| 验收标准 | 阈值、半开恢复、429、5xx、timeout、并发与多实例测试通过；状态变化可审计。 |
| 回滚 / 变更策略 | 禁用熔断或恢复旧阈值 Profile；安全撤回可立即阻断；历史 Run/Attempt 保留故障证据。 |
| 审批状态 | PENDING |

### 5.16 DQ-22-06B 失败码与降级分类

| 审批字段 | 内容 |
| --- | --- |
| Decision ID | `DQ-22-06B` |
| 决策背景 | 当前 ProviderError 只有少量 code/retryable/status_code，未形成跨 Go/Python 的稳定分类。 |
| 当前实现状态 | `PARTIAL`。存在 `AI_TIMEOUT`、`PROVIDER_UNAVAILABLE` 等内部错误，但无完整 taxonomy。 |
| 可选方案 | A. 稳定错误码 + fallback 受 Route Policy 限制；B. 单一 provider_error；C. 无限降级。 |
| 推荐方案 | A。区分 timeout、rate limit、unavailable、invalid output、schema mismatch、data policy、budget、auth/credential 和 cancelled。 |
| 推荐理由 | Go、Python、前端和运维能一致判断 retry、fallback、终止与用户提示，不泄漏供应商原文。 |
| 数据库影响 | Run/Step/Usage 存稳定 error_code/category，不存完整供应商正文。 |
| API / Contracts 影响 | 错误码与 retryable 必须进入 Contracts；Fallback 状态和最终结果保持稳定 Schema。 |
| 安全 / 数据治理影响 | 安全/策略错误不可重试或 Fallback；错误信息不得包含 Prompt、Secret 或敏感正文。 |
| 后续任务依赖 | 依赖 `03A/03C`、`04C`、`05A`、`06A`；被 Go/Python 协议和 AI DM 错误映射依赖。 |
| 验收标准 | 错误分类表驱动测试；retry/fallback 决策一致；未知供应商错误安全归一化；跨服务兼容测试通过。 |
| 回滚 / 变更策略 | 通过错误分类版本扩展，不改变旧 code 语义；客户端按版本兼容；禁止用宽泛 catch-all 替代审计。 |
| 审批状态 | PENDING |

### 5.17 DQ-22-07A Provider Trace 关联

| 审批字段 | 内容 |
| --- | --- |
| Decision ID | `DQ-22-07A` |
| 决策背景 | 当前 Trace 有关联 request/trace/run/step 和 model name，但没有稳定 Provider/Route/Registry/Region 字段。 |
| 当前实现状态 | `PARTIAL`。`AgentTraceStep` 与 DQ-21 Step metadata 可记录部分 Token/model 信息。 |
| 可选方案 | A. `run_id + step_id + provider_id + model_key + route_version` 完整关联；B. 仅 run_id；C. 仅 model name。 |
| 推荐方案 | A，并补充 registry_version、region、credential_ref ID 与 attempt。所有字段进入受控 Trace/Usage Schema。 |
| 推荐理由 | 能重建一次调用的批准配置与实际路由，同时不暴露 Secret 或正文。 |
| 数据库影响 | 需要 Run/Step/Usage 字段或关联表；不得把 LangGraph 内部状态结构直接当跨服务协议。 |
| API / Contracts 影响 | Trace/Usage 摘要 DTO 进入 Contracts；公开响应只暴露必要 request/trace 标识。 |
| 安全 / 数据治理影响 | Trace 只存 ID/Version/状态/Usage，不存 Prompt/Completion/Secret；访问受审计角色约束。 |
| 后续任务依赖 | 依赖 `01A/01B/01C`、`02A`、`03A`、DQ-21；被 `07B/07C` 和 OpenTelemetry 工作依赖。 |
| 验收标准 | 一次调用能关联 Run/Step/Provider/Model/Route/Registry/Region/Credential ID；缺字段时 fail-closed；脱敏测试通过。 |
| 回滚 / 变更策略 | Schema 版本化扩展；旧 Trace 只读兼容；不得回填伪造缺失字段。 |
| 审批状态 | PENDING |

### 5.18 DQ-22-07B Usage / Cost 持久化

| 审批字段 | 内容 |
| --- | --- |
| Decision ID | `DQ-22-07B` |
| 决策背景 | 当前 `cost_usd` 字段存在但 Provider 不计算价格；正式 `llm_usage_records` 仅有设计，没有迁移。 |
| 当前实现状态 | `PARTIAL / NOT_IMPLEMENTED`。Trace/Step 有 Token 元数据；`00009_ai_runtime_persistence.sql` 未创建 Usage 表。 |
| 可选方案 | A. 实现 `llm_usage_records` + Pricing Version；B. 只写 Trace；C. 不记录成本。 |
| 推荐方案 | A。记录 Run/Step/Provider/Model/Route/Region、Token、Cost/Currency/Pricing Version、状态、错误和时延。 |
| 推荐理由 | 生产费用核算、预算校准、供应商审计和故障分析都需要结构化、可关联记录。 |
| 数据库影响 | 需要独立 Usage Migration、索引、金额精度、Pricing Version 和保留策略；不得保存 Prompt/Completion/Secret。 |
| API / Contracts 影响 | Usage DTO 与 Admin/Report 查询进入 Contracts；金额使用十进制字符串或明确 Decimal 表示。 |
| 安全 / 数据治理影响 | 审计记录应有追加写或独立保护机制；访问受管理员/审计角色限制；不得把费用与私密正文绑定。 |
| 后续任务依赖 | 依赖 `07A`、`04A`、`05C`、DQ-21 Retention；生产费用核算必须在迁移和写入验证之后。 |
| 验收标准 | Migration Up/Down/Up；Token/Cost/Currency/Pricing Version 正确；Run/Step 关联；幂等/重复写入策略；保留清理测试。 |
| 回滚 / 变更策略 | Migration 回滚必须保护已存在审计数据；Pricing Version 可新增，不能改写历史费用；Usage 修正用新版本/补偿记录。 |
| 审批状态 | PENDING |

### 5.19 DQ-22-07C Provider 审计访问控制

| 审批字段 | 内容 |
| --- | --- |
| Decision ID | `DQ-22-07C` |
| 决策背景 | 当前没有 Provider/Usage 审计角色、Admin API 或敏感字段访问边界。 |
| 当前实现状态 | `NOT_IMPLEMENTED`。Provider 内部状态只对工程/Runtime 可见，未形成运营审计模型。 |
| 可选方案 | A. 受控管理员/审计角色，不暴露 Prompt/Completion；B. 全部开发可读；C. 无审计访问。 |
| 推荐方案 | A。最小权限、按环境/租户隔离、可审计访问；默认屏蔽 Secret、Prompt、Completion 和私密正文。 |
| 推荐理由 | 满足运营与费用审计，同时避免敏感内容进入后台或横向越权。 |
| 数据库影响 | 需要角色/权限与审计记录关联；Provider Usage/Config 字段分类；无正文。 |
| API / Contracts 影响 | Admin API 需要 Contracts、认证、分页、错误和审计事件；公共 API 不暴露内部配置。 |
| 安全 / 数据治理影响 | 审计访问本身要审计；导出、筛选和排序不得旁路 ACL；敏感字段默认脱敏。 |
| 后续任务依赖 | 依赖 `07A/07B`、DQ-19 Service ACL、ADR-007 运营后台；不能先于 Usage 结构完成。 |
| 验收标准 | 未授权角色拒绝；跨租户拒绝；敏感字段屏蔽；访问审计关联 request/trace；导出测试通过。 |
| 回滚 / 变更策略 | 收紧权限立即生效；撤销审计访问保留访问日志；不得删除历史审计以回滚功能。 |
| 审批状态 | PENDING |

## 6. 七个核心决策域复核

### 6.1 Provider Registry

| 检查点 | 结论 | 缺口 / 审批项 |
| --- | --- | --- |
| 静态 Registry 是否为权威源 | 推荐，但当前未实现 | `01A` PENDING |
| 是否预留 DB Active Pointer | 推荐只切换已批准版本 | `01A` PENDING |
| Provider / Model 版本管理 | 推荐独立版本 | `01A` PENDING |
| 能力白名单 | 平台维护 Capability Schema | `01C` PENDING |
| Adapter 是否限制为内置 | 推荐只允许 reviewed built-in | `01B` PENDING |

### 6.2 Credential

| 检查点 | 结论 | 缺口 / 审批项 |
| --- | --- | --- |
| 生产 KMS / Secret Manager Reference | 推荐，当前无 | `02A` PENDING |
| 创建、读取、轮换、撤销 | 候选完整，但未批准 | `02B` PENDING |
| 访问权限与审计 | 候选 Resolver-only | `02A/02B` PENDING |
| 禁止明文进入日志/Trace/DB | 当前 SecretStr/脱敏是部分证据 | 正式 Credential 治理仍缺 |

### 6.3 Routing

| 检查点 | 结论 | 缺口 / 审批项 |
| --- | --- | --- |
| 服务端 Route Policy | 推荐，当前无 | `03A` PENDING |
| 用户模型选择权限 | 推荐 MVP 不开放任意选择 | `03B` PENDING |
| 模型兼容性校验 | 需要 Capability + Schema | `01C`、`03A` PENDING |
| Route Policy 版本管理 | 推荐版本化并写入 Run/Step | `03A` PENDING |

### 6.4 Fallback

| 检查点 | 结论 | 缺口 / 审批项 |
| --- | --- | --- |
| 默认关闭 | 推荐 | `03C` PENDING |
| 最多一次 Fallback | 推荐 | `03C` PENDING |
| 候选必须预注册 | 推荐 | `01A/01C`、`03C` PENDING |
| Schema 兼容 | 依赖 DQ-18 与 Capability | `03C` PENDING |
| 防止重复副作用 | 尚无实现或批准测试 | `03C`、`06B` PENDING |

### 6.5 Budget

| 检查点 | 结论 | 缺口 / 审批项 |
| --- | --- | --- |
| Run 级 Token 硬预算 | 推荐，当前无 | `04A` PENDING |
| Run 级费用预算 | 推荐，当前无 | `04A` PENDING |
| Provider 全局并发配额 | 推荐，当前无 | `04A` PENDING |
| 调用次数限制 | 推荐，当前无 | `04A` PENDING |
| 预算耗尽稳定错误码 | 推荐，需 Contracts | `04C` PENDING |

### 6.6 Data Governance

| 检查点 | 结论 | 缺口 / 审批项 |
| --- | --- | --- |
| D0/D1 外发条件 | 推荐条件允许 | `05A` PENDING |
| D2 默认阻断 | 推荐 | `05A` PENDING |
| D3/D4 禁止真实 Provider | 推荐 | `05A` PENDING |
| 数据区域/跨境 | 推荐环境 allowlist | `05B` PENDING |
| 训练/保留政策 | Prompt/Completion 默认不保留 | `05C` PENDING；Provider policy 仍需合同审计 |

### 6.7 Usage Audit

| 检查点 | 结论 | 缺口 / 审批项 |
| --- | --- | --- |
| `llm_usage_records` | 设计存在，迁移不存在 | `07B` PENDING |
| Run / Step / Provider / Model / Route 关联 | 部分 Trace，缺正式字段 | `07A/07B` PENDING |
| Token Usage | 部分 Runtime/Trace 记录 | `07B` PENDING |
| Cost | 字段存在但未计算 | `07B` PENDING |
| 请求状态和错误信息 | 部分内部错误 | `06B/07B` PENDING |
| 审计不可篡改性 | 未定义、未实现 | `07B/07C` PENDING |

## 7. 决策依赖关系

### 7.1 依赖图

```mermaid
flowchart LR
    DQ18[DQ-18 Schema Registry]
    DQ19[DQ-19 Security/KMS]
    DQ21[DQ-21 Run/Step]
    DQ15[DQ-15 SecretPayload/AAD]
    ADR008[ADR-008 PlayerContext]

    R1[DQ-22-01A Registry]
    R2[DQ-22-01B Adapter]
    R3[DQ-22-01C Capability]
    C1[DQ-22-02A Credential Source]
    C2[DQ-22-02B Credential Lifecycle]
    RT1[DQ-22-03A Route Policy]
    RT2[DQ-22-03B User Selection]
    FB[DQ-22-03C Fallback]
    B1[DQ-22-04A Budget]
    B2[DQ-22-04B Retry/Timeout]
    B3[DQ-22-04C Budget Exhaustion]
    D1[DQ-22-05A Sensitivity]
    D2[DQ-22-05B Region]
    D3[DQ-22-05C Retention]
    F1[DQ-22-06A Circuit Breaker]
    F2[DQ-22-06B Error Taxonomy]
    U1[DQ-22-07A Trace]
    U2[DQ-22-07B Usage/Cost]
    U3[DQ-22-07C Audit Access]
    REAL[Phase 8 Real Provider]
    MCP[DQ-20 MCP]
    AIDM[AI DM]

    DQ18 --> R3
    DQ18 --> FB
    DQ19 --> C1
    DQ21 --> U1
    R1 --> R2
    R1 --> R3
    R1 --> RT1
    R3 --> RT1
    C1 --> C2
    D1 --> RT1
    D2 --> RT1
    RT1 --> RT2
    RT1 --> FB
    R3 --> FB
    B1 --> FB
    D2 --> FB
    B1 --> B3
    B1 --> F1
    B2 --> F1
    FB --> F2
    F1 --> F2
    R1 --> U1
    R2 --> U1
    R3 --> U1
    RT1 --> U1
    U1 --> U2
    D3 --> U2
    U2 --> U3
    C2 --> REAL
    B1 --> REAL
    B3 --> REAL
    D1 --> REAL
    D2 --> REAL
    F1 --> REAL
    F2 --> REAL
    U2 --> REAL
    DQ15 --> D1
    ADR008 --> D1
    REAL --> MCP
    D1 --> MCP
    D2 --> MCP
    REAL --> AIDM
    ADR008 --> AIDM
```

### 7.2 必须先审批的决策

1. `DQ-22-01A`：Registry 是所有身份与版本关联的根。
2. `DQ-22-01C`：Capability 决定 Route、Fallback 和数据边界能否判定。
3. `DQ-22-01B`：Adapter 限定真实外发实现范围。
4. `DQ-22-02A/02B`：真实 Provider 前置。
5. `DQ-22-05A/05B`：任何真实数据外发前置。
6. `DQ-22-04A`：生产调用预算前置。
7. `DQ-22-07A/07B`：生产费用核算与审计前置。

### 7.3 可以并行审批的决策

- `01B` 与 `01C` 可在 `01A` 的 Registry 原则确认后并行评审。
- `02A` 与 `02B` 可在 Credential 边界确认后并行评审，但生命周期实现依赖 `02A`。
- `05A`、`05B`、`05C` 可并行审批，但真实外发要同时满足三者。
- `04A`、`04B` 可并行审批；`04C` 依赖 `04A`。
- `07A`、`07B` 可并行设计，`07B` 实现依赖 `07A` 字段。
- `06A`、`06B` 可并行评审，但 Fallback 实现必须同时满足。

### 7.4 必须等待其他 ADR / DQ 的决策

| 能力 / 决策 | 额外前置 |
| --- | --- |
| D2 私密上下文发送 | DQ-15 SecretPayload/AAD、ADR-008、`05A`、`05B` |
| D3/D4 外发 | 独立高风险批准；当前禁止 |
| 外部 MCP 接入 | DQ-20 + `05A/05B` + `06A/06B` + `07B/07C` |
| Persistent Memory + Provider | ADR-001 + `05A/05B` |
| AI DM 正式调用 | 业务 Schema、ADR-008、DQ-22 批准、GATE-AI |
| 游戏事件绑定 Provider Usage | ADR-004/ADR-005；Usage 不是游戏权威状态 |

### 7.5 不允许提前实施的功能

- 真实 Provider API Key、合同或生产调用。
- 生产 KMS/Secret Manager。
- D2/D3/D4 外发。
- 自动 Fallback。
- 任意的 Route Policy 或用户模型选择。
- 未批准预算策略与配额数据模型。
- `llm_usage_records` 正式迁移。
- Provider 审计 Admin API。
- DQ-20 外部 MCP。
- AI DM 正式业务 Agent。

## 8. 风险分析

| 风险 | 等级 | 当前原因 | 缓解 / 门禁 |
| --- | --- | --- | --- |
| Secret 泄漏到 DB/日志/Trace | High | 当前仅 SecretStr 环境变量 | `02A/02B` 批准后 Resolver-only + KMS |
| D2/D3/D4 内容外发 | High | Context 过滤不是完整 Provider 政策 | `05A/05B/05C` 与 DQ-15/ADR-008 |
| 模型/Provider 任意字符串 | High | 单一自由 `model_name` | `01A/01C/03A` |
| 预算失控 | High | 无 Token/费用/并发预算 | `04A/04C` |
| Fallback 造成重复副作用 | High | 无 Fallback 状态和 Schema 兼容 | DQ-18 + `03C/06B` |
| 费用不可核算 | Medium-High | `llm_usage_records` 未迁移 | `07A/07B` |
| 审计访问越权 | High | 无 Provider Audit 角色 | `07C` + DQ-19 ACL |
| 区域/跨境失控 | High | 无 Region Policy | `05B` + signed provider policy |
| 生产 KMS 被误认为已验证 | Medium | 只有抽象和测试 | 保持 `NOT VERIFIED` |
| 文档重复产生权威冲突 | Medium | `docs/architecture/` 与 `decisions/` 两套 | 本文件作为详细审批入口；保留历史材料 |
| 审批范围不完整 | High | `02C/06C` 缺失 | 负责人确认是否需要补齐 |

## 9. 审批后的实施顺序

审批不等于实施授权。负责人逐项批准后，仍应按
`docs/architecture/decisions/DQ-22-IMPLEMENTATION-ROADMAP.md` 分阶段执行。

高层顺序：

1. Registry / Adapter / Capability 契约与 fixture。
2. Credential Reference 与生命周期边界。
3. Route Policy 版本与 capability conformance。
4. Budget、concurrency、timeout/retry 基础。
5. Data Governance enforcement。
6. Failure taxonomy、Circuit Breaker 与可选 Fallback。
7. Usage/Cost 迁移、Trace 关联和 Audit API。
8. 真实 Provider 合同验证、生产 KMS 和 Production Verification。

任何阶段若其原子 Decision ID 仍为 `PENDING`、`NEEDS_REVISION` 或 `REJECTED`，
该阶段必须停止，不得用临时实现制造既成事实。

## 10. 验收标准

DQ-22 Owner Approval Readiness 的文档验收：

- 19 个实际原子 ID 都具备 12 个审批字段。
- 所有审批状态保持 `PENDING`。
- `02C/06C` 缺失被明确记录，没有被虚构。
- Dependency Graph 覆盖 Registry、Credential、Routing、Fallback、Budget、Data、
  Usage 与 DQ-20/DQ-21/ADR 关系。
- Roadmap 每个阶段都有前置审批、范围、模块、DB、测试、验收、回滚和禁止事项。
- `ADR-001/004/005/008` 与 DQ-20 状态没有改变。
- 不包含真实 Key、KMS URI、Prompt/Completion 正文或生产数据。
- 文档链接与结构检查通过。

审批后的实现验收仍需按每个原子项和 Roadmap 另行执行，不能用本文档替代代码和
测试证据。

## 11. 尚未解决的架构问题

1. `DQ-22-02C` 是否应由负责人定义为 Credential 域的第三个原子项？当前没有依据。
2. `DQ-22-06C` 是否应由负责人定义为 Failure 域的第三个原子项？当前没有依据。
3. `llm_usage_records` 的审计不可变实现是 Append-only、Trigger、独立审计库还是
   其他机制，需在 `07B` 审批时确认。
4. 生产 KMS/Secret Manager 的目标产品、Region、轮换窗口和真实权限模型尚未选定。
5. 初始 Run 预算的硬上限、默认值和费用币种尚未由产品/运营确认。
6. Provider Region allowlist、跨境政策和真实供应商合同尚未审批。
7. Fallback 默认关闭已是推荐，但某些业务是否允许开启需按 Route Policy 单独批准。
8. 用户是否能看到质量 Profile，以及 Profile 枚举的产品语义尚未确认。
9. Provider 审计后台最终归属 Go Admin 还是独立运营面，需与 ADR-007 和 DQ-22-07C
   一起确认。
10. D2 私密内容、SecretPayload AAD、ADR-008 PlayerContext 与 DQ-15 仍未批准。

## 12. 负责人审批记录

负责人可以逐项填写以下记录。未填写即保持 `PENDING`。

```text
DQ-22-01A: PENDING
DQ-22-01B: PENDING
DQ-22-01C: PENDING
DQ-22-02A: PENDING
DQ-22-02B: PENDING
DQ-22-03A: PENDING
DQ-22-03B: PENDING
DQ-22-03C: PENDING
DQ-22-04A: PENDING
DQ-22-04B: PENDING
DQ-22-04C: PENDING
DQ-22-05A: PENDING
DQ-22-05B: PENDING
DQ-22-05C: PENDING
DQ-22-06A: PENDING
DQ-22-06B: PENDING
DQ-22-07A: PENDING
DQ-22-07B: PENDING
DQ-22-07C: PENDING
```

推荐审批顺序：

1. `01A` → `01C` → `01B`
2. `02A` → `02B`
3. `05A` → `05B` → `05C`
4. `03A` → `03B`
5. `04A` → `04B` → `04C`
6. `06A` → `06B`
7. `03C`（依赖前面多项）
8. `07A` → `07B` → `07C`

负责人应明确每一项：

- 选择 `APPROVED` 时，确认推荐方案原文。
- 选择 `REJECTED` 时，记录拒绝原因。
- 选择 `NEEDS_REVISION` 时，记录具体修改要求和重新审批范围。
- 保持 `PENDING` 时，任何对应实现必须继续禁止。

## 13. 当前全部门禁状态

| 门禁 | 当前状态 | 说明 |
| --- | --- | --- |
| DQ-21 | IMPLEMENTED / HOSTED-CI VERIFIED | Production 仍 `NOT VERIFIED` |
| DQ-22 | PROPOSED / PENDING OWNER APPROVAL | 本文件不构成批准 |
| DQ-20 | BLOCKED | 外部 MCP 不开放 |
| ADR-001 | Proposed | Memory 权威边界未批准 |
| ADR-004 | Proposed | Event/State Version 未批准 |
| ADR-005 | Proposed | Game Control 未批准 |
| ADR-008 | Proposed | PlayerContext 未批准 |
| AI DM | BLOCKED | 业务 Schema、上下文与 Provider 政策未齐 |
| Production Verification | NOT VERIFIED | 无生产部署/KMS/Region 证据 |
| Exactly-once | NOT CLAIMED | 当前只声明 DQ-21 恢复/幂等边界 |

## 14. 结论

19 个实际存在的原子决策已经具备可审批的统一材料。材料足以支持负责人对现有
ID 逐项做 `APPROVED`、`REJECTED`、`NEEDS_REVISION` 或 `PENDING` 决定。

但在负责人确认 `DQ-22-02C` / `DQ-22-06C` 是否为遗漏项之前，不能宣称“提示词要求
的所有编号”已经完整。即使 19 项全部获批，也不能据此自动进入真实 Provider、
Production KMS、D2/D3/D4 外发、Fallback、`llm_usage_records` 迁移或 AI DM 实现；
必须按实施路线图取得逐阶段授权和实际验证证据。
