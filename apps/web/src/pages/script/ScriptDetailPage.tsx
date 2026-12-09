import { useMutation, useQuery } from "@tanstack/react-query";
import { ArrowLeft, Clock, Play, RefreshCw, Search, Users } from "lucide-react";
import { Link, useNavigate, useParams } from "react-router-dom";

import { useSessionQuery } from "../../features/auth/api";
import { createRoom } from "../../features/room/api";
import { getPublicScriptDetail, type PublicScriptDetail } from "../../features/script/api";
import type { RoomCreateRequest, RoomCreateResponse } from "../../generated/contracts";
import { toAppError } from "../../lib/errors";

function formatPlayers(min: number, max: number): string {
  return min === max ? `${min} 人` : `${min}-${max} 人`;
}

function MetaBadge({ children }: { children: React.ReactNode }): React.JSX.Element {
  return (
    <span className="border border-border-subtle px-2 py-1 font-mono text-micro text-content-secondary">
      {children}
    </span>
  );
}

function SectionHeading({ children }: { children: React.ReactNode }): React.JSX.Element {
  return (
    <div className="border-l-2 border-action pl-3">
      <h2 className="font-narrative text-h3">{children}</h2>
    </div>
  );
}

export function ScriptDetailPage(): React.JSX.Element {
  const navigate = useNavigate();
  const params = useParams();
  const scriptID = params["scriptId"] ?? "";
  const session = useSessionQuery();
  const detail = useQuery({
    queryKey: ["scripts", scriptID, "public-detail"],
    queryFn: () => getPublicScriptDetail(scriptID),
    enabled: scriptID.length > 0,
  });
  const createMutation = useMutation({
    mutationFn: createRoom,
    onSuccess: (result: RoomCreateResponse) => {
      void navigate(`/rooms/${result.room.id}`);
    },
  });
  const createError = createMutation.error ? toAppError(createMutation.error) : null;

  function createRoomFromScript(data: PublicScriptDetail): void {
    const input: RoomCreateRequest = {
      script_version_id: data.version.version_id,
      game_type: data.script.game_type,
      title: `${data.script.title} · ${session.data?.profile.nickname ?? "玩家"}的房间`,
      visibility: "public",
      capacity: {
        min: data.script.min_players,
        max: data.script.max_players,
      },
      mode_config: {},
      privacy_confirmed: true,
    };
    createMutation.mutate(input);
  }

  return (
    <main className="mx-auto max-w-7xl px-4 py-8 sm:px-6 lg:py-10">
      <div className="mb-6">
        <Link
          className="inline-flex min-h-10 items-center gap-2 text-ui text-content-secondary hover:text-action"
          to="/"
        >
          <ArrowLeft aria-hidden="true" className="size-4" />
          返回剧本大厅
        </Link>
      </div>

      {detail.isPending ? (
        <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_360px]" aria-busy="true">
          <div className="grid gap-6">
            <div className="aspect-16/9 animate-pulse bg-surface" />
            <div className="h-8 w-2/3 animate-pulse bg-surface" />
            <div className="h-24 animate-pulse bg-surface" />
          </div>
          <div className="h-52 animate-pulse bg-surface" />
        </div>
      ) : null}

      {detail.isError ? (
        <section className="border border-border-subtle bg-surface p-6">
          <p className="border-l-2 border-state-danger pl-3 text-ui text-state-danger" role="alert">
            {toAppError(detail.error).message}
          </p>
          <div className="mt-6 flex flex-wrap gap-3">
            <button
              className="inline-flex min-h-11 items-center justify-center gap-2 rounded-control bg-action px-4 text-ui font-semibold text-action-ink"
              onClick={() => void detail.refetch()}
              type="button"
            >
              <RefreshCw aria-hidden="true" className="size-4" />
              重试
            </button>
            <Link
              className="inline-flex min-h-11 items-center justify-center rounded-control border border-border-strong px-4 text-ui font-semibold hover:border-action hover:text-action"
              to="/"
            >
              返回剧本大厅
            </Link>
          </div>
        </section>
      ) : null}

      {detail.data ? (
        <article className="grid gap-8 lg:grid-cols-[minmax(0,1fr)_360px] lg:items-start">
          <section className="grid gap-8">
            <div className="grid gap-6">
              {detail.data.script.cover_asset_uri ? (
                <img
                  alt={`${detail.data.script.title} 剧本封面`}
                  className="aspect-16/9 w-full border border-border-subtle object-cover"
                  src={detail.data.script.cover_asset_uri}
                />
              ) : (
                <div className="grid aspect-16/9 place-items-center border border-border-subtle bg-surface">
                  <span className="font-mono text-caption text-content-muted">CASE FILE</span>
                </div>
              )}
              <div>
                <p className="font-mono text-caption text-action">
                  CASE DETAIL / VERSION {detail.data.version.version_no}
                </p>
                <h1 className="mt-3 font-narrative text-[clamp(2rem,4vw,3.25rem)] leading-tight">
                  {detail.data.script.title}
                </h1>
                <div className="mt-5 flex flex-wrap gap-2">
                  <MetaBadge>
                    {formatPlayers(detail.data.script.min_players, detail.data.script.max_players)}
                  </MetaBadge>
                  <MetaBadge>{detail.data.script.duration_minutes} 分钟</MetaBadge>
                  <MetaBadge>{detail.data.script.difficulty.toUpperCase()}</MetaBadge>
                  <MetaBadge>{detail.data.script.content_rating}</MetaBadge>
                  <MetaBadge>{detail.data.script.language.toUpperCase()}</MetaBadge>
                </div>
              </div>
              <p className="max-w-3xl text-body leading-7 text-content-secondary">
                {detail.data.script.summary ?? "暂无简介。"}
              </p>
            </div>

            <section className="grid gap-4">
              <SectionHeading>角色预览</SectionHeading>
              {detail.data.content.characters.length === 0 ? (
                <p className="text-ui text-content-muted">这个剧本暂未提供公开角色预览。</p>
              ) : (
                <div className="grid gap-4 md:grid-cols-2">
                  {detail.data.content.characters.map((character) => (
                    <article
                      className="border border-border-subtle bg-surface p-5"
                      key={character.character_id}
                    >
                      <div className="flex items-center justify-between gap-3">
                        <h3 className="font-ui text-ui font-semibold">{character.display_name}</h3>
                        <span className="font-mono text-micro text-content-muted">
                          {character.role_class.toUpperCase()}
                        </span>
                      </div>
                      <p className="mt-3 text-ui leading-6 text-content-secondary">
                        {character.public_profile}
                      </p>
                      {character.public_goals.length > 0 ? (
                        <ul className="mt-4 space-y-2 text-ui text-content-secondary">
                          {character.public_goals.map((goal) => (
                            <li className="flex gap-2" key={goal}>
                              <span aria-hidden="true" className="text-action">
                                ·
                              </span>
                              <span>{goal}</span>
                            </li>
                          ))}
                        </ul>
                      ) : null}
                    </article>
                  ))}
                </div>
              )}
            </section>

            <section className="grid gap-4">
              <SectionHeading>可搜证场景</SectionHeading>
              {detail.data.content.search_points.length === 0 ? (
                <p className="text-ui text-content-muted">这个剧本暂未提供公开搜证场景。</p>
              ) : (
                <div className="grid gap-4 sm:grid-cols-2">
                  {detail.data.content.search_points.map((point) => (
                    <article
                      className="border border-border-subtle bg-surface p-5"
                      key={point.search_point_id}
                    >
                      <div className="flex items-center gap-2 text-ui font-semibold">
                        <Search aria-hidden="true" className="size-4 text-action" />
                        {point.title}
                      </div>
                      <p className="mt-3 text-ui leading-6 text-content-secondary">
                        {point.public_description}
                      </p>
                      <p className="mt-4 font-mono text-micro text-content-muted">
                        {point.max_searches} SEARCH
                      </p>
                    </article>
                  ))}
                </div>
              )}
            </section>
          </section>

          <aside className="border border-border-subtle bg-surface p-5 lg:sticky lg:top-6">
            <p className="font-mono text-caption text-content-muted">START A GAME</p>
            <h2 className="mt-2 font-narrative text-h3">创建等待房</h2>
            <dl className="mt-5 grid gap-3 text-ui">
              <div className="flex items-center justify-between gap-4">
                <dt className="text-content-secondary">人数</dt>
                <dd className="flex items-center gap-2 font-mono">
                  <Users aria-hidden="true" className="size-4" />
                  {formatPlayers(detail.data.script.min_players, detail.data.script.max_players)}
                </dd>
              </div>
              <div className="flex items-center justify-between gap-4">
                <dt className="text-content-secondary">时长</dt>
                <dd className="flex items-center gap-2 font-mono">
                  <Clock aria-hidden="true" className="size-4" />
                  {detail.data.script.duration_minutes} MIN
                </dd>
              </div>
              <div className="flex items-center justify-between gap-4">
                <dt className="text-content-secondary">版本</dt>
                <dd className="font-mono">V{detail.data.version.version_no}</dd>
              </div>
            </dl>
            <button
              className="mt-6 inline-flex min-h-11 w-full items-center justify-center gap-2 rounded-control bg-action px-4 text-ui font-semibold text-action-ink disabled:opacity-50"
              disabled={createMutation.isPending}
              onClick={() => createRoomFromScript(detail.data)}
              type="button"
            >
              {createMutation.isPending ? (
                "正在创建…"
              ) : (
                <>
                  <Play aria-hidden="true" className="size-4" />
                  创建房间
                </>
              )}
            </button>
            {createError ? (
              <p
                className="mt-4 border-l-2 border-state-danger pl-3 text-ui text-state-danger"
                role="alert"
              >
                {createError.message}
              </p>
            ) : null}
            <p className="mt-4 text-micro leading-5 text-content-muted">
              创建成功后进入等待房，所有权限由服务端校验。
            </p>
          </aside>
        </article>
      ) : null}
    </main>
  );
}
