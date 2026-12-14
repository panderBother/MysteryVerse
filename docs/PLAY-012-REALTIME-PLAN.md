# PLAY-012 计划：双人独立搜证闭环与实时能力路线

> 日期：2026-12-09
> 状态：R1 DONE；R2 Contracts FROZEN；R3 Go Adapter DONE；R3b Go Runtime Outbox
> Fanout DONE；R4A Ticket + `mvws.v1` Game Snapshot DONE；R4B-1 房间/聊天订阅快照 +
> 心跳/背压 DONE；R4B-2 连接注册表 + Redis 订阅推送桥接 DONE；R4B-3 room / room_chat
> publisher DONE；R4B-4 direct room event fanout DONE；R4 Web Room Sync Integration DONE；R4 GamePage game stream DONE；R5 DONE（本地双实例 / 撤销 / gap / 权限补偿）；R6 Presence DONE
> 边界：ADR-002/004/005/006 已按 Realtime R1 接受；R2 仅冻结契约，不实现
> WebSocket。Memory、运营后台、PlayerContext 等仍 Proposed，不得冻结。

## 1. 目标

1. 将 Demo 剧本从“一个全局可耗尽 SearchPoint”扩充为至少两个 SearchPoint。
2. 两名玩家在 Search 阶段各自独立搜证，并验证每人搜证配额。
3. 两人配额耗尽后，由 Go Game Runtime 自动推进 Search 阶段。
4. 在真实 MySQL、真实 Go API 和两个独立 Browser Context 的 E2E 中验证闭环。
5. 输出 Realtime 能力后续路线，但不实现未经批准的实时协议。

## 2. SearchPoint 增强执行计划

| 步骤 | 内容 | 状态 |
| --- | --- | --- |
| A1 | 新增第二个固定 Demo Clue 和 SearchPoint ID，保持幂等 Seed 固定 ULID 规范 | DONE |
| A2 | Seed 中写入 2 clues、2 search points、2 point-clue mappings，且一个 point 对应一个 clue | DONE |
| A3 | `validateExistingDemo` 期望计数更新为 2 / 2 / 2；已有旧 Seed 不覆盖，需重建或由维护流程清理后重播 | DONE |
| A4 | 更新 Seed 单元/集成测试和 Game Runtime 集成测试，覆盖两个玩家分别搜不同 point | DONE |
| A5 | 更新双浏览器 E2E：A 搜 point 1，B 搜 point 2，双方剩余配额为 0，Search 自动进入 Vote | DONE |
| A6 | 重置本地 `mysteryverse_e2e` Demo Seed 后完成真实 API / 浏览器验证 | DONE |
| A7 | 执行 Go、Database、SQLC、Contracts、Web 和 Playwright 质量门禁 | DONE |

### 设计约束

- 每名玩家仍保持 `default_search_quota = 1`。
- `allSearchQuotasExhausted` 只在所有 active 玩家配额耗尽后推进。
- 每个新 SearchPoint 维持 `first_wins` 和 `max_searches = 1`，确保单人独占线索。
- 私密线索仍只通过 Go Viewer 投影给发现者，不把对方线索暴露给另一玩家。
- 不新增数据库 Migration；Demo Seed 是应用级幂等数据，不是 schema 变更。
- 已存在旧版 Seed 的数据库不会自动改写；必须通过测试清理 / 维护重建来避免覆盖用户数据。

## 3. Realtime 能力路线（仅计划）

### 3.1 当前状态

- 状态同步已经由 REST Projection 和前端轮询验证。
- ADR-002/004/005/006 已于 Realtime R1 接受，相关契约已于 Realtime R2 冻结。
- 业务仍使用 REST Projection / 轮询；Go Runtime commit 后 outbox fanout 已接入。
- R4A 已提供 30 秒一次性 ticket、`mvws.v1` 握手授权和
  `game.subscribe -> game.snapshot` 的服务端能力。
- R4B-1 已提供 room.subscribe -> room.snapshot、room_chat.subscribe ->
  room_chat.snapshot 的服务端快照能力和心跳/写超时背压。
- R4B-2 已提供授权连接注册表、显式订阅匹配、有界队列、Redis 订阅桥接和
  viewer-directed game / room / room_chat envelope 转发；但 Room Runtime
  尚未发布 room / room_chat 事件，浏览器 reducer 仍未实现。
- 不实现第二套实时状态管理，也不宣称 Exactly-once。

### 3.2 解阻顺序

