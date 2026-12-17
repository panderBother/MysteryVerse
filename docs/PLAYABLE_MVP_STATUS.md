# MysteryVerse Playable MVP Status

> 日期：2026-12-17
> 状态类型：Current implementation index
> 目标：以本地可启动、多人加入、完成一局推理游戏为当前开发主线。
> 边界：DQ-22、DQ-20、ADR-001/007/008 与 AI DM 仍为 Proposed / 未批准门禁；
> Realtime R1/R2/R3/R3b/R4A/R4B-1/R4B-2/R4B-3/R7 已完成协议冻结、Go commit 后
> outbox fanout、ticket + `mvws.v1` 握手、game/room/room_chat 订阅快照、
> 心跳/背压、授权连接注册表、Redis push bridge、Room Runtime 与
> StartCoordinator direct room event fanout；RoomPage room/room_chat 与
> GamePage game Web reducer 已接入，真实 MySQL/Redis/API/GamePage 重连 E2E
> 已验证；R5 已完成本地双实例、Session 撤销、人为 seq gap 与权限补偿 E2E；R7 已提供 Game 大快照优先 HTTP 路径；R8 已提供 AI progress/stream 的授权 ticket、viewer 级 publisher、WS 订阅/snapshot 和 Web reducer 本地候选；R9 已提供 Go Agent Run progress bridge 本地候选；R10 已提供最小授权 Agent Run 业务调用链和 ticket 授权；R11 已提供 Agent Run ownership MySQL 持久化和重启/跨进程授权恢复。GATE-WS 未通过；生产多实例仍 NOT VERIFIED。

## 1. 状态定义

| 状态 | 含义 |
| --- | --- |
| `IMPLEMENTED` | 代码存在并通过编译/类型检查，但可能未做过完整业务验证 |
| `TESTED` | 有自动化测试覆盖当前实现边界 |
| `VERIFIED` | 在真实启动的完整环境中做过可复现验证 |
| `PARTIAL` | 只覆盖流程的一部分，或缺少关键协作/异常路径 |
| `NOT IMPLEMENTED` | 当前没有实际实现 |
| `BLOCKED` | 受未批准决策、外部环境或前置能力阻断 |

## 2. 当前仓库与启动状态

| 项目 | 状态 | 实际证据 |
| --- | --- | --- |
| Monorepo 与依赖清单 | IMPLEMENTED | `package.json`、`backend/go.mod`、`ai_service/pyproject.toml` |
| Web 构建配置 | IMPLEMENTED / TESTED | React、Vite、TypeScript、Tailwind、Vitest |
| Go API 入口 | IMPLEMENTED | `backend/cmd/api/main.go` |
| MySQL Migration | IMPLEMENTED / TESTED | `backend/migrations/00001` 至 `00009` |
| Python AI 服务 | IMPLEMENTED / TESTED | 非 P0，当前 Mock Provider 可用 |
| Docker Compose | IMPLEMENTED / STATIC-VERIFIED | 包含 MySQL、Redis、Migration、Seed、Go API、Web；AI 使用独立 `ai` Profile |
| 当前机器 Docker/MySQL/Redis | BLOCKED | `stack-preflight` 确认 Docker CLI 缺失、当前用户非管理员；WSL Ubuntu 存在但 Docker Desktop 集成失效；本机 MySQL 凭据不可用 |
| 完整应用真实启动 | NOT VERIFIED | Web 可单独启动；Go API 需要可连接的 MySQL，当前机器无法完成完整链路验证 |

## 3. 可玩性矩阵

