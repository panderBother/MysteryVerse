# DQ-22 Phase 1 Credential Review

> 状态：PROPOSED
> 日期：2026-11-27
> 对应原子决策：`DQ-22-02A`、`DQ-22-02B`
> 本文件不是批准记录，也不是生产 KMS 验证。

## 1. 当前实现

当前 Provider 凭据来自：

```text
AI_MODEL_API_KEY -> Settings.model_api_key: SecretStr
```

优点：

- 不进入生成类型。
- 不直接写日志。
- 开发环境可用。

限制：

- 没有 Secret Reference。
- 没有凭据版本、轮换、撤销和读取审计。
- 不能按 Provider/Model/环境细分权限。
- 业务 Adapter 直接依赖 Settings 中的 Key Value。
- 无真实 KMS/Secret Manager 集成验证。

## 2. 存储方案比较

| 方案 | 安全性 | 部署复杂度 | 审计 | 轮换 | 撤销 |
| --- | --- | --- | --- | --- | --- |
| 环境变量 | 中低 | 低 | 弱 | 需重启/重新部署 | 需重新部署 |
| Secret Manager Direct API | 高 | 中 | 中高 | 支持 | 支持 |
| KMS + Secret Reference | 高 | 中高 | 强 | 支持 | 强 |
| KMS 加密数据库凭据 | 中高 | 中 | 依赖应用实现 | 可做 | 可做 |

### 推荐

- 生产：KMS/Secret Manager Secret Reference（`DQ-22-02A`）。
- 本地/Test：SecretStr 环境变量，明确为开发例外。
- Registry 只存 `credential_ref`，不存 Secret Value。
- Credential Resolver 是唯一允许解析 Secret 的组件。

## 3. Credential Reference 候选

以下仅是候选抽象，不是已批准数据库 Schema：

```text
credential_id
provider_id
environment
purpose
secret_reference
credential_version
status
created_at
updated_at
rotated_at
revoked_at
expires_at
last_validated_at
```

规则：

- `secret_reference` 指向外部 KMS/Secret Manager，不含明文。
- Credential Reference 可进入内部审计 DTO，但不能包含 Secret Value。
- Provider 只能绑定其允许的 Credential Purpose。
- 普通业务代码不能调用 Secret Manager。

## 4. 生命周期

```text
CREATED -> ACTIVE -> ROTATING -> ACTIVE
                    \-> REVOKED
ACTIVE -> EXPIRED
```

### CREATE

- 创建外部 Secret 和平台 Reference。
- 校验 Provider、Environment、Purpose。
- 记录创建者/服务身份，不记录 Secret。

### ACTIVE

- 可由 Credential Resolver 注入。
- 每次读取写访问审计。
- 只返回短期 Secret Handle/内存值，不写入 Registry、DB 或日志。

### ROTATING

- 新版本先进入可验证状态。
- 验证成功后切换 Active Credential Version。
- 旧版本在重叠窗口内仅供已固定版本的调用使用。

### REVOKED

- 立即禁止新调用。
- 旧版本不得再解析。
- 安全撤销可要求正在运行的 Run 停止 Provider 调用。

### EXPIRED

- 所有新调用失败。
- 已缓存的 Secret Handle 必须失效。
- 不得自动 fallback 到未经批准的旧 Key。

## 5. 运行中 Run 的轮换语义

推荐：

- Run 创建时固定 Credential Version/Reference，不固定 Secret Value。
- 普通计划轮换允许进行中的 Step 在已解析 Handle 的生命周期内完成。
- 新 Step 优先使用新 Active Version。
- Credential Revoked 属于安全事件，必须阻止后续调用并让 Run 可审计失败。
- 安全审计记录 Credential ID/Version/Key ID，不记录 Secret。

## 6. 访问控制与审计

推荐角色：

- `credential.resolver`：Runtime 内部服务专用。
- `credential.admin`：创建/轮换/撤销。
- `credential.auditor`：只读状态与审计。

禁止：

- 普通业务代码直接读取 Secret Manager。
- Adapter 自行读取环境变量。
- 读取接口返回 Secret 到调用方日志/API。

审计字段候选：

```text
credential_id
credential_version
provider_id
environment
purpose
actor_service_id
operation
result
failure_category
request_id
trace_id
timestamp
```

## 7. 生产验证边界

| 层级 | 当前状态 |
| --- | --- |
| Credential Governance 架构设计 | PROPOSED |
| Credential Reference DTO | PROPOSED |
| Mock Resolver 单元测试 | 可独立增加，尚未实现 |
| 真实 KMS/Secret Manager 集成 | NOT VERIFIED |
| 生产部署、轮换、撤销 | NOT VERIFIED |

不得因为接口定义、Mock 或 CI 配置存在，就把生产凭据治理标记为 VERIFIED。

## 8. 决策映射

| Decision ID | 推荐结论 | 状态 |
| --- | --- | --- |
| `DQ-22-02A` | 生产仅使用 KMS/Secret Manager Secret Reference；开发环境变量为隔离例外 | PROPOSED；需审批 |
| `DQ-22-02B` | Credential 按 Provider+Environment+Purpose 分域，支持轮换/撤销/审计 | PROPOSED；需审批 |

## 9. 验收标准

- Registry/DTO/日志中不存在 Secret Value。
- 未授权服务无法读取 Credential。
- 轮换可验证新版本，旧版本在受控窗口后失效。
- Revoke 后新调用立即失败。
- Credential 读取/失败/轮换/撤销都有审计。
- 生产 KMS 集成和撤销传播有独立验证证据。