| 阶段 | 必要动作 | 门禁 / 输出 |
| --- | --- | --- |
| R1 | 负责人确认 ADR-002 / 004 / 005 / 006 范围与字段语义 | DONE：DECISION-BASELINE 已更新，状态为 Accepted |
| R2 | 在 `packages/contracts` 冻结 WS Envelope、`stream`、`stream_id`、`event_seq`、快照和增量语义 | DONE：Contracts check、fixture、生成类型通过；148 definitions |
| R3 | Go Runtime 增加 Redis Pub/Sub 或 Stream 发布适配和授权 Viewer 快照重建 | DONE：Go adapter + miniredis tests |
| R3b | Game Runtime commit 后授权 Viewer fanout + MySQL outbox 补偿 | DONE：Go integration + miniredis viewer fanout |
| R4A | Ticket / `mvws.v1` 握手授权 / `game.subscribe -> game.snapshot` | DONE：Go ticket + WebSocket tests；GATE-WS 不通过 |
| R4B | 房间与聊天流、连接注册表、心跳、持续推送和背压 | PARTIAL：R4B-1 快照/心跳/背压 DONE；R4B-2 registry + Redis push bridge DONE；R4B-3 room/room_chat 提交后 fanout DONE；R4B-4 StartCoordinator direct room event fanout DONE；RoomPage 快照/增量 reducer PARTIAL |
| R4 | Web 用“先快照、后增量”替换轮询，并保留 REST fallback | DONE：RoomPage room/room_chat 与 GamePage game 客户端/Vitest DONE；真实 MySQL/Redis/API/Playwright 加入、断线重连、GamePage 快照/增量/重连 E2E DONE；R5 仍单独验收 |
| R5 | E2E 覆盖断线重连、乱序去重、状态落后补偿、权限投影、多实例和 Session 撤销 | DONE：真实 MySQL/Redis + 双 Browser Context + 两个 Runtime 进程；GATE-WS 仍单独验收 |
| R6 | Redis room presence、心跳续期和 room snapshot 在线名单 | DONE：ZSET TTL、心跳续期、断开清理、disabled 降级与快照测试通过；presence 不用于权限 |
| R7 | 等待房聊天单独按 ADR-006 接入，不与游戏事件流混用 | 独立 contract 和测试 |

### 3.3 明确非目标

- 不让 Python 写入或广播游戏状态。
- 不让客户端合成事件或最终状态。
- 不在 ADR 批准前冻结 WS 契约。
- 不把轮询行为描述为实时完成。
- 不因 Realtime 增强重构当前 REST API。

## 4. 执行记录

- R1：ADR-R1 已记录 Envelope、双版本、快照补偿、pause/resume 和 room_chat
  语义；DECISION-BASELINE 与 ADR 状态已更新。
- R2：`packages/contracts` 已将 10 个协议定义提升为 accepted，新增
  `GameControlRequest`，生成 Go/TypeScript/Python 类型和 Registry 副本。
  Contracts check 通过；本轮不实现服务器或前端实时状态。
- R3：`backend/internal/realtime` 已实现 frozen Envelope 校验、`GameEnvelope` 转换、
  `RedisFanout`、`mv:realtime:v1:<stream>:<stream_id>` 频道映射和 miniredis
  Publish/Subscribe 测试；`GameSnapshotProvider` 通过 Game Runtime
  `Projection + Events` 重建授权快照/增量，并重试保持 seq/state_version 一致。
- R3b：每个权威 game event 已在同一 MySQL 事务写入 `outbox_events`。DB commit
  后按 active viewer 重新调用 Runtime `Events` 投影，并发布到
  `mv:realtime:v1:game:<game_id>:viewer:<viewer_user_id>`。Redis 不可用或发布
  失败时业务不回滚，pending outbox 由 worker 补偿；payload 失效最多 5 次后
  标记 failed。R3b 未实现 WS server。
- R4A：Go `realtime` 新增 R11 ticket service、CSRF/session HTTP ticket 端点、
  Redis hash-key + `GETDEL` 单次 ticket、`mvws.v1` Origin/子协议握手、
  `server.ready`、`game.subscribe` 授权和 `game.snapshot` 重建。实现覆盖
  ticket 绑定、限流、越权、malformed message、重用和 close code；真实
  Redis / 多实例部署仍 `NOT VERIFIED`。
- R4B-1：Go `realtime` 新增 `RoomSnapshotProvider`，由 Room Runtime
  `Projection + RoomEvents` 重建授权 room 快照，按 viewer 重新校验成员；
  `ChatSnapshot` 以 `chat_seq` 边界重建等待房聊天快照并按升序返回。WS server
  支持 `room.subscribe`、`room_chat.subscribe`、`game.subscribe`，payload
  `room_id` / `game_id` 必须与 ticket claims 完全一致，否则 4004 关闭连接。
  连接层新增互斥 writer、30 秒服务端 ping、65 秒读超时与 10 秒写超时；慢
  消费者或无响应连接会被关闭，不缓存私有状态。R4B-2 进一步增加授权连接
  注册表、频道引用计数订阅和 Redis push bridge；显式订阅 + ticket claims
  同时匹配才投递。Room Runtime 尚未发布 room / room_chat 事件，GATE-WS
  仍不通过。
- R4B-2：`ConnectionRegistry` 保存 claims、显式订阅和有界 outbound queue；
  只有 room / room_chat 的 `room_id`、game 的 `game_id + viewer_user_id` 与
  claims 同时匹配才投递。`PushBridge` 引用计数订阅授权频道，重新校验
  envelope 后转发；慢消费者关闭。miniredis E2E 覆盖 room push、viewer game
  push、未授权 viewer 不投递和共享频道引用计数。