| 环节 | 当前实现状态 | 当前测试状态 | 前置依赖 | 缺失内容 | 玩家体验影响 | 优先级 | 下一步 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| A. 登录和用户系统 | IMPLEMENTED | TESTED（Go + Web） | MySQL、Session/Cookie | 无找回密码/邮箱验证；真实 E2E 未验证 | 玩家可以注册、登录、登出 | P1 | 启动真实 MySQL 做端到端验证 |
| B. 游戏首页 | IMPLEMENTED | TESTED（Web 组件/HTTP） | `/me`、剧本和房间目录 | 真实 Seed 数据尚未在本地 MySQL 验证 | 玩家能看见可玩剧本与公开房间 | P1 | 执行 Docker Seed 验证 |
| C. 房间创建 | IMPLEMENTED | TESTED（Go HTTP/Service） | 已发布可玩剧本版本 | Demo Seed 的 MySQL/Docker 链路尚未验证 | 有剧本时可创建公开房间 | P1 | 执行 Seed + Room Smoke |
| D. 房间加入 | IMPLEMENTED | TESTED（Go Unit/HTTP + Web 组件） | 邀请 token、房间状态、Session/CSRF | 短房间码、批量定向邀请通知和真实 MySQL/浏览器 E2E 未验证 | 房主可分享链接；玩家可匿名查看邀请、登录返回并加入 | P1 | 真实 DB/多浏览器 E2E；短房间码后续增强 |
| E. 房间成员管理 | IMPLEMENTED | TESTED（Go + Web 交互） | 房间成员投影、房主权限 | 断线超时自动转移仍待后续 | 房主可踢人、转移房主和关闭房间 | P1 | 补充多实例/断线自动转移 |
| F. 房间聊天 | IMPLEMENTED | TESTED（REST + Go fanout + Web Vitest + Playwright）；WS 契约 FROZEN | 房间成员、限流、room_chat seq | 作者软删除已实现并集成验证；生产多实例与 GATE-WS NOT VERIFIED | RoomPage 快照 + 增量已接入，WS open 停用轮询，closed/retrying 恢复 REST | P2 | 生产 Realtime 验收 |
| G. 玩家准备 | IMPLEMENTED | TESTED（Go + Web API） | 房间等待状态 | 无自动重连标记 | 玩家可以准备/取消准备 | P1 | 增加断线状态 |
| H. 游戏开始 | IMPLEMENTED | TESTED（Go Service/HTTP integration） | 全员准备、角色数与玩家数一致 | Demo Seed 真实 DB 启动尚未验证 | 满足条件时房主可开局 | P2 | Docker Stack + Seed Integration |
| I. 角色分配 | IMPLEMENTED | TESTED（Go） | 可编译剧本、席位快照 | Demo 使用公开角色档案；私密正文未绕过 AAD 门禁 | 玩家可查看自己的身份和公开目标 | P2 | Docker Stack + Seed Integration |
| J. 游戏阶段管理 | PARTIAL | TESTED（Domain + Go integration）；控制契约 FROZEN | 阶段配置、StateVersion | pause/resume HTTP、Timer Worker 未完成 | 支持阅读完成、房主推进和 HTTP `advance-phase` | P2 | R3 实现 pause/resume 与 Timer |
| K. 玩家行动 | PARTIAL | TESTED（Go + Web API） | 当前阶段、角色权限 | 质询/讨论等复杂行动未进入当前闭环 | 阅读完成、搜证、投票可操作 | P2 | 先完成当前最小案件闭环 |
| L. 投票 | IMPLEMENTED | TESTED（Go + Web API） | 投票阶段、投票资格 | 平票重投和复杂组合规则未冻结 | 玩家可提交指控或弃权 | P2 | 保持候选规则，不擅自冻结 DSL |
| M. 游戏状态同步 | PARTIAL | TESTED（REST + HTTP Snapshot + Go fanout + Room/GamePage Web Vitest + Playwright）；WS 契约 FROZEN | Projection/Events/seq | R5 已完成本地验证；R7 Game HTTP snapshot 已本地验证；生产多实例与 GATE-WS NOT VERIFIED | Waiting Room 和 GamePage 快照/增量已接 React Query，GamePage 初始加载走授权 HTTP snapshot，REST fallback 保留 | P2 | 生产 Realtime 验收 |
| N. 胜负判定 | IMPLEMENTED | TESTED（Go） | 投票完成或超时 | 复杂阵营/组合目标未冻结 | 当前支持唯一指认/平票规则 | P2 | 继续使用已实现候选规则 |
| O. 结算 | IMPLEMENTED | TESTED（Go + Web API） | game_results | AI 点评仍 P1/Blocked | 可查看结果、胜方和揭示角色 | P2 | 端到端截图/回归 |
| P. 退出与重开 | IMPLEMENTED | TESTED（Unit + Web）；DB Integration SKIPPED | Game Result、Script Version、Room Create | 真实 MySQL Rematch E2E 未验证 | 可创建同剧本版本的新 Room 并重新准备 | P0 | 真实 API/MySQL 验证 |
| Q. 异常处理 | PARTIAL | TESTED（核心错误路径） | 统一错误 envelope | 页面级失败恢复、断线和过期提示不全 | 错误可显示，但复杂恢复未完整 | P2 | 补异常矩阵 |
| R. 多人联机 | PARTIAL | TESTED（API；无真实多人 E2E） | 多浏览器、MySQL、房间权限 | 无 WebSocket；无 Playwright 多用户测试 | 多人 API 逻辑存在，实时体验未验证 | P3 | Docker 环境 + 多上下文 E2E |
| S. 完整游戏测试 | NOT IMPLEMENTED | NOT VERIFIED | Seed、启动链、多玩家 | 没有一局完整真实浏览器自动化 | 尚不能宣称完整可玩闭环已验证 | P0 | 建立 Playable E2E |

### 3.1 Backend Module Matrix

| 模块 | 状态 | 证据 / 缺口 |
| --- | --- | --- |
| Auth / Session / CSRF | IMPLEMENTED / TESTED | 注册、登录、登出、Cookie、CSRF、Origin |
| User Profile | IMPLEMENTED / TESTED | `GET/PATCH /me`；前端资料页未实现 |
| Script Catalog / Detail / Publish | IMPLEMENTED / TESTED | 列表、公开详情、草稿、版本、发布；前端详情页已接入公开投影和创建房间 |
| Room Lifecycle | IMPLEMENTED / TESTED | 创建、加入、邀请创建/解析/撤销、退出、关闭、过期、房主迁移；真实 MySQL Integration NOT VERIFIED |
| Room Host Management | IMPLEMENTED / TESTED | kick、transfer_host、close Service/HTTP |
| Room Chat REST | IMPLEMENTED / TESTED | 独立 chat_seq、幂等、权限、限流、作者软删除；真实 MySQL integration 与 room_chat WS E2E 通过 |
| Game Start / Roles / Projection | IMPLEMENTED / TESTED | Go Runtime 与权限投影 |
| Game Phases / Actions / Evidence | IMPLEMENTED / TESTED（候选协议） | entry/exit DSL、完整 reveal gate 未冻结 |
| Voting / Settlement | IMPLEMENTED / TESTED（候选规则） | 复杂平票/阵营组合规则未冻结 |
| Game Leave | IMPLEMENTED / TESTED | HTTP、重复请求、最后玩家结算、ResultReady |
| Restart / Rematch | IMPLEMENTED / TESTED（Unit + Web） | 新 Room、同 Script Version、原参与者候选；DB Integration NOT VERIFIED |
| Game History | IMPLEMENTED / TESTED（Unit + HTTP + Web） | G13/G14 历史列表与详情；MySQL Integration NOT VERIFIED |
| Replay | PARTIAL | Result/Events 可读；完整 Replay API 未实现 |
| WebSocket | CONTRACT FROZEN / SERVER PARTIAL / WEB ROOM PARTIAL（R4A+R4B-1+R4B-2+R4B-3+R4-WEB） | REALTIME-R2/R3/R3b/R4A/R4B-1/R4B-2/R4B-3/R4-WEB；ticket、握手授权、三流快照、心跳背压、registry + Redis push bridge、room/room_chat 提交后 fanout、RoomPage room/room_chat sync 已有 Go/Web 测试，GATE-WS 未通过 |

### 3.2 Frontend Page Matrix

