# ADR-R1：Realtime R1 范围与字段语义

- 状态：Accepted
- 日期：2026-12-10
- 批准证据：负责人授权按工程判断确定 Realtime R1 范围与字段语义
- 覆盖：ADR-002、ADR-004、ADR-005、ADR-006
- 边界：只冻结实时协议字段与状态/事件语义，不实现代码，不冻结完整事件目录

## 1. 决策范围

Realtime R1 只解决阻碍后续实现的最小协议边界，不进入 Go/Web/Redis 代码实现：

1. 接受 ADR-002 的 WebSocket Envelope 与 stream 语义。
2. 接受 ADR-004 的 `event_seq` 与 `state_version` 分离语义。
3. 接受 ADR-005 的独立 pause / resume 控制命令。
4. 接受 ADR-006 的等待房聊天 `room_chat` 独立流。
5. 接受重连必须“先鉴权，再快照，后增量”的方向。

R1 不实现 WebSocket、Redis Adapter、Web reducer、事件 payload 目录或 AI 流。

## 2. WebSocket Envelope

服务端到客户端统一 Envelope 为：

```text
event_id, event_type, stream, stream_id, seq,
schema_version, game_id, timestamp, payload
```

| 字段 | 决策 | 理由 |
| --- | --- | --- |
| `event_id` | 服务端生成的全局唯一纯 26 字符 ULID；客户端首选去重键 | 与资源 ID 决策一致；网络重发/补偿天然需要幂等去重 |
| `event_type` | 稳定点分事件类型，如 `game.phase_changed` | 稳定类型便于 reducer、审计和契约校验 |
| `stream` | `system`、`room`、`room_chat`、`game`、`ai_progress`、`ai_stream` | 权威状态、房间状态、聊天、对局和 AI 进度天然具有不同生命周期 |
| `stream_id` | 纯 26 字符 ULID；room/room_chat/game 为对应资源 ID，system 为 connection_id | 保证同一 stream 内可用唯一 ID 定位序列空间 |
| `seq` | 同一 `stream + stream_id` 内单调递增；持久流不允许缺口 | 缺口驱动补偿，重发由 `event_id` 去重，不宣称 Exactly-once |
| `schema_version` | 载荷契约版本，正整数 | Envelope 结构稳定，payload 需要独立演进 |
| `game_id` | `game` / `ai_stream` 必填；其他流为 null | 避免等待房消息伪造对局上下文 |
| `timestamp` | 服务端写入的 UTC RFC 3339 | 客户端本地时钟不作为权威 |
| `payload` | 服务端完成 ACL / reveal gate / Viewer 投影后的 DTO | 前端隐藏字段不是权限边界 |

MVP 实现优先级是 `system`、`room`、`room_chat`、`game`。
`ai_progress` 与 `ai_stream` 只接受字段和生命周期，不进入本轮 MVP 门禁。

## 3. 事件与状态版本

- `game_events.seq`：单局权威事件序号，`current_event_seq` 表示最新事件尾。
- `game_sessions.state_version`：仅规则状态变更递增。
- 阶段、搜证、投票、暂停、恢复、结算、角色状态、线索认领、技能同时推进 `event_seq` 与 `state_version`。
- 聊天、私聊、AI DM 正式消息、NPC 正式叙事只推进 `event_seq`，不推进 `state_version`。
- `game_states.last_event_seq` 表示最后一条实际应用进规则状态的事件。
- 状态事件后 `last_event_seq = current_event_seq`。
- 纯消息事件后允许 `last_event_seq < current_event_seq`。

这样拆分的原因：

1. 聊天和叙事也是复盘/审计需要的权威事件，但不应造成规则状态版本抖动。
2. `state_version` 更适合命令冲突和规则并发控制。
3. `event_seq` 更适合事件日志、补偿和断线续传。
4. 二者合并会同时损害这两个用途。

## 4. 快照与补偿

重连顺序固定为：

