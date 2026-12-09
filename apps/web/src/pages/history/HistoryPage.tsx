import { useQuery } from "@tanstack/react-query";
import { ChevronLeft, ChevronRight, RefreshCw } from "lucide-react";
import { useState } from "react";
import { Link } from "react-router-dom";

import { getHistory, type HistoryListItem } from "../../features/history/api";

const PAGE_SIZE = 10;

const outcomeLabels: Record<HistoryListItem["outcome"], string> = {
  win: "胜利",
  loss: "失败",
  draw: "平局",
  unknown: "无胜负",
};

const statusLabels: Record<string, string> = {
  completed: "已完结",
  aborted: "异常结束",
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

export function HistoryPage(): React.JSX.Element {
  const [page, setPage] = useState(1);
  const history = useQuery({
    queryKey: ["history", page],
    queryFn: () => getHistory({ page, pageSize: PAGE_SIZE }),
  });

  const stats = history.data?.stats;
  const items = history.data?.items ?? [];
  const total = history.data?.total ?? 0;
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));
  const hasPrev = page > 1;
  const hasNext = page < totalPages;

  return (
    <main className="mx-auto max-w-7xl px-4 py-8 sm:px-6 lg:py-10">
      <section className="border-b border-border-subtle pb-8">
        <p className="font-mono text-caption text-action">CASE ARCHIVE / HISTORY</p>
        <h1 className="mt-3 font-narrative text-[clamp(2rem,5vw,3.5rem)] leading-tight">
          游戏历史
        </h1>
        <p className="mt-3 max-w-2xl text-body leading-7 text-content-secondary">
          回顾你参与过的已完成与异常结束对局。仅展示已持久化结算结果的基础信息。
        </p>
      </section>

      <section aria-label="历史统计" className="grid gap-4 py-6 sm:grid-cols-5">
        <StatMetric label="总局数" value={stats ? String(stats.total_games) : "—"} />
        <StatMetric label="完结对局" value={stats ? String(stats.completed_games) : "—"} />
        <StatMetric label="胜利" value={stats ? String(stats.wins) : "—"} />
        <StatMetric label="失败" value={stats ? String(stats.losses) : "—"} />
        <StatMetric label="平局" value={stats ? String(stats.draws) : "—"} />
      </section>

      {history.isPending ? (
        <section className="border border-border-subtle bg-surface p-6">
          <p className="text-ui text-content-muted" role="status">
            正在读取历史记录…
          </p>
        </section>
      ) : null}

      {history.isError ? (
        <section className="border border-border-subtle bg-surface p-6">
          <p className="text-ui leading-6 text-state-danger" role="alert">
            历史记录暂时无法读取，请稍后重试。
          </p>
          <button
            className="mt-4 inline-flex min-h-11 items-center gap-2 rounded-control border border-border-strong px-4 text-ui font-semibold hover:border-action hover:text-action"
            onClick={() => void history.refetch()}
            type="button"
          >
            <RefreshCw aria-hidden="true" className="size-4" />
            重试
          </button>
        </section>
      ) : null}

      {history.data && items.length === 0 ? (
        <section className="border border-border-subtle bg-surface p-8">
          <p className="font-mono text-caption text-content-muted">EMPTY ARCHIVE</p>
          <h2 className="mt-3 font-narrative text-h3">还没有历史对局</h2>
          <p className="mt-3 text-ui leading-6 text-content-secondary">
            完成一局剧本杀后，对局会出现在这里。
          </p>
          <Link
            className="mt-5 inline-flex min-h-11 items-center gap-2 rounded-control bg-action px-4 text-ui font-semibold text-action-ink"
            to="/"
          >
            返回游戏大厅
          </Link>
        </section>
      ) : null}

      {history.data && items.length > 0 ? (
        <section aria-label="历史对局列表" className="border border-border-subtle bg-surface">
          <ol className="grid">
            {items.map((item) => (
              <li className="border-b border-border-subtle last:border-b-0" key={item.game_id}>
                <Link
                  className="flex flex-wrap items-center justify-between gap-4 px-5 py-4 transition-colors hover:bg-surface-raised sm:flex-nowrap sm:px-6"
                  to={`/me/history/${item.game_id}`}
                >
                  <div className="min-w-0">
                    <p className="truncate font-ui text-ui font-semibold">{item.script_title}</p>
                    <p className="mt-1 font-mono text-micro text-content-muted">
                      {formatTime(item.finished_at)} · {item.player_count} 名玩家 ·{" "}
                      {statusLabels[item.game_status] ?? item.game_status}
                    </p>
                  </div>
                  <div className="flex items-center gap-4">
                    <span
                      className={`font-mono text-micro ${
                        item.outcome === "win"
                          ? "text-action"
                          : item.outcome === "loss"
                            ? "text-state-danger"
                            : "text-content-muted"
                      }`}
                    >
                      {outcomeLabels[item.outcome]}
                    </span>
                    <span className="font-mono text-micro text-content-muted">
                      {formatDuration(item.duration_seconds)}
                    </span>
                    <ChevronRight aria-hidden="true" className="size-4 text-content-muted" />
                  </div>
                </Link>
              </li>
            ))}
          </ol>
          <div className="flex items-center justify-between gap-4 border-t border-border-subtle px-5 py-4 sm:px-6">
            <p className="font-mono text-micro text-content-muted">
              第 {page} / {totalPages} 页 · 共 {total} 条
            </p>
            <div className="flex gap-2">
              <button
                aria-label="上一页"
                className="grid size-10 place-items-center rounded-control border border-border-subtle text-content-secondary disabled:opacity-40"
                disabled={!hasPrev}
                onClick={() => setPage((current) => Math.max(1, current - 1))}
                type="button"
              >
                <ChevronLeft aria-hidden="true" className="size-4" />
              </button>
              <button
                aria-label="下一页"
                className="grid size-10 place-items-center rounded-control border border-border-subtle text-content-secondary disabled:opacity-40"
                disabled={!hasNext}
                onClick={() => setPage((current) => Math.min(totalPages, current + 1))}
                type="button"
              >
                <ChevronRight aria-hidden="true" className="size-4" />
              </button>
            </div>
          </div>
        </section>
      ) : null}
    </main>
  );
}

function StatMetric({ label, value }: { label: string; value: string }): React.JSX.Element {
  return (
    <div className="border-l-2 border-border-strong pl-3">
      <p className="font-mono text-micro text-content-muted">{label}</p>
      <p className="mt-2 font-narrative text-h3">{value}</p>
    </div>
  );
}