| 页面 / 能力 | 状态 | 缺口 |
| --- | --- | --- |
| Login / Register | IMPLEMENTED / TESTED | 找回密码、邮箱验证未实现 |
| Home / Lobby | IMPLEMENTED / TESTED | 最近历史、推荐、完整筛选未实现 |
| Script List | IMPLEMENTED / TESTED | 完整筛选、评分和推荐未实现 |
| Script Detail | IMPLEMENTED / TESTED | 公开元数据、公开角色/搜证预览、创建房间、Loading/Error/Retry；真实 API E2E 未验证 |
| Create / Join Room | IMPLEMENTED / TESTED | 房主邀请链接、公开 `/invite/:token`、登录返回与密码房加入已接入；短房间码未实现 |
| Waiting Room | IMPLEMENTED / TESTED | 房主管理与邀请生成/复制/撤销已接入；断线状态不完整 |
| Host Management UI | IMPLEMENTED / TESTED | kick/transfer/close 确认流程 |
| Game Page / Identity / Evidence | IMPLEMENTED / TESTED | 依赖真实 DB E2E |
| Actions / Voting | IMPLEMENTED / TESTED | 当前最小案件流程 |
| Result | IMPLEMENTED / TESTED | Rematch 已接入；真实 MySQL E2E 未验证 |
| Profile | NOT IMPLEMENTED | 后端 API 已有 |
| History | IMPLEMENTED / TESTED | `/me/history` 与 `/me/history/:gameId`；真实 API E2E 未验证 |
| Replay | NOT IMPLEMENTED | 仅有结果与事件基础 |

## 4. 本轮已落地的可玩链路代码

### 4.1 Web

- `/login`：邮箱注册、登录、记住设备、Session 恢复。
- `/`：公开剧本、公开房间和房间 ID 加入入口；剧本标题和封面链接到详情。
- `/scripts/:scriptId`：公开剧本详情、无私密正文预览和创建等待房入口。
- `/rooms/:roomId`：加入、成员列表、准备、等待房聊天、房主开局、生成/复制/撤销邀请。
- `/invite/:token`：公开邀请解析、登录返回、密码房加入和不可加入状态展示。
- 等待房房主可踢人、转移房主、关闭房间，所有高风险动作有确认层。
- `/games/:gameId`：角色私密信息、阶段、阅读完成、房主推进、搜证、线索、
  投票、暂停/恢复、放弃本局、结算展示和“再开同剧本”Rematch。
- 统一 HTTP Adapter 自动添加 `Idempotency-Key` 与可读 CSRF Cookie 对应的
  `X-CSRF-Token`。

### 4.2 Go API

- 登录/注册成功同时设置 HttpOnly Session Cookie 和可读 CSRF Cookie。
- 新增 `POST /api/v1/games/{game_id}/advance-phase`，复用已存在的
  `AdvancePhase` 领域/服务逻辑。
- 新增 `POST /api/v1/games/{game_id}/leave`；局内房主离开自动转移给最早有效成员。
- 游戏正常结束或异常结束时，房间从 `in_game` 进入 `result_ready`。
- 新增 `POST /api/v1/games/{game_id}/rematch`，创建绑定原 Script Version 的新 Room；
  发起人成为 Host，原参与者作为候选名单。
- 新增 `POST /api/v1/rooms/{room_id}/invitations`、
  `POST /api/v1/rooms/{room_id}/invitations/revoke` 和匿名可用的
  `POST /api/v1/invitations/resolve`；邀请 raw token 不落库，仅保存 token hash。
- 开局事件仍通过 `room.game_started` 事件携带 `game_id`，等待房前端可据此进入游戏。

### 4.3 Seed 与本地栈

- `backend/internal/seed` 使用固定 `system_seed` ID，单事务写入规则模板、已发布
  两角色剧本、四阶段、搜证点和线索。
- `backend/cmd/db-seed` 是独立命令，不启动 API、WebSocket、Runtime 或 AI。
- MySQL Advisory Lock 与固定 ID/slug 防止并发重复；已存在时只校验，不覆盖。
- Compose 默认启动 MySQL、Redis、Migration、Seed、API 和 Web；AI 通过 `ai`
  Profile 后置。
- Go readiness 在运行期 Ping MySQL，依赖失败返回 `503 DEPENDENCY_UNAVAILABLE`。

## 5. 当前最关键阻塞点

1. 游戏历史基础查询与页面已实现；真实 MySQL/API/Browser E2E 尚未验证。
2. Rematch 的真实 MySQL/API/Browser E2E 尚未验证。
3. WebSocket Envelope、事件/状态版本、pause/resume 和 room_chat 契约已由 REALTIME-R2 冻结。
4. R4A/R4B-1/R4B-2/R4B-3/R4B-4 已实现 game/room/room_chat 订阅快照的 WS
   server、心跳背压、授权连接注册表、Redis push bridge、Room Runtime 与
   StartCoordinator direct room event fanout；RoomPage / GamePage 已接入
   快照 + 增量并保留 REST fallback，真实单实例重连 E2E 已通过。
   Session 撤销广播、多实例、人为 seq gap 和完整权限补偿 E2E 已在本地双
   Runtime 验证通过；GATE-WS 与生产部署验收仍未通过。
5. Docker Runtime/Compose 首次启动已按当前策略 DEFERRED，不作为 Feature Complete
   的前置；真实 MySQL Integration 仍 `NOT VERIFIED`。
6. 本机 MySQL 开发凭据不可用，Go API 与 Seed 都只能验证到清晰的连接失败点。

## 6. Playable MVP 开发路线

| Phase | 目标 | 当前状态 | 退出条件 |
| --- | --- | --- | --- |
| 1. 启动链路 | Web/API/MySQL/Redis 可本地启动 | PARTIAL | Docker 一键启动、Migration、Health 全通过 |
| 2. 用户与房间 | 注册到等待房完整可用 | PARTIAL | 两浏览器加入/聊天/准备/开局通过 |
| 3. 核心游戏 | 角色、阶段、行动、投票、结算 | PARTIAL | 一局最小剧本全流程通过 |
| 4. 实时交互 | WebSocket、重连、事件补偿 | OUTBOX FANOUT + R4A/R4B-1 SNAPSHOT/HEARTBEAT + R4B-2 REGISTRY/PUSH BRIDGE + R4B-3 ROOM/CHAT FANOUT + R4B-4 DIRECT ROOM EVENT FANOUT + R4-WEB ROOM/GAME REDUCER + R5 DONE（LOCAL VERIFIED） | 生产 Realtime 与 GATE-WS 验收 |
| 5. 前端体验 | 完整玩家界面 | PARTIAL | 登录到结算全部真实 API 驱动 |
| 6. 预置流程 | 非 AI 可玩剧本 | IMPLEMENTED / UNIT-TESTED；DB NOT VERIFIED | 可重复 Seed 与游戏启动验证 |
| 7. 集成测试 | 多玩家完整闭环 | DONE（PLAY-008） | Playwright 双上下文 + 真实 MySQL/API/Web |
| 8. 运行交付 | 一键启动与文档 | IMPLEMENTED / STATIC-VERIFIED；DOCKER NOT VERIFIED | Compose、Seed、Migration、README、验收 |

