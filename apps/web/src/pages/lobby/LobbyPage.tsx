import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { DoorOpen, Plus, RefreshCw, Users } from "lucide-react";
import { useState } from "react";
import { Link, useNavigate } from "react-router-dom";

import { useSessionQuery } from "../../features/auth/api";
import { createRoom, listPublicRooms, type PublicRoomCard } from "../../features/room/api";
import type {
  RoomCreateRequest,
  RoomCreateResponse,
  ScriptCatalogItem,
} from "../../generated/contracts";
import { http } from "../../api/http";
import { toAppError } from "../../lib/errors";

interface CatalogPage {
  items: ScriptCatalogItem[];
  next_cursor: string | null;
}

function listPublishedScripts(): Promise<CatalogPage> {
  return http.get<CatalogPage>("/scripts?game_type=script_murder&limit=20");
}

export function LobbyPage(): React.JSX.Element {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const session = useSessionQuery();
  const scripts = useQuery({
    queryKey: ["scripts", "published"],
    queryFn: listPublishedScripts,
  });
  const rooms = useQuery({
    queryKey: ["rooms", "public"],
    queryFn: listPublicRooms,
    refetchInterval: 5_000,
  });
  const [roomCode, setRoomCode] = useState("");
  const [actionError, setActionError] = useState<string | null>(null);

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
      title: `${script.title} · ${session.data?.profile.nickname ?? "玩家"}的房间`,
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

  const normalizeRoomCode = roomCode.trim();

  return (
    <main className="mx-auto max-w-7xl px-4 py-8 sm:px-6 lg:py-10">
      <section className="grid gap-8 border-b border-border-subtle pb-10 lg:grid-cols-[minmax(0,1fr)_360px] lg:items-end">
        <div>
          <p className="font-mono text-caption text-action">PLAYER LOBBY / READY</p>
          <h1 className="mt-3 font-narrative text-[clamp(2rem,5vw,4rem)] leading-tight">
            找到案件，召集玩家。
          </h1>
          <p className="mt-4 max-w-2xl text-body leading-7 text-content-secondary">
            先选择一个已发布剧本创建房间，再把房间 ID 发给其他玩家。等待房目前使用 REST
            轮询同步，不依赖尚未批准的 WebSocket 协议。
          </p>
        </div>

        <form
          className="grid gap-3 border-l-2 border-border-strong pl-4"
          onSubmit={(event) => {
            event.preventDefault();
            if (normalizeRoomCode) {
              void navigate(`/rooms/${normalizeRoomCode}`);
            }
          }}
        >
          <label className="grid gap-2 text-ui">
            <span className="text-content-secondary">通过房间 ID 加入</span>
            <input
              className="min-h-11 rounded-control border border-border-strong bg-transparent px-3 font-mono text-ui outline-none focus:border-action"
              onChange={(event) => setRoomCode(event.target.value)}
              placeholder="输入 26 位房间 ULID"
              value={roomCode}
            />
          </label>
          <button
            className="inline-flex min-h-11 items-center justify-center gap-2 rounded-control border border-border-strong px-4 text-ui font-semibold hover:border-action hover:text-action"
            type="submit"
          >
            <DoorOpen aria-hidden="true" className="size-4" />
            进入等待房
          </button>
        </form>
      </section>

      {actionError ? (
        <p
          className="mt-6 border-l-2 border-state-danger pl-3 text-ui text-state-danger"
          role="alert"
        >
          {actionError}
        </p>
      ) : null}

      <section className="mt-10">
        <div className="flex flex-wrap items-end justify-between gap-4">
          <div>
            <p className="font-mono text-caption text-content-muted">AVAILABLE CASES</p>
            <h2 className="mt-2 font-narrative text-h2">可玩剧本</h2>
          </div>
          <button
            aria-label="刷新剧本"
            className="inline-flex min-h-10 items-center gap-2 rounded-control border border-border-subtle px-3 text-ui text-content-secondary hover:border-border-strong hover:text-content-primary"
            onClick={() => void scripts.refetch()}
            type="button"
          >
            <RefreshCw aria-hidden="true" className="size-4" />
            刷新
          </button>
        </div>

        {scripts.isPending ? (
          <p className="mt-6 text-ui text-content-muted">正在读取剧本目录…</p>
        ) : null}
        {scripts.isError ? (
          <p className="mt-6 border-l-2 border-state-danger pl-3 text-ui text-state-danger">
            {toAppError(scripts.error).message}
          </p>
        ) : null}
        {scripts.data?.items.length === 0 ? (
          <div className="mt-6 border-l-2 border-state-warning pl-4">
            <p className="font-ui text-ui font-semibold">当前没有已发布剧本</p>
            <p className="mt-2 max-w-2xl text-ui leading-6 text-content-secondary">
              本地环境需要先执行剧本 Seed。本轮代码不会伪造 Seed 成功；已有公开剧本时可直接开房。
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

      <section className="mt-12 border-t border-border-subtle pt-8">
        <div className="flex flex-wrap items-end justify-between gap-4">
          <div>
            <p className="font-mono text-caption text-content-muted">OPEN ROOMS</p>
            <h2 className="mt-2 font-narrative text-h2">等待中的房间</h2>
          </div>
          <span className="inline-flex items-center gap-2 font-mono text-caption text-content-muted">
            <Users aria-hidden="true" className="size-4" />
            {rooms.data?.items.length ?? 0} ROOMS
          </span>
        </div>

        <div className="mt-5 grid gap-px overflow-hidden border border-border-subtle bg-border-subtle sm:grid-cols-2 lg:grid-cols-3">
          {rooms.data?.items.map((room: PublicRoomCard) => (
            <button
              className="flex min-h-28 flex-col justify-between bg-surface p-4 text-left hover:bg-surface-raised"
              key={room.room_id}
              onClick={() => void navigate(`/rooms/${room.room_id}`)}
              type="button"
            >
              <div>
                <p className="font-mono text-micro text-content-muted">
                  {room.status.toUpperCase()} / {room.visibility.toUpperCase()}
                </p>
                <p className="mt-2 font-ui text-ui font-semibold">{room.script_title}</p>
              </div>
              <div className="mt-4 flex items-center justify-between gap-3 text-ui text-content-secondary">
                <span className="truncate">房主 {room.host_public_name}</span>
                <span className="font-mono">
                  {room.players}/{room.capacity}
                </span>
              </div>
            </button>
          ))}
        </div>
        {rooms.data?.items.length === 0 ? (
          <p className="mt-5 text-ui text-content-muted">暂无公开等待房，创建一局后这里会出现。</p>
        ) : null}
      </section>
    </main>
  );
}