- R4B-3：Room Runtime 新增 `FanoutPublisher` 窄接口；create / join / leave /
  ready / host action / expire 在事务成功后 best-effort 发布 `RoomEventView`，
  `SendMessage` 发布 `room.message_received`（replay 不重复发布）。
  `RoomFanoutAdapter` 将其映射为 frozen envelope 并发布到共享
  `mv:realtime:v1` 频道；发布失败不回滚业务，REST 事件仍为补偿来源。
  StartCoordinator direct room event fanout 已由 R4B-4 单独覆盖。
- R4B-4：`StartCoordinator` 在 Game Runtime 事务内写入并提交的 room 事件
  现在复用 `RoomFanoutAdapter` 提交后 best-effort 发布。`RoomStartPort`
  返回已提交的 `RoomEventView`；Game Runtime 在 Start / PlayerExit / tick /
  applyAction 事务成功后统一调用 `publishRoomEvents`。覆盖 `room.game_started`、
  `room.member_left`、`room.host_transferred`、`room.closed` 和
  `room.result_ready`。发布失败不回滚 MySQL / Game Runtime，REST / MySQL 仍
  是权威查询与补偿来源。Go 集成测试覆盖开局、正常结算和全部玩家离开异常
  结算事件；真实 MySQL/Redis/API 三组 Playwright 回归通过。
- R4 Web：新增浏览器 `mvws.v1` ticket 客户端、room / room_chat 订阅、
  server-ready 同步、事件序号去重/缺口检测、重连退避和 REST invalidation。
  RoomPage 在 WS open 时停用原轮询；REST 仍为权威查询来源，WS 快照/事件只
  更新或失效 React Query 缓存。Web Vitest 覆盖订阅、快照、去重、gap 重连、
  退避和 dispose。真实 MySQL/Redis/API/Playwright 加入与断线重连 E2E 已通过；
  GamePage game stream 已在 R4 GamePage 轮完成。
- R4 Web Integration：真实 MySQL + Redis 7.2.7 + Go API + Realtime Runtime +
  Vite 环境中，Playwright 两个 Browser Context 验证 A 创建房间、B 通过邀请
  加入后 A 无 REST 轮询仍能看到成员；关闭 A 的 WS 后客户端重新取 ticket 并
  建立第二个连接；B Ready 后 A 通过重连后的 room stream 看到 `1 已准备`。
  本轮发现并修复两个真实集成缺陷：浏览器必须同时提供 `mvws.v1` 和
  `mvws.ticket.<token>` 子协议；Gorilla Upgrader 需使用服务端 Origin 白名单
  结果，避免默认同源校验拒绝 Vite 到 Runtime 的合法跨端口 Origin。
- R4 GamePage：新增 `GameRealtimeSocket`、`GameRealtimeSync` 和
  `useGameRealtime`。GamePage 在 WS open 时停用 projection / clues / votes
  轮询，closed / retrying 时恢复 REST fallback；`game.subscribe` 携带
  `room_id + game_id + last_game_seq`，快照写入 React Query，增量按
  `event_id` 去重、`seq` gap 触发重连快照。`game.clue_found` 等 player-scope
  私有事件只发给行动者；另一玩家通过 REST invalidation / refresh 补偿。
  Playwright 双浏览器覆盖 A/B 独立搜证、B 显式刷新后搜证、A 关闭 WS 重连和
  Search 自动推进。REST 与 Go Runtime 仍是权威状态源，不宣称 exactly-once。
- R5 前置：`heartbeat.ping` 已由服务端支持并由 GamePage 客户端每 20 秒发送；
  服务端返回 `heartbeat.pong` 和可跟踪的 room/game seq。Vitest 与 Go 单测
  已覆盖；R5 已完成真实浏览器回归。
- R5 前置：显式 `resync.request` 已接入 Room/Game 同步。服务端校验 claims 与
  active 订阅后返回授权快照；客户端重置 cursor 后整体替换投影。Go 单测与
  Web Vitest 覆盖；R5 已通过真实浏览器人为 seq gap E2E。
- R5 已完成：Session 撤销广播、本地双实例 room 事件、人为 seq gap 触发
  `resync.request`、私有事件权限补偿矩阵和双浏览器 E2E 均已通过。
- R6 Presence 已完成：`RoomPresence` 使用 Redis ZSET 和 90s TTL；room.subscribe
  写入 presence，`heartbeat.ping` 续期，连接关闭 Leave；room.snapshot 可选
  `online_user_ids` 只做 best-effort 展示，Redis 失败时省略。单元/miniredis
  集成覆盖 Join/Leave/Online、幂等、过期、disabled 和断开清理。
- 剩余边界：生产 Redis / 负载均衡多实例、长时稳定性与性能，以及完整
  GATE-WS 仍需单独验收。