## 7. 任务状态

| Task ID | 目标 | 状态 | 验收 |
| --- | --- | --- | --- |
| `PLAY-001` | 前端登录、大厅、等待房、基础游戏工作区与 CSRF/Idempotency | IMPLEMENTED / TESTED | Web 测试、Lint、类型检查和 Build 通过 |
| `PLAY-002` | 可重复 Demo Script Seed 与 `db-seed` 命令 | IMPLEMENTED / UNIT-TESTED；DB NOT VERIFIED | 空库迁移后可查询并创建可玩房间 |
| `PLAY-003` | Docker 化 Web/API/Migration/Seed 一键启动 | IMPLEMENTED / STATIC-VERIFIED；DOCKER NOT VERIFIED | 新机器按 README 启动并健康检查 |
| `PLAY-004` | Game Leave / Host Management | IMPLEMENTED / TESTED；DB Integration NOT VERIFIED | 真实 MySQL/API 验证 |
| `PLAY-005` | Game Rematch / Restart | IMPLEMENTED / UNIT-TESTED / WEB-TESTED；DB INTEGRATION SKIPPED | 新 Room、身份不继承、幂等与历史保留 |
| `PLAY-006` | Game History 后端/API/前端与测试 | IMPLEMENTED / TESTED（Unit + HTTP + Web） | G13/G14、统计口径、权限投影；MySQL Integration NOT VERIFIED |
| `PLAY-009` | Script Detail / Room Creation | IMPLEMENTED / UNIT-TESTED / WEB-TESTED；DB Integration NOT VERIFIED | 公开详情投影和创建房间闭环 |
| `PLAY-010` | Room Invitation & Join Flow | IMPLEMENTED / TESTED；Browser E2E 与 MySQL Integration 在 PLAY-011 中 PASS | 邀请创建/解析/撤销、登录返回、密码房加入和 Web 房主 UI |
| `PLAY-011` | Room Invitation E2E Verification | DONE；Browser E2E 7/7 PASS、MySQL Integration PASS、并发集成 PASS、Docker/Compose NOT VERIFIED | Playwright 邀请全链路、安全边界和真实 MySQL 并发验证 |
| `PLAY-008` | Two-Player Complete Game Lifecycle E2E | DONE；双浏览器 1/1 PASS、真实 MySQL/API/Web PASS | 注册→建房→加入→Ready→开局→搜证/投票→结算→历史→Rematch→第二局 |

## 8. 当前结论

项目已经不再只有 Foundation 页面。登录、房间和核心游戏服务已经通过 Web 客户端
连到现有 Go API；Demo Seed、独立 `db-seed` 和完整 Compose 依赖链也已实现。

邀请链接与加入闭环已在 `PLAY-010` 实现；`PLAY-011` 已通过真实浏览器
Playwright E2E（7/7 PASS）和真实 MySQL 集成/并发测试完成端到端验证。
PLAY-008 已用两个独立 Browser Context 完成从注册、建房、加入、开局到结算、历史和 Rematch 的真实浏览器闭环；状态同步验证使用现有 REST 刷新/轮询。完整可玩 MVP 链路已可启动，Docker/Compose 验收按当前策略继续 DEFERRED。

## 9. 本轮验证证据

| 检查 | 结果 |
| --- | --- |
| `./scripts/mv.ps1 check` | PASS |
| Contracts Registry / 生成漂移 | PASS，148 definitions（REALTIME-R2） |
| SQLC 生成漂移 | PASS |
| Web ESLint / TypeScript / Prettier | PASS |
| Web Vitest | 65 passed（10 files；含 Script Detail、History、Rematch 和 Invitation） |
| Go Vet / Test / Build | PASS；room/game 集成测试在真实 MySQL `127.0.0.1:3307` 执行通过（PLAY-011） |
| Python Ruff / Mypy / Pytest / Build | PASS；63 passed，4 skipped（MySQL integration 条件跳过） |
| Web Dev Server | `/login`、`/`、`/src/main.tsx` 均返回 HTTP 200 |
| Chrome Headless DOM | `/login` 已渲染标题、登录/注册和主操作 |
| Chrome Headless Screenshot | Desktop 1440×900、Mobile 390×844 均生成非空 PNG |
| Python AI 实际启动 | PASS；`/health/live`、`/health/ready` 均 HTTP 200 |
| Go API 实际启动（历史记录） | 已在 PLAY-011 中解决；当前 PASS |
| Redis | NOT VERIFIED；当前应用启动在数据库连接前已失败 |
| Seed Spec / Policy / ID | PASS（Unit） |
| Seed MySQL Integration | PASS；真实 MySQL Seed 测试执行并清理通过（PLAY-011） |
| Compose YAML / dependency graph | PASS（Static） |
| Docker Build / Compose Up | NOT VERIFIED；当前无 Docker CLI |
| PowerShell / Compose / Workflow Syntax | PASS（Parser、PyYAML、Actionlint） |
| 运行期 readiness fail-closed | PASS（Go Unit） |
| Docker preflight | BLOCKED；Docker CLI 缺失，宿主 3307/6379/8080/5173 可用 |
| 宿主机 MySQL 3306 冲突规避 | STATIC-FIXED；Compose 默认映射宿主 3307 |
| 完整多人游戏 | PASS（REST + 双用户 Ready/Start，Browser E2E） |
| Playwright Browser E2E（PLAY-011） | PASS；7/7 场景（真实 Chromium，独立 Context） |
| Go room/game MySQL Integration（PLAY-011） | PASS；MYSQL_TEST_DSN=127.0.0.1:3307/mysteryverse |
| Go 邀请并发集成（PLAY-011） | PASS；4 并发 Join 单次邀请恰好 1 成功；同 key Create 无重复；Revoke 后 Join 全部拒绝 |
| Go API 实际启动（PLAY-011） | PASS；:8080 + MySQL 3307 + demo seed |
| Playwright 完整生命周期（PLAY-008） | PASS；1/1（双 Context，真实 MySQL/API/Web，约 1.1 分钟） |
| Playwright 邀请边界重跑（PLAY-008） | PASS；设置 `MYSQL_TEST_DSN` 和 `MYSQL_CLI` 后 3/3 |
| Realtime R5 E2E（本轮） | PASS；4/4：双实例、gap resync、session revocation、private clue compensation |
| Realtime R6 Presence | PASS；Go build / vet / 全量 test，SQLC / Contracts check 通过；miniredis 覆盖 TTL、续期和断开清理 |
| Go MySQL Integration（本轮 R5） | PASS；identity / realtime / game runtime / room / history 指定包在 `mysteryverse_e2e` 执行 |

