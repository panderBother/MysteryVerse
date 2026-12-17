# GATE-WS Checklist

> 日期：2026-12-17
> 状态：LOCAL CANDIDATE / GATE-WS NOT PASSED
> 权威依据：ADR-002/004/005/006 Accepted；Realtime R2 Contracts；`docs/api/websocket-protocol.md`；`docs/TASKS.md` GATE-WS。
> 结论边界：本表只区分“本地已验证能力”和“正式门禁剩余项”。不宣称 Exactly-once，不宣称生产 Redis / 多实例 / 长时稳定性通过。

## 1. 判定规则

- `PASS`：有冻结契约、Go/Web 实现，以及真实 MySQL/Redis/API/Web 或 Playwright 证据。
- `LOCAL PASS`：本地双进程或双浏览器可复现，但尚未完成生产级部署验收。
- `MISSING`：当前仓库没有可验收实现。
- `NOT PASSED`：即使全部候选项完成，仍需负责人按本表做正式验收。

## 2. 能力矩阵

| #   | GATE-WS 要求                                                                        | 当前证据                                                                                  | 状态       | 正式门禁剩余项                                                   |
| --- | ----------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------- | ---------- | ---------------------------------------------------------------- |
| 01  | 统一 `mvws.v1` Envelope、`stream`、`stream_id`、`seq`、`event_id`、`schema_version` | `mysteryverse.schema.json` WebSocketEnvelope；Go/TS 生成类型；Contracts check             | PASS       | 无                                                               |
| 02  | 一次性 ticket、30s 有效期、Session/CSRF、Origin、子协议和握手授权                   | `backend/internal/realtime/ticket_test.go`；room/game/room_chat 订阅测试；真实 Playwright | PASS       | 生产 TLS/wss 验收                                                |
| 03  | Session 撤销后实时连接失效                                                          | `session_revocation_test.go`；Realtime R5 双浏览器 E2E                                    | LOCAL PASS | 生产 Session/Redis 失效链路验收                                  |
| 04  | room / room_chat / game 订阅鉴权                                                    | 授权连接注册表、ticket claims、显式订阅匹配；未授权投递测试                               | PASS       | 生产多实例下重复订阅与权限重验                                   |
| 05  | 快照优先、REST fallback、增量后置                                                   | `room.snapshot`、`room_chat.snapshot`、`game.snapshot`；Web Room/Game sync；重连 E2E      | PASS       | 生产快照性能验收                                                 |
| 06  | `event_id` 去重、`seq <= cursor` 忽略、gap 触发 `resync.request`                    | Web Vitest；真实 gap E2E；Go resync 测试                                                  | PASS       | 生产乱序/多实例重复投递验收                                      |
| 07  | room / room_chat 提交后 fanout 与 MySQL Outbox 补偿                                 | Room Runtime fanout；Outbox worker 集成测试；Playwright                                   | PASS       | 生产 Redis 故障切换验收                                          |
| 08  | Game Runtime 提交后 game / room fanout                                              | `game.clue_found`、game snapshot、StartCoordinator direct room event；GamePage E2E        | PASS       | 生产多实例 fanout 验收                                           |
| 09  | 私密事件 Viewer 定向与权限裁剪                                                      | Player-scope clue 事件、私有线索补偿矩阵、Web/Go 测试                                     | PASS       | 生产权限泄漏扫描                                                 |
| 10  | 心跳、读写截止时间、慢消费者背压                                                    | `heartbeat.ping` / `heartbeat.pong`、有界队列、Go/Web 测试                                | PASS       | 生产长连接与负载压测                                             |
| 11  | 本地双实例推送与重连                                                                | Realtime R5：两个 Runtime 进程、双 Browser Context、人为 seq gap、私有事件补偿            | LOCAL PASS | 生产 Redis / 负载均衡 / 多 Pod 验收                              |
| 12  | Room Presence（可选能力）                                                           | Redis ZSET、TTL/续期/断开清理、disabled 降级                                              | LOCAL PASS | 生产 Redis / 多连接计数验收                                      |
| 13  | `ai_progress` / `ai_stream` 映射、临时片段不进入权威事件、断线不保证重放            | AI payload/fixture、viewer 级 Redis publisher、ticket 授权、Go 订阅/snapshot、R9 Agent Run progress bridge 单测、Web reducer/去重和 Vitest/Go 测试 | LOCAL PASS | 生产 AI 业务调用链、Redis 多实例、负载与长跑验收                  |
| 14  | 大快照优先 HTTP 获取，WS 消息不携带无界历史                                         | `GET /games/{game_id}/snapshot` 上限 200 条授权事件；Go Runtime Viewer 重建；Web GamePage 快照加载；Go HTTP 集成测试 | LOCAL PASS | 生产快照性能与大负载 E2E；后续若 WS 重建也必须继续走同一 HTTP source |
| 15  | `message.ack` 客户端确认                                                            | `WebSocketMessageAckPayload`；Go/Web 发送、重复去重、非法 ID 拒绝和 heartbeat ack count 测试 | LOCAL PASS | 生产链路与长跑验收；确认是否保留为 GATE-WS 必选范围             |
| 16  | 生产部署与观测                                                                      | 单实例/本地双进程已验证                                                                   | NOT PASSED | 生产 Redis、多实例 API/Runtime、负载均衡、指标、告警、日志 trace |
| 17  | 长时稳定性与性能                                                                    | 未执行                                                                                    | NOT PASSED | 生产级长跑、连接风暴、慢消费者、Redis 丢包和压测                 |
| 18  | 安全审计                                                                            | 本地越权矩阵通过                                                                          | LOCAL PASS | 生产密钥/TLS/审计与泄漏扫描                                      |

## 3. GATE-WS 通过前置清单

1. 负责人确认第 13-15 项是否全部进入 MVP GATE 范围；若有移除项，必须记录决策依据。
2. 补齐确认后的 `MISSING` 项契约、实现与测试。
3. 在生产等价环境验证 Redis 故障恢复、多实例 fanout、权限重验和负载均衡。
4. 执行连接风暴、慢消费者、长连接重连和基线性能测试。
5. 汇总 DQ/ADR 不变、权限泄漏为零、REST 仍是权威恢复通道的证据。
6. 负责人按本 checklist 显式宣布 GATE-WS 通过。

## 4. 当前判定

- **GATE-WS：NOT PASSED。**
- 原因：第 13 项已有本地完整候选实现，R9 已增加 Go Agent Run progress bridge；R10 已提供最小授权 Agent Run 业务 endpoint 和 ticket 授权；R11 已提供 ownership MySQL 持久化和跨进程授权恢复，但 AI DM / NPC / Generation Job 业务流尚未调用它；生产 Redis / 多实例 / 长时稳定性 / 观测未验收；`message.ack` 只有本地候选实现；大快照生产性能未验收；负责人未做正式门禁确认。
- 本地候选状态：房间、等待房聊天、Game 状态、重连补偿、Session 撤销、双实例、Presence 和背压已有可复现验证。
