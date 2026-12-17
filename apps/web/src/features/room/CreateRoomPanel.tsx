import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Plus, RefreshCw } from "lucide-react";
import { useState } from "react";
import { Link, useNavigate } from "react-router-dom";

import { createRoom } from "./api";
import type {
  RoomCreateRequest,
  RoomCreateResponse,
  ScriptCatalogItem,
} from "../../generated/contracts";
import { toAppError } from "../../lib/errors";
import { listPublishedScripts } from "../script/api";

export interface CreateRoomPanelProps {
  /** Server-provided nickname used only for a display title; never an authority field. */
  nickname?: string | undefined;
  showHeading?: boolean;
}

export function CreateRoomPanel({
  nickname,
  showHeading = false,
}: CreateRoomPanelProps): React.JSX.Element {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [actionError, setActionError] = useState<string | null>(null);
  const scripts = useQuery({
    queryKey: ["scripts", "published"],
    queryFn: listPublishedScripts,
  });

  const createMutation = useMutation({
    mutationFn: createRoom,
    onMutate: () => setActionError(null),
    onSuccess: async (result: RoomCreateResponse) => {
      await queryClient.invalidateQueries({ queryKey: ["rooms", "public"] });
      void navigate(`/rooms/${result.room.id}`);
    },
    onError: (error) => setActionError(toAppError(error).message),
  });

  function createFromScript(script: ScriptCatalogItem): void {
    const input: RoomCreateRequest = {
      script_version_id: script.script_version_id,
      game_type: "script_murder",
      title: `${script.title} · ${nickname ?? "玩家"}的房间`,
      visibility: "public",
      capacity: {
        min: script.min_players,
        max: script.max_players,
      },
      mode_config: {},
      privacy_confirmed: true,
    };
    createMutation.mutate(input);
  }

  return (
    <section className="mt-10">
      {showHeading ? (
        <div className="flex flex-wrap items-end justify-between gap-4">
          <div>
            <p className="font-mono text-caption text-content-muted">AVAILABLE CASES</p>
            <h2 className="mt-2 font-narrative text-h2">可玩剧本</h2>
          </div>
          <button
            aria-label="刷新剧本"
            className="inline-flex min-h-10 items-center gap-2 rounded-control border border-border-subtle px-3 text-ui text-content-secondary hover:border-action hover:text-action"
            onClick={() => void scripts.refetch()}
            type="button"
          >
            <RefreshCw aria-hidden="true" className="size-4" />
            刷新
          </button>
        </div>
      ) : null}

      {actionError ? (
        <p
          className="mt-6 border-l-2 border-state-danger pl-3 text-ui text-state-danger"
          role="alert"
        >
          {actionError}
        </p>
      ) : null}

      {scripts.isPending ? <p className="mt-5 text-ui text-content-muted">读取剧本…</p> : null}
      {scripts.isError ? (
        <p
          className="mt-5 border-l-2 border-state-danger pl-3 text-ui text-state-danger"
          role="alert"
        >
          {toAppError(scripts.error).message}
        </p>
      ) : null}
      {scripts.data?.items.length === 0 ? (
        <div className="mt-5 border border-border-subtle bg-surface p-5">
          <h3 className="font-narrative text-h3">暂无已发布剧本</h3>
          <p className="mt-2 max-w-2xl text-ui leading-6 text-content-secondary">
            本地环境需要先执行剧本 Seed。本页不会伪造可玩剧本；已有公开剧本时可直接开房。
          </p>
        </div>
      ) : null}

      <div className="mt-6 grid gap-4 md:grid-cols-2 xl:grid-cols-3">
        {scripts.data?.items.map((script) => (
          <article
            className="flex min-h-56 flex-col border border-border-subtle bg-surface p-5"
            key={script.script_id}
          >
            <div className="flex items-start justify-between gap-4">
              <div>
                <p className="font-mono text-micro text-content-muted">
                  {script.difficulty.toUpperCase()} / {script.content_rating}
                </p>
                <h3 className="mt-2 font-narrative text-h3">
                  <Link
                    className="text-content-primary transition-colors hover:text-action"
                    to={`/scripts/${script.script_id}`}
                  >
                    {script.title}
                  </Link>
                </h3>
              </div>
              <span className="shrink-0 border border-border-subtle px-2 py-1 font-mono text-micro text-content-secondary">
                {script.min_players}-{script.max_players}P
              </span>
            </div>
            {script.cover_asset_uri ? (
              <Link
                className="mt-4 block overflow-hidden border border-border-subtle"
                to={`/scripts/${script.script_id}`}
              >
                <img
                  alt={`${script.title} 剧本封面`}
                  className="aspect-16/9 w-full object-cover"
                  src={script.cover_asset_uri}
                />
              </Link>
            ) : null}
            <p className="mt-4 line-clamp-3 text-ui leading-6 text-content-secondary">
              {script.summary ?? "一个可游玩的推理案件。"}
            </p>
            <div className="mt-auto flex items-center justify-between gap-4 border-t border-border-subtle pt-4">
              <span className="font-mono text-micro text-content-muted">
                {script.duration_minutes} MIN
              </span>
              <button
                className="inline-flex min-h-10 items-center gap-2 rounded-control bg-action px-3 text-ui font-semibold text-action-ink disabled:opacity-50"
                disabled={createMutation.isPending}
                onClick={() => createFromScript(script)}
                type="button"
              >
                <Plus aria-hidden="true" className="size-4" />
                创建房间
              </button>
            </div>
          </article>
        ))}
      </div>
    </section>
  );
}