---

## 18. PLAY-012 双人独立搜证与 Realtime 路线

### 18.1 已验证能力

| 能力 | 状态 | 证据 |
| --- | --- | --- |
| Demo 双 SearchPoint | VERIFIED / TESTED | Demo Seed 包含 `船长室抽屉` 与 `码头记录柜`，各绑定一个私密线索 |
| 双人独立搜证 | VERIFIED / TESTED | 双 Browser Context 中 A 与 B 分别搜查不同 point，双方 discovered clue 均为 1 |
| Search 配额 | VERIFIED / TESTED | 两名玩家 Search 阶段配额均消耗为 0/1 |
| Search 自动推进 | VERIFIED / TESTED | B 搜查后所有玩家配额耗尽，Go Runtime 自动进入 vote |
| 非法行动保护 | VERIFIED / TESTED | Search 阶段非法 vote 被拒绝且 state_version 不变 |
| 结算 / History / Rematch | VERIFIED / TESTED | 双浏览器完整 lifecycle E2E 继续通过 |
| Realtime 协议 | CONTRACT FROZEN / GO COMMIT-OUTBOX + R4B-3/R4B-4 FANOUT + R4-WEB ROOM/GAME SYNC + R5 MULTI-INSTANCE + R6 PRESENCE + R7 GAME HTTP SNAPSHOT | ADR-002/004/005/006 Accepted；Redis adapter、snapshot primitive、viewer fanout、outbox 补偿、三流订阅快照、registry + Redis push bridge、Room Runtime 与 StartCoordinator direct room event fanout、RoomPage room/room_chat 与 GamePage game reducer、双实例/撤销/gap/权限补偿、room presence 和 R7 上限 200 条授权事件的 Game HTTP snapshot 已测试；真实单实例/双实例 room/game 重连 E2E 通过 |

### 18.2 实现边界

- Demo Seed 是幂等应用数据，不是 schema migration；新增固定 ID 后会拒绝旧版
  seed 计数，避免覆盖已有数据。既有旧库需清理 Demo 行后重播 Seed。
- Go Runtime 仍是唯一游戏状态权威来源；前端没有新增第二状态管理。
- Search phase 自动推进仍由 `allSearchQuotasExhausted` 判断，不使用前端推进。
- R4B-1/R4B-2/R4B-3/R4B-4 已实现 WS 三流订阅快照、授权 registry、Redis push
  bridge、Room Runtime 提交后 room/room_chat fanout，以及 Game Runtime 内
  StartCoordinator 直接写入 room 事件的提交后 fanout。RoomPage 已接
  room/room_chat 快照 + 增量，REST 仍是权威查询来源，WS open 停用轮询、
  closed/retrying 恢复轮询。
  GamePage 已接 `game.subscribe` 快照 + 增量，WS open 停用 projection/clues/
  votes 轮询，closed/retrying 恢复 REST；未新增 SSE 或第二套状态管理。
- Docker/Compose 与生产环境继续 `NOT VERIFIED`。

---

## 19. Realtime R2 Contracts Freeze

### 19.1 已冻结能力

| 能力 | 状态 | 证据 |
| --- | --- | --- |
| WebSocket Envelope / stream | FROZEN | `WebSocketStream`、`WebSocketEnvelope` 标记 accepted；跨端类型已生成 |
| Game Event / State Version | FROZEN | `GameEvent` accepted；`event_seq` 与 `state_version` 语义按 ADR-R1 |
| Pause / Resume 请求体 | FROZEN | 新增 `GameControlRequest` 与 fixture |
| 等待房聊天 | FROZEN | `MessageID`、`RoomMessage`、`RoomMessagePage`、Send/Response 标记 accepted |
| Registry 治理 | UPDATED | WebSocket / Game Event freeze 解除；definitions 148 |
| Contracts check | PASS | Go/Python/TS 通过；Python 11 passed，TS 28 passed |
| Go / Web 常规门禁 | PASS | Go build/vet/test PASS；Web lint/typecheck/test/build PASS；Python Ruff/Mypy PASS |

### 19.2 未实现边界

- GATE-WS 仍未通过。R4A 已提供 30 秒单次 ticket、`mvws.v1` Origin/子协议
  握手和 `game.subscribe -> game.snapshot`，但 Web snapshot reducer、
  连接注册表、心跳、背压、房间/聊天流和持续事件推送仍缺失。Redis 扇出
  adapter 和授权快照 primitive 已由 REALTIME-R3 实现；业务事务后 Redis
  viewer fanout 和 MySQL outbox 补偿已由 REALTIME-R3B 实现。
- `pause/resume` HTTP 控制命令、Timer Worker 和 `room_chat` 广播仍未实现。
- AI progress / AI stream 在 R2 时仅有字段生命周期；R8/R9 已提供授权映射与 Go Agent Run progress bridge，但仍无业务调用链。
- 完整游戏事件 payload 目录、Memory、运营后台和 PlayerContext 契约继续受
  Proposed ADR / DQ 门禁约束。

