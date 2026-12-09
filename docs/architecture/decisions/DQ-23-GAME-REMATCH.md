# DQ-23 Game Rematch / Restart Baseline

> 状态：APPROVED / OWNER-AUTHORIZED
> 批准日期：2026-12-01
> 批准来源：负责人下发 `PLAY-005: Implement Game Rematch / Restart`，明确采用该任务
> 所列推荐业务规则作为默认决策基线。
> 范围：Script Murder Playable MVP Rematch only

## 1. 决策

1. Rematch 不复用原 `GameSession`。
2. Rematch 创建新的 `game_rooms` 记录，不覆盖旧 Room。
3. 新 Room 固定使用原 GameSession 绑定的同一 `script_version_id`。
4. 已结束 GameSession 的任一合法参与者可以发起 Rematch。
5. 发起人自动成为新 Room Host。
6. 上一局参与者作为候选名单返回；玩家通过现有 Join 规则选择加入，发起人已自动加入。
7. 新 Room 的所有成员重新 Ready。
8. 新 GameSession 只能在现有 Room Ready/Start 流程通过后创建，并重新随机分配身份。
9. 旧 GameSession、事件、线索、投票、结算和结果保留。
10. 不复制旧身份、投票、线索、行动、事件或结果。
11. `Idempotency-Key` 复用 Room Create 的幂等机制。
12. Rematch 不绕过 Room、Game、Auth、Authorization 或 Lifecycle 校验。

## 2. Eligibility

- 原 GameSession 必须存在。
- 原游戏状态必须为 `completed` 或 `aborted`。
- 原 GameResult 必须已经持久化。
- 发起人必须是原 GameSession 的 `game_players` 参与者。
- 原 Room 必须存在。
- 原 Script Version 必须仍满足 Room Create 的可玩性校验。

## 3. Room Semantics

- `game_rooms.rematch_of_game_id` 记录来源 GameSession。
- 新 Room 的容量、模式配置和规则模板复用原 Room。
- `password` / `invite_only` 房间的 Rematch 首版降级为 `private`，避免伪造不可恢复的
  密码或邀请 token。
- 原 Room 的 `public` / `private` 可见性保留。
- 新 Room 的生命周期、等待过期、Join、Ready、Host Management 与普通 Room 相同。

## 4. Idempotency / Concurrency

- Rematch API 要求 `Idempotency-Key`。
- 同一用户、同一幂等键、同一规范化 Room Create payload 重放返回同一个新 Room。
- 不同幂等键允许产生不同 Rematch Room；本决策不宣称全局 Exactly-once。
- Room Create、成员创建、来源关联和幂等记录必须处于同一数据库事务。

## 5. Non-goals

- 不原地重置 GameSession。
- 不复制旧游戏状态。
- 不自动让候选参与者加入新 Room。
- 不实现 Game History、Replay、WebSocket 或 AI DM。
- 不修改 DQ-20、DQ-22 或任何 ADR 状态。
