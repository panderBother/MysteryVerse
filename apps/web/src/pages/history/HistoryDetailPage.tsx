import { useQuery } from "@tanstack/react-query";
import { ArrowLeft, Users } from "lucide-react";
import { Link, useParams } from "react-router-dom";

import { getHistoryDetail } from "../../features/history/api";
import { toAppError } from "../../lib/errors";

const factionLabels: Record<string, string> = {
  civilian: "平民阵营",
  culprit: "凶手阵营",
};

const outcomeLabels: Record<string, string> = {
  win: "你胜利了",
  loss: "你失败了",
  draw: "平局",
  unknown: "无胜负",
};

function formatDuration(seconds: number | null): string {
  if (seconds === null || seconds < 0) {
    return "—";
  }
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) {
    return `${minutes} 分钟`;
  }
  const hours = Math.floor(minutes / 60);
  return `${hours} 小时 ${minutes % 60} 分钟`;
}

function formatTime(timestamp: string): string {
  const date = new Date(timestamp);
  if (Number.isNaN(date.getTime())) {
    return timestamp;
  }
  return date.toLocaleString("zh-CN", { hour12: false });
}

export function HistoryDetailPage(): React.JSX.Element {
  const { gameId } = useParams<{ gameId: string }>();
  const detail = useQuery({
    enabled: typeof gameId === "string" && gameId.length > 0,
    queryKey: ["history", "detail", gameId],
    queryFn: () => getHistoryDetail(gameId ?? ""),
  });

  if (detail.isPending) {
    return (
      <main className="grid min-h-[calc(100vh-4rem)] place-items-center px-6">
        <p className="text-ui text-content-muted" role="status">
          正在读取对局详情…
        </p>
      </main>
    );
  }

  if (detail.isError) {
    const message = toAppError(detail.error).message;
    return (
      <main className="grid min-h-[calc(100vh-4rem)] place-items-center px-6">
        <section className="w-full max-w-lg border-l-2 border-border-strong pl-5">
          <p className="font-mono text-caption text-content-muted">HISTORY / DETAIL</p>
          <h1 className="mt-3 font-narrative text-h2">无法读取对局详情</h1>
          <p className="mt-3 text-ui leading-6 text-content-secondary">{message}</p>
          <Link
            className="mt-6 inline-flex min-h-11 items-center gap-2 rounded-control border border-border-strong px-4 text-ui font-semibold hover:border-action hover:text-action"
            to="/me/history"
          >
            <ArrowLeft aria-hidden="true" className="size-4" />
            返回历史列表
          </Link>
        </section>
      </main>
    );
  }

  const data = detail.data;

  if (!data) {
    return <main className="min-h-[calc(100vh-4rem)]" />;
  }

  return (
    <main className="mx-auto max-w-7xl px-4 py-8 sm:px-6 lg:py-10">
      <section className="border-b border-border-subtle pb-8">
        <p className="font-mono text-caption text-action">
          {data.game_status === "aborted" ? "CASE ABORTED" : "CASE CLOSED"}
        </p>
        <h1 className="mt-3 font-narrative text-[clamp(2rem,5vw,3.5rem)] leading-tight">
          {data.script_title}
        </h1>
        <p className="mt-3 font-mono text-micro text-content-muted">
          结束时间 {formatTime(data.finished_at)} · 时长 {formatDuration(data.duration_seconds)} ·
          {data.game_status === "aborted" ? " 本局异常结束" : " 本局已完结"}
        </p>
      </section>

      <div className="grid gap-6 py-8 lg:grid-cols-[minmax(0,1fr)_360px]">
        <div className="grid content-start gap-6">
          <section className="border border-border-subtle bg-surface p-5 sm:p-6">
            <p className="font-mono text-caption text-content-muted">SETTLEMENT</p>
            <h2 className="mt-3 font-narrative text-h3">{outcomeLabels[data.outcome]}</h2>
            <div className="mt-5 grid gap-4 sm:grid-cols-3">
              <DetailMetric label="RESULT" value={data.result_code} />
              <DetailMetric label="WINNER" value={data.winner_team || "—"} />
              <DetailMetric
                label="MY FACTION"
                value={
                  data.my_role
                    ? (factionLabels[data.my_role.faction_key] ?? data.my_role.faction_key)
                    : "—"
                }
              />
            </div>
            {data.my_role ? (
              <p className="mt-5 text-ui leading-6 text-content-secondary">
                你的角色：<span className="font-semibold">{data.my_role.role_name}</span>
              </p>
            ) : null}
          </section>

          {Object.keys(data.summary).length > 0 ? (
            <section className="border border-border-subtle bg-surface p-5 sm:p-6">
              <p className="font-mono text-caption text-content-muted">RESULT SUMMARY</p>
              <dl className="mt-4 grid gap-3">
                {Object.entries(data.summary).map(([key, value]) => (
                  <div className="flex items-center justify-between gap-4" key={key}>
                    <dt className="font-mono text-micro text-content-muted">{key.toUpperCase()}</dt>
                    <dd className="font-ui text-ui">{String(value)}</dd>
                  </div>
                ))}
              </dl>
            </section>
          ) : null}
        </div>

        <aside className="grid content-start gap-6">
          <section className="border border-border-subtle bg-surface p-4">
            <div className="flex items-center justify-between gap-3">
              <p className="font-mono text-caption text-content-muted">PLAYERS</p>
              <Users aria-hidden="true" className="size-4 text-content-muted" />
            </div>
            <div className="mt-4 grid gap-3">
              {data.players.map((player) => (
                <div className="flex items-center justify-between gap-3" key={player.player_id}>
                  <div className="min-w-0">
                    <p className="truncate font-ui text-ui">{player.display_name}</p>
                    <p className="font-mono text-micro text-content-muted">SEAT {player.seat_no}</p>
                  </div>
                  {player.role ? (
                    <span className="font-mono text-micro text-action">
                      {player.role.role_name}
                      {player.player_id === data.my_player_id ? " (YOU)" : ""}
                    </span>
                  ) : (
                    <span className="font-mono text-micro text-content-muted">未揭示</span>
                  )}
                </div>
              ))}
            </div>
          </section>

          <Link
            className="inline-flex min-h-11 items-center justify-center gap-2 rounded-control border border-border-strong px-4 text-ui font-semibold hover:border-action hover:text-action"
            to="/me/history"
          >
            <ArrowLeft aria-hidden="true" className="size-4" />
            返回历史列表
          </Link>
        </aside>
      </div>
    </main>
  );
}

function DetailMetric({ label, value }: { label: string; value: string }): React.JSX.Element {
  return (
    <div className="border-l-2 border-border-strong pl-3">
      <p className="font-mono text-micro text-content-muted">{label}</p>
      <p className="mt-2 font-ui text-ui font-semibold">{value}</p>
    </div>
  );
}
