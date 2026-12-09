# DQ-22 Phase 1 Credential Review

> 状态：PROPOSED
> 日期：2026-11-27
> 原始 Decision ID：`DQ-22-02A`、`DQ-22-02B`
> 本文件不是批准记录，也不代表生产 KMS 验证。

## 1. 当前实现

- Provider Key 通过 `Settings.model_api_key: SecretStr` 读取环境变量。
- 没有 Credential Reference、Version、Rotation、Revocation 或访问审计。
- Adapter 直接依赖 Key Value。
- 真实 KMS/Secret Manager 尚未接入。

## 2. 存储方案比较

| 方案 | 安全性 | 审计 | 轮换/撤销 | 部署 |
| --- | --- | --- | --- | --- |
| 环境变量 | 中低 | 弱 | 重新部署 | 低 |
| Secret Manager Direct | 高 | 中高 | 支持 | 中 |
| KMS + Secret Reference | 高 | 强 | 支持 | 中高 |
| KMS 加密 DB 凭据 | 中高 | 取决于实现 | 可做 | 中 |

推荐：

- 生产使用 KMS/Secret Manager Secret Reference。
- 本地/Test 使用隔离环境变量。
- Registry 只保存 `credential_ref`，不保存 Secret Value。
- Credential Resolver 是唯一解析入口。

## 3. Credential Reference 候选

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

此结构尚未批准为数据库 Schema。

## 4. 生命周期

```text
CREATED -> ACTIVE -> ROTATING -> ACTIVE
                    \-> REVOKED
ACTIVE -> EXPIRED
```

- Create：创建外部 Secret 和平台 Reference。
- Active：Resolver 可读取并注入。
- Rotating：新版本验证后切换，旧版本只在受控窗口使用。
- Revoked：立即禁止新调用；安全事件可阻断运行中 Run。
- Expired：所有新调用失败，缓存 Handle 失效。

## 5. 轮换与运行中 Run

- Run 固定 Credential Version/Reference，不固定 Secret Value。
- 普通轮换允许已解析调用完成；新 Step 使用新 Active Version。
- Revoke 必须阻止后续调用并产生可审计失败。
- 不得因轮换失败自动 fallback 到未经批准的旧 Key。

## 6. 访问控制与审计

角色建议：

- `credential.resolver`：Runtime 内部服务。
- `credential.admin`：创建/轮换/撤销。
- `credential.auditor`：只读状态与审计。

审计记录：

- Credential ID/Version、Provider、Environment、Purpose。
- Service Identity、Operation、Result、Failure Category。
- Request/Trace ID。
- 不记录 Secret、Prompt 或私密数据。

## 7. 验证边界

| 层级 | 状态 |
| --- | --- |
| Governance 设计 | PROPOSED |
| Credential Reference | PROPOSED |
| Mock Resolver 测试 | 可后续独立实现 |
| 真实 KMS/Secret Manager | NOT VERIFIED |
| 生产轮换/撤销 | NOT VERIFIED |

## 8. 决策映射

| Decision ID | 推荐方案 | 当前状态 |
| --- | --- | --- |
| `DQ-22-02A` | 生产 Secret Reference；开发环境变量仅隔离例外 | PROPOSED |
| `DQ-22-02B` | Provider+Environment+Purpose 分域及完整生命周期 | PROPOSED |

## 9. 验收标准

- Registry/DTO/日志没有 Secret Value。
- 普通业务代码和 Adapter 不能读取 Secret Manager。
- 轮换/撤销状态转换有测试和审计。
- Revoke 后新调用立即失败。
- 生产 KMS 单独提供验证证据。