---

## 20. Realtime R3 Go Adapter

### 20.1 已实现能力

| 能力 | 状态 | 证据 |
| --- | --- | --- |
| Frozen Envelope 校验 | IMPLEMENTED / TESTED | `WebSocketEnvelope` ULID、stream、seq、schema、timestamp、game_id 规则 |
| Game Event 转换 | IMPLEMENTED / TESTED | Go `runtime.EventView` 转为 contracts envelope；不重新授权 |
| Redis Pub/Sub Adapter | IMPLEMENTED / TESTED | `RedisFanout` + `PublishChannel`；`mv:realtime:v1:<stream>:<stream_id>` |
| Authorized Game Snapshot | IMPLEMENTED / TESTED | `GameSnapshotProvider` 调用 Runtime `Projection + Events`，重试保持 seq/state_version 一致 |
| Redis Integration | UNIT-TESTED（miniredis） | Publish/Subscribe 收到完整 envelope；不是生产 Redis / 双实例验证 |

### 20.2 未实现边界

- Go 业务事务后已自动写入 outbox，并尝试授权 viewer fanout；Redis 失败由
  worker 补偿，不代表实时端到端完成。
- 仍没有 WS server、ticket/auth、订阅授权、背压或重连协议。
- Web 仍使用 REST Projection / 轮询；没有 snapshot/delta reducer。
- GATE-WS 不通过；不宣称 Exactly-once 或生产 Redis / 多实例验证。

---

## 21. Realtime R3B Go Runtime Outbox Fanout

### 21.1 已实现能力

| 能力 | 状态 | 证据 |
| --- | --- | --- |
| Transactional Outbox | IMPLEMENTED / TESTED | `persistDomainEvent` 同事务写入 `outbox_events`；Runtime integration 验证 Start 后 `published=4/pending=0/failed=0` |
| Commit-after Fanout | IMPLEMENTED / TESTED | Start、action、pause/resume、player exit、timer tick 在 DB commit 后尝试发布；Redis 失败不回滚业务 |
| Viewer-directed Routing | IMPLEMENTED / TESTED | `mv:realtime:v1:game:<game_id>:viewer:<viewer_user_id>`；miniredis 确认私有事件不进 shared game channel |
| Authorized Event Projection | IMPLEMENTED / TESTED | 补偿时按 active viewer 调用 Runtime `Events`，不发布共享原始事件 |
| Worker Compensation | IMPLEMENTED / TESTED | Worker 扫描 pending outbox；Redis 缺失保持 pending，payload 无效最多 5 次后 failed |

### 21.2 未实现边界

- 没有 WebSocket server、ticket/auth、订阅授权、慢消费者背压、连接心跳或
  browser reducer；浏览器不能直接订阅 Redis。
- 没有 room_chat fanout、pause/resume HTTP 控制命令或完整 Timer 驱动验收。
- 交付是 at-least-once，客户端必须用 `event_id` 去重并从 REST 快照/增量恢复；
  不宣称 exactly-once。
- 当前 Redis 验证仍为 miniredis / 本机可配置进程接入，不是生产 Redis、双实例
  或多实例竞态验证。


## 22. Realtime R4A WebSocket Ticket and Game Snapshot

### 22.1 实现结论

R4A 打通服务端“取 ticket -> 握手授权 -> game 快照”的最小链路：

- `POST /api/v1/realtime/tickets` 受 Session + CSRF 保护，限制每用户
  30 次/分钟，校验房间未关闭、active member、game 归属和 active player。
- Ticket TTL 30 秒；token 为 opaque random bearer token，Redis 只保存
  claims 和 token SHA-256 key，`GETDEL` 保证单次消费。
- WS 使用 `/ws/v1`、`mvws.v1` 和 `mvws.ticket.<token>` 子协议；校验 Origin、
  协议、room/game 绑定后发送 `server.ready`。
- 仅支持 `game.subscribe`；`game_id` 必须与 ticket 一致，服务端调用 Game
  Runtime `Projection + Events` 生成 viewer-scoped `game.snapshot`。
- 关闭码对齐 auth `4001`、ticket invalid/reuse `4002`、forbidden `4004`、
  protocol `4008`、policy `1008` 和 dependency/internal `1011`。

### 22.2 未实现边界

- 没有 `room.subscribe`、`room_chat` 广播、持续事件推送、心跳、连接注册表
  或慢消费者背压；浏览器 reducer 和 Web 切换未实现。
- 没有 REST fallback 与 WS 的重连、乱序、状态落后 E2E。
- GATE-WS 不通过；不宣称 Exactly-once。真实 Redis / MySQL / 多实例 WS
  部署为 `NOT VERIFIED`。


## 23. Realtime R4 Web Room Sync

### 23.1 已实现能力

| 能力 | 状态 | 证据 |
| --- | --- | --- |
| Ticket client | IMPLEMENTED / TESTED | `POST /realtime/tickets` 使用 Session + CSRF，注入测试无真实网络 |
| Room / room_chat subscriptions | IMPLEMENTED / TESTED | `server.ready` 后发送两订阅并解析权威快照 |
| Sequence handling | IMPLEMENTED / TESTED | bounded `event_id` 去重、连续 seq、duplicate / stale / gap 状态 |
| Reconnect | IMPLEMENTED / TESTED | gap / close / ticket 失败指数退避，1s 起步、15s 封顶，dispose 停止 |
| React Query bridge | IMPLEMENTED / TESTED | RoomPage 快照直接写缓存，增量触发 REST invalidation；WS open 停用轮询，closed/retrying 恢复 |
| Room integration | IMPLEMENTED / VERIFIED | 真实 MySQL + Redis 7.2.7 + Go API/Runtime + Vite；Playwright 验证 B 加入、A WS-only 更新、socket 断开重连和 B Ready 推送 |

### 23.2 未实现边界

- GamePage `game.subscribe` 快照 + 增量已实现；R5 多实例、Session 撤销、
  人为 seq gap 和完整权限补偿已在本地验证。
- 真实 Redis / Go API / Vite / Playwright 加入与断线重连已 VERIFIED；乱序
  补偿、多实例和完整权限补偿 E2E 已 VERIFIED（本地双 Runtime）。
