import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowRight,
  BookOpenCheck,
  Eye,
  LogOut,
  Pause,
  Play,
  RefreshCw,
  Search,
  ShieldCheck,
  Vote,
} from "lucide-react";
import { useRef, useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";

import {
  advancePhase,
  completeReading,
  getClues,
  getGameSnapshot,
  getGameResult,
  getMyRole,
  getSearchPoints,
  getVotes,
  leaveGame,
  pauseGame,
  requestRematch,
  resumeGame,
  searchClue,
  submitVote,
  type ActionResult,
} from "../../features/game/api";
import { useGameRealtime, type RealtimeStatus } from "../../realtime";
import { toAppError } from "../../lib/errors";
import { createUlid } from "../../lib/ulid";

export function GamePage(): React.JSX.Element {
  const { gameId = "" } = useParams();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [selectedTarget, setSelectedTarget] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);
  const [confirmLeave, setConfirmLeave] = useState(false);
  const [rematchError, setRematchError] = useState<string | null>(null);
  // 同一次进入结算页期间复用幂等键：网络重试/重复点击不会创建第二个房间。
  const rematchIdempotencyKeyRef = useRef(createUlid());
  const realtimeStatusRef = useRef<RealtimeStatus>("idle");

  const projection = useQuery({
    queryKey: ["game", gameId, "projection"],
    queryFn: async () => (await getGameSnapshot(gameId)).projection,
    enabled: gameId.length > 0,
    retry: false,
    refetchInterval: () => (realtimeStatusRef.current === "open" ? false : 2_500),
  });
  useGameRealtime({
    gameID: gameId,
    roomID: projection.data?.room_id,
    enabled: gameId.length > 0 && projection.isSuccess,
    statusRef: realtimeStatusRef,
  });
  const role = useQuery({
    queryKey: ["game", gameId, "role"],
    queryFn: () => getMyRole(gameId),
    enabled: projection.isSuccess,
    staleTime: Number.POSITIVE_INFINITY,
  });
  const clues = useQuery({
    queryKey: ["game", gameId, "clues"],
    queryFn: () => getClues(gameId),
    enabled: projection.isSuccess,
    refetchInterval: () => (realtimeStatusRef.current === "open" ? false : 5_000),
  });
  const searchPoints = useQuery({
    queryKey: ["game", gameId, "search-points"],
    queryFn: () => getSearchPoints(gameId),
    enabled: projection.data?.phase.type === "search",
    retry: false,
  });
  const votes = useQuery({
    queryKey: ["game", gameId, "votes", projection.data?.phase.key],
    queryFn: () => getVotes(gameId),
    enabled: projection.data?.phase.type === "vote",
    refetchInterval: () => (realtimeStatusRef.current === "open" ? false : 2_000),
  });
  const result = useQuery({
    queryKey: ["game", gameId, "result"],
    queryFn: () => getGameResult(gameId),
    enabled: projection.data?.status === "completed" || projection.data?.status === "aborted",
    retry: false,
  });

  async function refreshGame(): Promise<void> {
    await queryClient.invalidateQueries({ queryKey: ["game", gameId] });
  }

  function onActionSuccess(resultValue: ActionResult): void {
    setSelectedTarget(null);
    setActionError(
      resultValue.result_code === "STATE_VERSION_CONFLICT"
        ? "游戏状态已变化，请等待最新投影后重试。"
        : null,
    );
    void refreshGame();
  }

  function onActionError(error: unknown): void {
    setActionError(toAppError(error).message);
    void refreshGame();
  }

  const readingMutation = useMutation({
    mutationFn: () => completeReading(gameId, projection.data?.state_version ?? 0),
    onSuccess: onActionSuccess,
    onError: onActionError,
  });
  const advanceMutation = useMutation({
    mutationFn: () => advancePhase(gameId, projection.data?.state_version ?? 0),
    onSuccess: onActionSuccess,
    onError: onActionError,
  });
  const searchMutation = useMutation({
    mutationFn: (searchPointID: string) =>
      searchClue(gameId, {
        search_point_id: searchPointID,
        expected_version: projection.data?.state_version ?? 0,
        client_request_id: createUlid(),
      }),
    onSuccess: onActionSuccess,
    onError: onActionError,
  });
  const voteMutation = useMutation({
    mutationFn: (abstain: boolean) => {
      if (!projection.data) {
        throw new Error("Game projection is unavailable.");
      }
      return submitVote(gameId, {
        target_player_id: abstain ? "" : (selectedTarget ?? ""),
        abstain,
        expected_version: projection.data.state_version,
        client_request_id: createUlid(),
        round_key: projection.data.phase.key,
      });
    },
    onSuccess: onActionSuccess,
    onError: onActionError,
  });
  const pauseMutation = useMutation({
    mutationFn: () => pauseGame(gameId, projection.data?.state_version ?? 0),
    onSuccess: onActionSuccess,
    onError: onActionError,
  });
  const resumeMutation = useMutation({
    mutationFn: () => resumeGame(gameId, projection.data?.state_version ?? 0),
    onSuccess: onActionSuccess,
    onError: onActionError,
  });
  const leaveMutation = useMutation({
    mutationFn: () => leaveGame(gameId),
    onSuccess: () => {
      queryClient.removeQueries({ queryKey: ["game", gameId] });
      void navigate("/", { replace: true });
    },
    onError: (error) => {
      setConfirmLeave(false);
      setActionError(toAppError(error).message);
      void refreshGame();
    },
  });
  const rematchMutation = useMutation({
    mutationFn: () => requestRematch(gameId, { idempotencyKey: rematchIdempotencyKeyRef.current }),
    onMutate: () => setRematchError(null),
    onSuccess: (rematch) => {
      void navigate(`/rooms/${rematch.room.id}`, { replace: true });
    },
    onError: (error) => setRematchError(toAppError(error).message),
  });

  if (!gameId) {
    return <GameMessage title="游戏 ID 缺失" detail="返回大厅并重新进入已经开始的房间。" />;
  }
  if (projection.isPending) {
    return <GameMessage title="正在加载案件" detail="读取玩家投影、角色权限和当前阶段。" />;
  }
  if (projection.isError) {
    return <GameMessage title="无法进入游戏" detail={toAppError(projection.error).message} />;
  }

  const game = projection.data;
  const isHost = game.viewer_capabilities.includes("pause_game");
  const canCompleteReading = game.available_actions.includes("reading_complete");
  const canAdvancePhase = game.available_actions.includes("advance_phase");
  const alivePlayers = game.players.filter((player) => player.status === "active");

  return (
    <main className="mx-auto max-w-7xl px-4 py-8 sm:px-6">
      <section className="grid gap-6 border-b border-border-subtle pb-8 lg:grid-cols-[minmax(0,1fr)_360px] lg:items-end">
        <div>
          <div className="flex flex-wrap items-center gap-2 font-mono text-caption">
            <span className="text-action">GAME / {game.status.toUpperCase()}</span>
            <span className="text-content-muted">/</span>
            <span className="text-content-secondary">VERSION {game.state_version}</span>
          </div>
          <h1 className="mt-3 font-narrative text-[clamp(2rem,4vw,3.5rem)] leading-tight">
            {game.phase.title}
          </h1>
          <p className="mt-3 text-ui text-content-secondary">
            {game.phase.type.toUpperCase()} / {game.phase.paused ? "PAUSED" : "LIVE"} /{" "}
            {alivePlayers.length} ACTIVE PLAYERS
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          {isHost && game.status === "running" ? (
            <button
              className="inline-flex min-h-10 items-center gap-2 rounded-control border border-border-subtle px-3 text-ui text-content-secondary hover:border-state-warning hover:text-state-warning"
              disabled={pauseMutation.isPending}
              onClick={() => pauseMutation.mutate()}
              type="button"
            >
              <Pause aria-hidden="true" className="size-4" />
              暂停
            </button>
          ) : null}
          {isHost && game.status === "paused" ? (
            <button
              className="inline-flex min-h-10 items-center gap-2 rounded-control border border-border-subtle px-3 text-ui text-content-secondary hover:border-state-success hover:text-state-success"
              disabled={resumeMutation.isPending}
              onClick={() => resumeMutation.mutate()}
              type="button"
            >
              <Play aria-hidden="true" className="size-4" />
              恢复
            </button>
          ) : null}
          <button
            className="inline-flex min-h-10 items-center gap-2 rounded-control border border-border-subtle px-3 text-ui text-content-secondary hover:border-border-strong hover:text-content-primary"
            onClick={() => void refreshGame()}
            type="button"
          >
            刷新投影
          </button>
          {game.status === "running" || game.status === "paused" ? (
            <button
              className="inline-flex min-h-10 items-center gap-2 rounded-control border border-border-subtle px-3 text-ui text-content-secondary hover:border-state-danger hover:text-state-danger"
              disabled={leaveMutation.isPending}
              onClick={() => setConfirmLeave(true)}
              type="button"
            >
              <LogOut aria-hidden="true" className="size-4" />
              放弃本局
            </button>
          ) : null}
        </div>
      </section>

      {actionError ? (
        <p
          className="mt-6 border-l-2 border-state-danger pl-3 text-ui text-state-danger"
          role="alert"
        >
          {actionError}
        </p>
      ) : null}

      <div className="mt-8 grid gap-6 xl:grid-cols-[minmax(0,1fr)_340px]">
        <div className="grid gap-6">
          <section className="border border-border-subtle bg-surface p-5 sm:p-6">
            <div className="flex items-center gap-2">
              <ShieldCheck aria-hidden="true" className="size-4 text-action" />
              <p className="font-mono text-caption text-content-muted">PRIVATE ROLE FILE</p>
            </div>
            {role.isPending ? (
              <p className="mt-5 text-ui text-content-muted">正在解密角色信息…</p>
            ) : null}
            {role.isError ? (
              <p className="mt-5 text-ui text-state-danger">{toAppError(role.error).message}</p>
            ) : null}
            {role.data ? (
              <div className="mt-4 grid gap-5 lg:grid-cols-[220px_minmax(0,1fr)]">
                <div>
                  <h2 className="font-narrative text-h2">{role.data.display_name}</h2>
                  <p className="mt-2 font-mono text-caption text-content-muted">
                    {role.data.faction.toUpperCase()} / {role.data.team || "NO TEAM"}
                  </p>
                  <p className="mt-4 text-ui leading-6 text-content-secondary">
                    {role.data.public_profile}
                  </p>
                  <p className="mt-4 border-t border-border-subtle pt-3 font-mono text-micro text-content-muted">
                    SEARCH QUOTA {role.data.search_quota.remaining}/
                    {role.data.search_quota.used + role.data.search_quota.remaining}
                  </p>
                </div>
                <div className="border-l border-border-subtle pl-5">
                  <p className="font-ui text-ui font-semibold">私密剧本</p>
                  <p className="mt-3 whitespace-pre-wrap text-ui leading-7 text-content-secondary">
                    {role.data.private_script || "当前剧本未提供独立私密正文。"}
                  </p>
                  {role.data.goals.length > 0 ? (
                    <>
                      <p className="mt-5 font-ui text-ui font-semibold">行动目标</p>
                      <ul className="mt-2 grid gap-2 text-ui text-content-secondary">
                        {role.data.goals.map((goal) => (
                          <li className="border-l-2 border-border-strong pl-3" key={goal}>
                            {goal}
                          </li>
                        ))}
                      </ul>
                    </>
                  ) : null}
                </div>
              </div>
            ) : null}
          </section>

          <section className="border border-border-subtle bg-surface p-5 sm:p-6">
            <div className="flex items-center gap-2">
              <BookOpenCheck aria-hidden="true" className="size-4 text-action" />
              <p className="font-mono text-caption text-content-muted">CURRENT ACTION</p>
            </div>

            {canCompleteReading ? (
              <div className="mt-5">
                <h2 className="font-narrative text-h3">阅读你的身份与剧本</h2>
                <p className="mt-2 text-ui leading-6 text-content-secondary">
                  所有玩家完成阅读后会自动进入开场阶段。
                </p>
                <button
                  className="mt-5 inline-flex min-h-11 items-center gap-2 rounded-control bg-action px-4 text-ui font-semibold text-action-ink disabled:opacity-50"
                  disabled={readingMutation.isPending}
                  onClick={() => readingMutation.mutate()}
                  type="button"
                >
                  完成阅读
                  <ArrowRight aria-hidden="true" className="size-4" />
                </button>
              </div>
            ) : null}

            {canAdvancePhase ? (
              <div className="mt-5">
                <h2 className="font-narrative text-h3">房主控制阶段</h2>
                <p className="mt-2 text-ui leading-6 text-content-secondary">
                  当前阶段允许房主确认推进。行动仍由 Go 规则引擎校验。
                </p>
                <button
                  className="mt-5 inline-flex min-h-11 items-center gap-2 rounded-control border border-border-strong px-4 text-ui font-semibold hover:border-action hover:text-action disabled:opacity-50"
                  disabled={advanceMutation.isPending}
                  onClick={() => advanceMutation.mutate()}
                  type="button"
                >
                  进入下一阶段
                  <ArrowRight aria-hidden="true" className="size-4" />
                </button>
              </div>
            ) : null}

            {game.phase.type === "search" ? (
              <div className="mt-6 border-t border-border-subtle pt-5">
                <div className="flex items-center gap-2">
                  <Search aria-hidden="true" className="size-4 text-action" />
                  <h2 className="font-narrative text-h3">搜证点</h2>
                </div>
                <p className="mt-2 text-ui text-content-secondary">
                  本阶段剩余搜证次数：{searchPoints.data?.viewer_remaining_searches ?? 0}
                </p>
                {searchPoints.isError ? (
                  <p className="mt-3 text-ui text-state-danger">
                    {toAppError(searchPoints.error).message}
                  </p>
                ) : null}
                <div className="mt-4 grid gap-px overflow-hidden border border-border-subtle bg-border-subtle sm:grid-cols-2">
                  {searchPoints.data?.search_points.map((point) => (
                    <article className="bg-canvas p-4" key={point.point_id}>
                      <div className="flex items-start justify-between gap-3">
                        <h3 className="font-ui text-ui font-semibold">{point.name}</h3>
                        <span className="font-mono text-micro text-content-muted">
                          {point.state.toUpperCase()}
                        </span>
                      </div>
                      <p className="mt-2 text-ui leading-6 text-content-secondary">
                        {point.description}
                      </p>
                      <button
                        className="mt-4 inline-flex min-h-10 items-center gap-2 rounded-control border border-border-strong px-3 text-ui font-semibold hover:border-action hover:text-action disabled:opacity-40"
                        disabled={!point.can_search || searchMutation.isPending}
                        onClick={() => searchMutation.mutate(point.point_id)}
                        type="button"
                      >
                        <Eye aria-hidden="true" className="size-4" />
                        搜查
                      </button>
                    </article>
                  ))}
                </div>
              </div>
            ) : null}

            {game.phase.type === "vote" ? (
              <div className="mt-6 border-t border-border-subtle pt-5">
                <div className="flex items-center gap-2">
                  <Vote aria-hidden="true" className="size-4 text-action" />
                  <h2 className="font-narrative text-h3">最终投票</h2>
                </div>
                <p className="mt-2 text-ui text-content-secondary">
                  已提交 {votes.data?.submitted_count ?? 0}/{votes.data?.required_count ?? 0}。
                  投票公开策略由剧本规则决定。
                </p>
                <div className="mt-4 grid gap-2">
                  {game.players
                    .filter((player) => player.player_id !== game.viewer.player_id)
                    .map((player) => (
                      <button
                        aria-pressed={selectedTarget === player.player_id}
                        className={`flex min-h-11 items-center justify-between border px-3 text-left text-ui ${
                          selectedTarget === player.player_id
                            ? "border-action text-action"
                            : "border-border-subtle text-content-secondary hover:border-border-strong"
                        }`}
                        key={player.player_id}
                        onClick={() => setSelectedTarget(player.player_id)}
                        type="button"
                      >
                        <span>
                          {player.seat_no}. {player.display_name}
                        </span>
                        <span className="font-mono text-micro">{player.status.toUpperCase()}</span>
                      </button>
                    ))}
                </div>
                <div className="mt-4 flex flex-wrap gap-2">
                  <button
                    className="inline-flex min-h-11 items-center gap-2 rounded-control bg-action px-4 text-ui font-semibold text-action-ink disabled:opacity-50"
                    disabled={!selectedTarget || voteMutation.isPending}
                    onClick={() => voteMutation.mutate(false)}
                    type="button"
                  >
                    提交指控
                  </button>
                  <button
                    className="inline-flex min-h-11 items-center gap-2 rounded-control border border-border-strong px-4 text-ui font-semibold disabled:opacity-50"
                    disabled={voteMutation.isPending}
                    onClick={() => voteMutation.mutate(true)}
                    type="button"
                  >
                    弃权
                  </button>
                </div>
              </div>
            ) : null}

            {!canCompleteReading &&
            !canAdvancePhase &&
            game.phase.type !== "search" &&
            game.phase.type !== "vote" ? (
              <p className="mt-5 text-ui leading-6 text-content-secondary">
                当前阶段等待房主推进或系统计时器完成。页面会自动刷新投影。
              </p>
            ) : null}
          </section>

          {game.status === "completed" || game.status === "aborted" ? (
            <section className="border border-border-subtle bg-surface p-5 sm:p-6">
              <p className="font-mono text-caption text-action">
                {game.status === "aborted" ? "CASE ABORTED" : "CASE CLOSED"}
              </p>
              <h2 className="mt-3 font-narrative text-h2">
                {game.status === "aborted" ? "本局异常结束" : "游戏结算"}
              </h2>
              {result.isPending ? (
                <p className="mt-3 text-ui text-content-muted">正在读取结果…</p>
              ) : null}
              {result.isError ? (
                <p className="mt-3 text-ui text-state-danger">{toAppError(result.error).message}</p>
              ) : null}
              {result.data ? (
                <div className="mt-5 grid gap-5">
                  <div className="grid gap-4 sm:grid-cols-3">
                    <ResultMetric label="RESULT" value={result.data.result_code} />
                    <ResultMetric label="WINNER" value={result.data.winner_team} />
                    <ResultMetric label="AI REVIEW" value={result.data.ai_review_status} />
                  </div>
                  <div className="overflow-hidden border border-border-subtle">
                    {result.data.revealed_roles.map((revealed) => (
                      <div
                        className="flex items-center justify-between gap-4 border-b border-border-subtle px-4 py-3 last:border-b-0"
                        key={revealed.player_id}
                      >
                        <span className="font-ui text-ui">{revealed.role_name}</span>
                        <span className="font-mono text-micro text-content-muted">
                          {revealed.faction_key.toUpperCase()}
                        </span>
                      </div>
                    ))}
                  </div>
                </div>
              ) : null}
              <div className="mt-6 flex flex-wrap gap-3">
                <button
                  className="inline-flex min-h-11 items-center gap-2 rounded-control bg-action px-4 text-ui font-semibold text-action-ink disabled:opacity-50"
                  disabled={rematchMutation.isPending}
                  onClick={() => rematchMutation.mutate()}
                  type="button"
                >
                  <RefreshCw
                    aria-hidden="true"
                    className={`size-4 ${rematchMutation.isPending ? "animate-spin" : ""}`}
                  />
                  {rematchMutation.isPending ? "正在创建新房间…" : "再开同剧本"}
                </button>
                <Link
                  className="inline-flex min-h-11 items-center gap-2 rounded-control border border-border-strong px-4 text-ui font-semibold hover:border-action hover:text-action"
                  to="/"
                >
                  返回大厅
                  <ArrowRight aria-hidden="true" className="size-4" />
                </Link>
              </div>
              {rematchError ? (
                <p
                  className="mt-4 border-l-2 border-state-danger pl-3 text-ui text-state-danger"
                  role="alert"
                >
                  {rematchError}
                </p>
              ) : null}
            </section>
          ) : null}
        </div>

        <aside className="grid content-start gap-6">
          <section className="border border-border-subtle bg-surface p-4">
            <p className="font-mono text-caption text-content-muted">PLAYERS</p>
            <div className="mt-4 grid gap-3">
              {game.players.map((player) => (
                <div className="flex items-center justify-between gap-3" key={player.player_id}>
                  <div>
                    <p className="font-ui text-ui">{player.display_name}</p>
                    <p className="font-mono text-micro text-content-muted">
                      SEAT {player.seat_no} / {player.status.toUpperCase()}
                    </p>
                  </div>
                  {player.player_id === game.viewer.player_id ? (
                    <span className="font-mono text-micro text-action">YOU</span>
                  ) : player.reading_complete ? (
                    <span className="font-mono text-micro text-content-muted">READ</span>
                  ) : null}
                </div>
              ))}
            </div>
          </section>

          <section className="border border-border-subtle bg-surface p-4">
            <div className="flex items-center justify-between gap-3">
              <p className="font-mono text-caption text-content-muted">DISCOVERED CLUES</p>
              <span className="font-mono text-micro text-content-muted">
                {clues.data?.items.length ?? 0}
              </span>
            </div>
            {clues.isPending ? <p className="mt-4 text-ui text-content-muted">读取线索…</p> : null}
            {clues.data?.items.length === 0 ? (
              <p className="mt-4 text-ui leading-6 text-content-muted">
                尚未发现你有权查看的线索。
              </p>
            ) : null}
            <div className="mt-4 grid gap-4">
              {clues.data?.items.map((clue) => (
                <article className="border-t border-border-subtle pt-4" key={clue.clue_id}>
                  <p className="font-ui text-ui font-semibold">{clue.title}</p>
                  <p className="mt-2 whitespace-pre-wrap text-ui leading-6 text-content-secondary">
                    {clue.body}
                  </p>
                  <p className="mt-2 font-mono text-micro text-content-muted">
                    {clue.visibility.toUpperCase()}
                  </p>
                </article>
              ))}
            </div>
          </section>
        </aside>
      </div>

      {confirmLeave ? (
        <div
          aria-labelledby="leave-game-title"
          aria-modal="true"
          className="fixed inset-0 z-40 grid place-items-center bg-canvas/80 px-4 backdrop-blur-sm"
          role="dialog"
        >
          <section className="w-full max-w-md border border-border-strong bg-surface p-6 shadow-2xl">
            <p className="font-mono text-caption text-state-danger">GAME / ABANDON</p>
            <h2 className="mt-3 font-narrative text-h3" id="leave-game-title">
              放弃本局？
            </h2>
            <p className="mt-3 text-ui leading-6 text-content-secondary">
              你的游戏席位会标记为离开，不能再作为本局玩家行动。其他玩家仍可继续，
              已产生的投票与线索不会回滚。
            </p>
            {isHost ? (
              <p className="mt-3 border-l-2 border-state-warning pl-3 text-ui text-state-warning">
                你当前是房主。离开后房主权限会自动转交给最早加入的有效玩家。
              </p>
            ) : null}
            <div className="mt-6 flex justify-end gap-3">
              <button
                className="min-h-10 rounded-control border border-border-subtle px-4 text-ui text-content-secondary"
                disabled={leaveMutation.isPending}
                onClick={() => setConfirmLeave(false)}
                type="button"
              >
                取消
              </button>
              <button
                className="min-h-10 rounded-control bg-state-danger px-4 text-ui font-semibold text-white disabled:opacity-50"
                disabled={leaveMutation.isPending}
                onClick={() => leaveMutation.mutate()}
                type="button"
              >
                {leaveMutation.isPending ? "正在离开…" : "确认放弃"}
              </button>
            </div>
          </section>
        </div>
      ) : null}
    </main>
  );
}

function GameMessage({ title, detail }: { title: string; detail: string }): React.JSX.Element {
  return (
    <main className="grid min-h-[calc(100vh-4rem)] place-items-center px-6">
      <section className="w-full max-w-lg border-l-2 border-border-strong pl-5">
        <p className="font-mono text-caption text-content-muted">GAME / STATE</p>
        <h1 className="mt-3 font-narrative text-h2">{title}</h1>
        <p className="mt-3 text-ui leading-6 text-content-secondary">{detail}</p>
      </section>
    </main>
  );
}

function ResultMetric({ label, value }: { label: string; value: string }): React.JSX.Element {
  return (
    <div className="border-l-2 border-border-strong pl-3">
      <p className="font-mono text-micro text-content-muted">{label}</p>
      <p className="mt-2 font-ui text-ui font-semibold">{value}</p>
    </div>
  );
}