1. 校验 Session 和 WebSocket ticket。
2. 校验房间成员、游戏席位、角色和授权。
3. 读取客户端保存的 `last_room_seq`、`last_room_chat_seq`、`last_game_seq`、`last_state_version`。
4. 如果授权视图变化、事件已归档或缺口过大，返回新快照。
5. 如果增量可见且连续，返回快照或增量。
6. 客户端清空旧投影后应用快照，不做旧/新状态双向合并。
7. 大快照走 HTTP 投影接口，不塞入单条 WebSocket 消息。
8. 持久流 `seq <= 当前值` 忽略；`seq > 当前值 + 1` 请求补偿。

理由：

- 浏览器不能成为状态权威。
- 服务端权限或 reveal gate 改变后，增量不足以重建合法视图。
- 这避免了把旧投影与新快照双向合并造成不可审计状态。

## 5. 暂停与恢复

使用独立命令：

```text
POST /api/v1/games/{game_id}/pause
POST /api/v1/games/{game_id}/resume
```

语义：

1. 仅房主/被授权控制者可调用；MVP 以房主为准。
2. 请求必须带 `Idempotency-Key` 与 `expected_version`。
3. `expected_version` 对应 `game_sessions.state_version`。
4. 同事务内锁行、校验状态机、写权威事件、推进 `state_version` 和 `event_seq`。
5. 暂停保存剩余毫秒；恢复重设权威 deadline。
6. 提交成功后才允许广播。

理由：

- 房间通用 host-actions 不应继续承载对局内控制。
- 暂停/恢复需要规则状态、timer 和事件审计一致，不能靠前端本地计时。
- 幂等和乐观并发可避免重复暂停事件。

## 6. 等待房聊天

使用独立流：

```text
stream = room_chat
stream_id = room_id
seq    = room_messages.chat_seq
```

语义：

1. 只允许有效房间成员读取和发送。
2. `chat_seq` 在 `room_id` 内严格递增，与 `room_events.seq`、`game_events.seq` 独立。
3. 消息幂等键为 `room_id + sender_user_id + client_message_id`。
4. MVP 只支持文本；不支持编辑、撤回、线程或附件。
5. 聊天失败、限流或审核失败不得阻塞准备、开局等主流程。
6. 游戏开始后停止等待房聊天，正式游戏消息走独立游戏流。

理由：

- 聊天与房间状态变更生命周期不同，独立序号避免相互阻塞。
- 独立 stream 便于限流、审核降级和断线补偿。
- 使用数据库持久化可避免把 Redis 当作权威来源。

## 7. 实现与交付边界

R1 不做：

- WebSocket 服务器实现。
- Redis Pub/Sub 或 Stream 实现。
- Web snapshot reducer。
- 完整事件 payload 目录冻结。
- AI DM / AI stream 实现。
- Exactly-once 承诺。

后续顺序：

1. R2：按本决策冻结 Contracts / JSON Schema / 生成类型。
2. R3：实现 Go 权威事件发布、授权 Viewer 投影和 Redis 扇出。
3. R4：实现 Web 快照 + 增量 reducer，保留 REST fallback。
4. R5：双浏览器重连、乱序、权限和恢复测试。
5. R6：等待房聊天独立接入与降级测试。

## 8. 为什么采用该组合

该组合与仓库已有表结构、API、事件架构和权威边界最接近，改动面最小：

- 已存在 `room_events.seq`、`room_messages.chat_seq`、`game_events.seq`、`state_version`。
- 已存在 Go Viewer 投影和 MySQL 权威状态源。
- 已存在 Redis 只作为缓存/协调层、不作为权威数据源的架构约束。
- 统一 Envelope 能避免 `session_id`、`messageId`、`sequence`、`projectionVersion` 等旧字段继续扩散。
- 只接受语义而不立即实现，可以让 R2 的契约冻结和 R3 的代码实现都有明确边界。