- `heartbeat.ping` 与显式 `resync.request` 已在服务端和客户端打通；
  StartCoordinator direct room event fanout 已由 R4B-4 完成；Session 撤销
  广播已实现并验证。
- REST 仍保持权威投影；浏览器不信任 Redis 频道名，不宣称 exactly-once。

---

## 28. Realtime R4 GamePage Integration

### 28.1 已实现能力

| 能力 | 状态 | 证据 |
| --- | --- | --- |
| Game subscription client | IMPLEMENTED / TESTED | `GameRealtimeSocket` 携带 `mvws.v1` + ticket 子协议，`server.ready` 后发送 `game.subscribe` |
| Game snapshot / delta bridge | IMPLEMENTED / TESTED | `GameRealtimeSync` 校验 `stream_id == game_id` 与 snapshot `game_id`，`EventSequencer` 按 `event_id` 去重并检测 seq gap |
| React Query integration | IMPLEMENTED / TESTED | `useGameRealtime` 快照直接写入 `["game", game_id]`；event / resync 只触发 REST invalidation |
| GamePage fallback | IMPLEMENTED / TESTED | WS open 停用 projection / clues / votes 轮询；closed / retrying 恢复 REST 轮询 |
| Private event ACL | IMPLEMENTED / TESTED | `game.clue_found` 为 player scope，只发送给行动者；另一玩家通过 REST invalidation / refresh 补偿 |
| Playwright integration | IMPLEMENTED / VERIFIED | 真实 MySQL + Redis + Go API/Runtime + Vite；双浏览器独立搜证、B 刷新后搜证、A 关闭 WS 重连和 Search 自动推进通过 |

### 28.2 未实现边界

- 显式 `heartbeat.ping` 已由 GamePage 每 20 秒发送并由服务端返回
  `heartbeat.pong`；显式 `resync.request` 已接入 Room/Game 同步，服务端返回
  授权快照，客户端重置 cursor 后替换投影；R5 已用真实浏览器注入 seq gap。
- 多实例 Realtime、Session 撤销广播、完整权限补偿矩阵和人为 seq gap
  场景已在本地双 Runtime / 双 Browser Context 验证；生产部署仍
  `NOT VERIFIED`。
- REST / Go Runtime 仍是权威状态源；WS 只是缓存加速和增量通知，客户端不信任
  Redis 频道名，不宣称 exactly-once；GATE-WS 不通过。

---

## 32. Realtime R6 Room Presence

### 32.1 已实现能力

| 能力 | 状态 | 证据 |
| --- | --- | --- |
| Redis room presence | IMPLEMENTED / TESTED | `mv:room:presence:<room_id>` ZSET，member score 为绝对到期时间；90s TTL，key TTL 24h |
| Subscribe / heartbeat / disconnect lifecycle | IMPLEMENTED / TESTED | room.subscribe Join、heartbeat.ping 续期、连接关闭 Leave；Join/Leave 为 best-effort |
| Room snapshot online list | IMPLEMENTED / TESTED | room.snapshot 可选 `online_user_ids`；caller 始终包含并按字典序排序 |
| Failure degradation | IMPLEMENTED / TESTED | Redis 失败省略 online 字段且快照成功；disabled presence 直接跳过 |

### 32.2 边界

- Redis presence 是可重建索引，不是权限或业务状态来源；MySQL 与 Go Runtime
  仍是唯一权威。快照 online 字段只用于展示，不能用于服务端授权判断。
- 同一用户多个连接时，任一连接关闭会移除 user 级 presence member，在线状态
  可能短暂低估；TTL 和下一次 heartbeat 仍能恢复，不影响授权投影。
- 本轮不新增 WS 事件类型、数据库迁移、DQ 或 ADR 语义；未宣称 exactly-once，
  GATE-WS 仍不通过。生产 Redis / 多实例与长时稳定性仍 `NOT VERIFIED`。

---

## 33. Realtime P1-GO-009 Room Chat Soft Delete

### 33.1 已实现能力

| 能力 | 状态 | 证据 |
| --- | --- | --- |
| 作者软删除 REST | IMPLEMENTED / TESTED | `POST /api/v1/rooms/{room_id}/messages/{chat_seq}/delete`；成员权限、作者-only、`MESSAGE_NOT_FOUND` 集成测试通过 |
| 审计保留与投影 | IMPLEMENTED / TESTED | MySQL 原始内容保留，`deleted_at` + `moderation_status=redacted`；历史投影 `text=""` |
| 幂等行为 | IMPLEMENTED / TESTED | 同一 Idempotency-Key 返回同一 redacted 投影；`chat_seq`、room/game state version 不变化 |
| 独立 room_chat 广播 | IMPLEMENTED / VERIFIED | 真实 MySQL + Redis 8.12.2 + Go API/Runtime + Vite；双浏览器 B 发送、A 通过 WS 接收 `#1` 通过 |

### 33.2 边界

- MySQL 仍是唯一权威；Redis / WS 仍是提交后的 best-effort at-least-once 补偿
  通道，不宣称 exactly-once。
- 当前没有新增 `room.message_deleted` 实时事件；其他成员删除后的补偿依赖既有
  REST / 快照刷新，不新增第二状态管理。
- 本轮未修改 Contracts Schema、数据库迁移、DQ 或 ADR 语义。
- GATE-WS 仍未通过；生产 Redis / 多实例和长时稳定性仍 `NOT VERIFIED`。

---

## 34. Realtime R8 AI Progress / Stream

### 34.1 已实现能力

| 能力 | 状态 | 证据 |
| --- | --- | --- |
| Contracts / fixtures | IMPLEMENTED / TESTED | `AIProgressEventPayload`、`AIStreamChunkPayload`、两个 WS envelope fixture 与三端生成类型；contracts check PASS |
| Authorized tickets | IMPLEMENTED / TESTED | ticket 可绑定 `ai_job_id` 或 `game_id + ai_run_id`，签发时调用 `AIStreamAuthorizer`；Go 测试覆盖授权与拒绝 |
| Viewer-scoped fanout | IMPLEMENTED / TESTED | Redis publisher 按 user + job/run/game 定向推送；registry 校验 viewer、job/run 和 game 绑定 |
| WS subscription / snapshot | IMPLEMENTED / TESTED | `ai_progress.subscribe`、`ai_stream.subscribe` 返回 ephemeral snapshot；Go 测试验证推送和其他 viewer 隔离 |
| Web AI reducer | IMPLEMENTED / TESTED | `AIStreamReducer` 按 `event_id` 去重、按 `chunk_index` 缓冲乱序、标记 done，不触发权威 game resync；Vitest PASS |
| Game sync integration | IMPLEMENTED / TESTED | `GameRealtimeSync` 可携带 `ai_run_id` 并转发 AI chunk；Web typecheck/Vitest/build PASS |

### 34.2 边界

- AI payload 是非权威临时展示；不进入 `game_events`，不修改 Game Runtime 状态，
  断线不保证重放，不宣称 exactly-once。
- Ticket 授权接口是本地测试 boundary；R9 bridge 已可映射 Agent Run lifecycle，但
  真实业务 handler / Generation Job 尚未接入，生产 Redis、多实例、负载和长跑仍
  `NOT VERIFIED`。
- AI payload 不包含 Prompt、raw provider output、密钥或未授权 D2-D4 内容。
- GATE-WS 仍未通过；本节只代表 GATE-WS 第 13 项的本地候选实现。
---

## 35. Realtime R9 AI Agent Run Progress Bridge

### 35.1 已实现能力

| 能力 | 状态 | 证据 |
| --- | --- | --- |
| Agent Run lifecycle bridge | IMPLEMENTED / TESTED | `backend/internal/ai/progress/bridge.go` 包装 Runner 并发布 `queued -> running -> terminal`；Go 单测 PASS |
| Status mapping | IMPLEMENTED / TESTED | succeeded -> completed、cancelled -> cancelled、failed/timeout/transport/validation -> failed；cancelled transport -> cancelled |
| Best-effort fanout | IMPLEMENTED / TESTED | publisher 失败通过 handler 观测，成功 Agent Run 响应不被失败进度破坏 |
| Authorization boundary | IMPLEMENTED / TESTED | job/viewer 必须为 ULID，viewer allowlist 必须非空且无重复；非法输入不执行 Runner |
| Production compatibility | IMPLEMENTED | 编译期确认 `ai.Client` 与 `realtime.RedisFanout` 满足 bridge 接口 |

### 35.2 边界

- progress 仍是 viewer 定向、非权威临时展示，不进入 `game_events`，断线不保证
  重放，不宣称 exactly-once。
- 本轮没有新增业务 endpoint；AI DM / NPC / Script Generation / Generation Job
  还没有实际调用 bridge，也没有 AI Playwright E2E。
- 不发布 prompt、raw provider output、structured output、密钥或未授权 D2-D4
  内容；token streaming 继续保持延迟。
- 生产 Redis、多实例、负载、长跑、观测和真实业务调用链仍 `NOT VERIFIED`；
  GATE-WS / GATE-AI 均未通过。

---

## 36. Realtime R10 Minimal Authorized Agent Run Chain

### 36.1 已实现能力

| 能力 | 状态 | 证据 |
| --- | --- | --- |
| AI Agent Run endpoint | IMPLEMENTED / TESTED | `POST /api/v1/games/{game_id}/ai/agent-runs` 需要会话 + CSRF + Idempotency-Key；单测 PASS |
| Game access authorization | IMPLEMENTED / TESTED | 复用 game runtime Projection；非玩家 / 非活跃游戏被拒绝 |
| Requester-only viewer allowlist | IMPLEMENTED / TESTED | progress 只发布给发起人；ticket 授权仅允许 requester |
| Progress bridge integration | IMPLEMENTED / TESTED | 通过 R9 bridge 发布 queued / running / terminal 进度 |
| Ticket authorization | IMPLEMENTED / TESTED | `AuthorizeAIJob` / `AuthorizeAIStream` 验证 room / game / requester 匹配 |
| Feature gate | IMPLEMENTED | 仅在 `MV_AI_SERVICE_URL` + `MV_AI_SERVICE_TOKEN` 和 Redis 同时可用时启用 |

### 36.2 边界

- Run / Job 归属是进程内非持久状态；restart 后实时 ticket 授权将失效。
- 不实现 AI DM / NPC / Script Generation / Generation Job 业务流程。
- 不发布 prompt、raw provider output、structured output、密钥或未授权 D2-D4
  内容。
- AI Run 持久化（`mv_ai.agent_runs`）、多实例归属共享、OpenAPI 契约更新、
  Playwright AI E2E 仍 `NOT IMPLEMENTED`。
- GATE-WS / GATE-AI 继续 `NOT PASSED`；生产部署仍 `NOT VERIFIED`。

---

## 37. Realtime R11 Agent Run Ownership Persistence

### 37.1 已实现能力

| 能力 | 状态 | 证据 |
| --- | --- | --- |
| Ownership 持久化 | IMPLEMENTED / TESTED | `go_ai_run_owners` 新表；`StartAgentRun` 插入 ownership 并在 terminal 后更新 status |
| 启动时恢复 | IMPLEMENTED / TESTED | `LoadActiveRuns` 恢复 `queued|running` 归属到进程缓存；单测 PASS |
| 跨进程授权回退 | IMPLEMENTED / TESTED | `AuthorizeAIJob/Stream` 缓存 miss 时查 MySQL；单测 PASS |
| 终端状态写回 | IMPLEMENTED / TESTED | succeeded/failed 状态在 bridge 完成后写回；单测 PASS |
| SQLC 代码生成 | IMPLEMENTED | `ai_runs.sql` 查询 + `sqlc generate` + Repository 方法 |

### 37.2 边界

- 迁移 00011 尚未在真实 MySQL 上执行（无 Docker 环境）；本地测试使用 fake store。
- 不实现 AI Run 幂等键冲突检测；同一 Idempotency-Key 可能创建多个 ownership。
- 不实现 ownership 清理；succeeded/failed 记录永久保留。
- GATE-WS / GATE-AI 继续 `NOT PASSED`。
