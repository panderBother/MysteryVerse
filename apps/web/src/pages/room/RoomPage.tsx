import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowRight,
  Check,
  Clock,
  Copy,
  Crown,
  LogOut,
  MessageSquare,
  Send,
  UserCheck,
  UserMinus,
  XCircle,
} from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";

import {
  applyRoomHostAction,
  getRoomProjection,
  joinRoom,
  leaveRoom,
  listRoomEvents,
  listRoomMessages,
  sendRoomMessage,
  setRoomReady,
  startRoomGame,
} from "../../features/room/api";
import { createRoomInvitation, revokeRoomInvitations } from "../../features/invitation/api";
import type { HostAction } from "../../features/room/api";
import { useSessionQuery } from "../../features/auth/api";
import type { InvitationCreateResponse, RoomJoinRequest } from "../../generated/contracts";
import { AppError, toAppError } from "../../lib/errors";
import { useRoomRealtime, type RealtimeStatus } from "../../realtime";
import { createUlid } from "../../lib/ulid";

export function RoomPage(): React.JSX.Element {
  const { roomId = "" } = useParams();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const session = useSessionQuery();
  const [password, setPassword] = useState("");
  const [chatText, setChatText] = useState("");
  const [actionError, setActionError] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);
  const [invitation, setInvitation] = useState<InvitationCreateResponse | null>(null);
  const [invitationError, setInvitationError] = useState<string | null>(null);
  const [invitationCopied, setInvitationCopied] = useState(false);
  const [pendingHostAction, setPendingHostAction] = useState<{
    action: HostAction;
    memberID?: string;
    title: string;
    detail: string;
  } | null>(null);

  const realtimeStatusRef = useRef<RealtimeStatus>("idle");
  const projection = useQuery({
    queryKey: ["room", roomId],
    queryFn: () => getRoomProjection(roomId),
    enabled: roomId.length > 0,
    retry: false,
    refetchInterval: () => (realtimeStatusRef.current === "open" ? false : 3_000),
  });
  const joined = projection.isSuccess;
  useRoomRealtime({
    roomID: roomId,
    enabled: joined,
    statusRef: realtimeStatusRef,
  });

  const messages = useQuery({
    queryKey: ["room", roomId, "messages"],
    queryFn: () => listRoomMessages(roomId),
    enabled: joined,
    refetchInterval: () => (realtimeStatusRef.current === "open" ? false : 2_000),
  });
  const events = useQuery({
    queryKey: ["room", roomId, "events"],
    queryFn: () => listRoomEvents(roomId),
    enabled: joined,
    refetchInterval: () => (realtimeStatusRef.current === "open" ? false : 2_500),
  });

  const joinMutation = useMutation({
    mutationFn: () => {
      const input: RoomJoinRequest = password ? { password } : {};
      return joinRoom(roomId, input);
    },
    onMutate: () => setActionError(null),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ["room", roomId] });
    },
    onError: (error) => setActionError(toAppError(error).message),
  });
  const readyMutation = useMutation({
    mutationFn: (ready: boolean) =>
      setRoomReady(roomId, ready, projection.data?.room_event_seq ?? 0),
    onMutate: () => setActionError(null),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ["room", roomId] });
    },
    onError: async (error) => {
      setActionError(toAppError(error).message);
      await queryClient.invalidateQueries({ queryKey: ["room", roomId] });
    },
  });
  const startMutation = useMutation({
    mutationFn: () => {
      const current = projection.data;
      if (!current) {
        throw new Error("Room projection is unavailable.");
      }
      return startRoomGame(roomId, {
        expected_room_event_seq: current.room_event_seq,
        content_version_id: current.room.script_version_id,
        rules_ack: true,
      });
    },
    onMutate: () => setActionError(null),
    onSuccess: (result) => navigate(`/games/${result.game_id}`),
    onError: async (error) => {
      setActionError(toAppError(error).message);
      await queryClient.invalidateQueries({ queryKey: ["room", roomId] });
    },
  });
  const leaveMutation = useMutation({
    mutationFn: () => leaveRoom(roomId, projection.data?.room_event_seq ?? 0),
    onSettled: () => navigate("/", { replace: true }),
  });
  const sendMutation = useMutation({
    mutationFn: () =>
      sendRoomMessage(roomId, {
        client_message_id: createUlid(),
        text: chatText.trim(),
      }),
    onMutate: () => setActionError(null),
    onSuccess: async () => {
      setChatText("");
      await queryClient.invalidateQueries({ queryKey: ["room", roomId, "messages"] });
    },
    onError: (error) => setActionError(toAppError(error).message),
  });
  const createInvitationMutation = useMutation({
    mutationFn: () => createRoomInvitation(roomId),
    onMutate: () => {
      setInvitationError(null);
      setInvitationCopied(false);
    },
    onSuccess: (result) => {
      setInvitation(result);
      setInvitationError(null);
    },
    onError: (error) => setInvitationError(toAppError(error).message),
  });
  const revokeInvitationMutation = useMutation({
    mutationFn: () => revokeRoomInvitations(roomId),
    onMutate: () => setInvitationError(null),
    onSuccess: () => {
      setInvitation(null);
      setInvitationCopied(false);
    },
    onError: (error) => setInvitationError(toAppError(error).message),
  });
  const hostActionMutation = useMutation({
    mutationFn: (pending: NonNullable<typeof pendingHostAction>) =>
      applyRoomHostAction(roomId, {
        action: pending.action,
        ...(pending.memberID ? { target_member_id: pending.memberID } : {}),
        reason: `host_${pending.action}`,
        expected_room_event_seq: projection.data?.room_event_seq ?? 0,
      }),
    onMutate: () => setActionError(null),
    onSuccess: async (result) => {
      setPendingHostAction(null);
      await queryClient.invalidateQueries({ queryKey: ["room", roomId] });
      if (result.accepted_action === "close") {
        void navigate("/", { replace: true });
      }
    },
    onError: async (error) => {
      setPendingHostAction(null);
      setActionError(toAppError(error).message);
      await queryClient.invalidateQueries({ queryKey: ["room", roomId] });
    },
  });

  const startedGameID = events.data?.events.find(
    (event) => event.event_type === "room.game_started",
  )?.payload.game_id;

  useEffect(() => {
    if (startedGameID) {
      void navigate(`/games/${startedGameID}`, { replace: true });
    }
  }, [navigate, startedGameID]);

  if (!roomId) {
    return <RoomMessage title="房间 ID 缺失" detail="返回大厅并输入有效房间 ID。" />;
  }

  if (projection.isPending) {
    return <RoomMessage title="正在读取房间" detail="连接 Go API 并校验玩家成员身份。" />;
  }

  if (projection.isError) {
    const error = toAppError(projection.error);
    if (error instanceof AppError && error.code === "NOT_ROOM_MEMBER") {
      return (
        <main className="mx-auto grid min-h-[calc(100vh-4rem)] max-w-4xl place-items-center px-4 py-10">
          <section className="w-full max-w-lg">
            <p className="font-mono text-caption text-action">ROOM / JOIN</p>
            <h1 className="mt-3 font-narrative text-h2">加入等待房</h1>
            <p className="mt-3 text-ui leading-6 text-content-secondary">
              房间 ID 已识别。加入后可以查看成员、准备、聊天，并等待房主开局。
            </p>
            <p className="mt-5 break-all border-l-2 border-border-strong pl-3 font-mono text-caption text-content-muted">
              {roomId}
            </p>
            <form
              className="mt-7 grid gap-4"
              onSubmit={(event) => {
                event.preventDefault();
                joinMutation.mutate();
              }}
            >
              <label className="grid gap-2 text-ui">
                <span className="text-content-secondary">房间密码（无密码可留空）</span>
                <input
                  className="min-h-11 rounded-control border border-border-strong bg-transparent px-3 outline-none focus:border-action"
                  onChange={(event) => setPassword(event.target.value)}
                  type="password"
                  value={password}
                />
              </label>
              <button
                className="inline-flex min-h-11 items-center justify-center gap-2 rounded-control bg-action px-4 text-ui font-semibold text-action-ink disabled:opacity-50"
                disabled={joinMutation.isPending}
                type="submit"
              >
                {joinMutation.isPending ? "正在加入…" : "加入房间"}
                <ArrowRight aria-hidden="true" className="size-4" />
              </button>
            </form>
            {actionError ? (
              <p
                className="mt-5 border-l-2 border-state-danger pl-3 text-ui text-state-danger"
                role="alert"
              >
                {actionError}
              </p>
            ) : null}
          </section>
        </main>
      );
    }
    return <RoomMessage title="无法读取房间" detail={error.message} />;
  }

  const current = projection.data;
  const isHost = current.viewer_capabilities.includes("close_room");
  const canReady = current.viewer_capabilities.includes("ready");
  const canUnready = current.viewer_capabilities.includes("unready");
  const readyCount = current.members.filter((member) => member.member_status === "ready").length;

  async function copyInvitationLink(): Promise<void> {
    if (!invitation) {
      return;
    }
    try {
      await navigator.clipboard.writeText(`${window.location.origin}${invitation.share_url}`);
      setInvitationCopied(true);
      setInvitationError(null);
      window.setTimeout(() => setInvitationCopied(false), 1_500);
    } catch {
      setInvitationCopied(false);
      setInvitationError("浏览器不允许复制，请手动复制邀请链接。");
    }
  }

  async function copyRoomID(): Promise<void> {
    try {
      await navigator.clipboard.writeText(roomId);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1_500);
    } catch {
      setActionError("浏览器不允许复制，请手动选择房间 ID。");
    }
  }

  return (
    <main className="mx-auto max-w-7xl px-4 py-8 sm:px-6">
      <section className="grid gap-6 border-b border-border-subtle pb-8 lg:grid-cols-[minmax(0,1fr)_360px] lg:items-end">
        <div>
          <div className="flex flex-wrap items-center gap-2 font-mono text-caption">
            <span className="text-action">WAITING ROOM</span>
            <span className="text-content-muted">/</span>
            <span className="text-content-secondary">{current.room.status.toUpperCase()}</span>
          </div>
          <h1 className="mt-3 font-narrative text-[clamp(2rem,4vw,3.5rem)] leading-tight">
            {current.room.title}
          </h1>
          <div className="mt-4 flex flex-wrap items-center gap-4 text-ui text-content-secondary">
            <span>剧本版本 {current.room.script_version_id.slice(-8)}</span>
            <span>
              {current.members.length}/{current.room.capacity.max} 玩家
            </span>
            <span>{readyCount} 已准备</span>
          </div>
        </div>

        <div className="border-l-2 border-border-strong pl-4">
          <p className="font-mono text-micro text-content-muted">SHARE ROOM ID</p>
          <div className="mt-2 flex items-center gap-2">
            <code className="min-w-0 flex-1 break-all font-mono text-caption text-content-primary">
              {roomId}
            </code>
            <button
              aria-label="复制房间 ID"
              className="grid size-10 shrink-0 place-items-center rounded-control border border-border-subtle text-content-secondary hover:border-action hover:text-action"
              onClick={() => void copyRoomID()}
              type="button"
            >
              {copied ? (
                <Check aria-hidden="true" className="size-4" />
              ) : (
                <Copy aria-hidden="true" className="size-4" />
              )}
            </button>
          </div>
        </div>
        {isHost && current.room.status === "waiting" ? (
          <div className="mt-6 border-l-2 border-border-strong pl-4">
            <p className="font-mono text-micro text-content-muted">ROOM INVITATION</p>
            {invitation ? (
              <>
                <div className="mt-2 flex items-center gap-2">
                  <code className="min-w-0 flex-1 break-all font-mono text-caption text-content-primary">
                    {window.location.origin}
                    {invitation.share_url}
                  </code>
                  <button
                    aria-label="复制邀请链接"
                    className="grid size-10 shrink-0 place-items-center rounded-control border border-border-subtle text-content-secondary hover:border-action hover:text-action"
                    onClick={() => void copyInvitationLink()}
                    type="button"
                  >
                    {invitationCopied ? (
                      <Check aria-hidden="true" className="size-4" />
                    ) : (
                      <Copy aria-hidden="true" className="size-4" />
                    )}
                  </button>
                </div>
                <div className="mt-3 flex flex-wrap items-center gap-3 text-caption text-content-secondary">
                  <span className="inline-flex items-center gap-1">
                    <Clock aria-hidden="true" className="size-3" />
                    {new Date(invitation.expires_at).toLocaleString()}
                  </span>
                  <span>最多 {invitation.max_uses} 次使用</span>
                  <button
                    className="min-h-8 rounded-control border border-border-subtle px-2 text-caption hover:border-state-danger hover:text-state-danger"
                    disabled={revokeInvitationMutation.isPending}
                    onClick={() => revokeInvitationMutation.mutate()}
                    type="button"
                  >
                    {revokeInvitationMutation.isPending ? "撤销中…" : "撤销当前邀请"}
                  </button>
                </div>
              </>
            ) : (
              <button
                className="mt-2 inline-flex min-h-10 items-center gap-2 rounded-control border border-border-subtle px-3 text-ui text-content-secondary hover:border-action hover:text-action"
                disabled={createInvitationMutation.isPending}
                onClick={() => createInvitationMutation.mutate()}
                type="button"
              >
                {createInvitationMutation.isPending ? "生成中…" : "生成邀请链接"}
              </button>
            )}
            {invitationError ? (
              <p
                className="mt-3 border-l-2 border-state-danger pl-3 text-ui text-state-danger"
                role="alert"
              >
                {invitationError}
              </p>
            ) : null}
          </div>
        ) : null}
      </section>

      {actionError ? (
        <p
          className="mt-6 border-l-2 border-state-danger pl-3 text-ui text-state-danger"
          role="alert"
        >
          {actionError}
        </p>
      ) : null}

      <div className="mt-8 grid gap-6 lg:grid-cols-[minmax(0,1fr)_380px]">
        <section>
          <div className="flex items-end justify-between gap-4">
            <div>
              <p className="font-mono text-caption text-content-muted">PLAYER SEATS</p>
              <h2 className="mt-2 font-narrative text-h2">房间成员</h2>
            </div>
            <button
              className="inline-flex min-h-10 items-center gap-2 rounded-control border border-border-subtle px-3 text-ui text-content-secondary hover:border-state-danger hover:text-state-danger"
              disabled={leaveMutation.isPending}
              onClick={() => leaveMutation.mutate()}
              type="button"
            >
              <LogOut aria-hidden="true" className="size-4" />
              离开
            </button>
            {isHost ? (
              <button
                className="inline-flex min-h-10 items-center gap-2 rounded-control border border-border-subtle px-3 text-ui text-content-secondary hover:border-state-danger hover:text-state-danger"
                onClick={() =>
                  setPendingHostAction({
                    action: "close",
                    title: "关闭房间",
                    detail: "房间会立即进入关闭状态，当前成员将无法继续准备或聊天。",
                  })
                }
                type="button"
              >
                <XCircle aria-hidden="true" className="size-4" />
                关闭房间
              </button>
            ) : null}
          </div>

          <div className="mt-5 overflow-hidden border border-border-subtle">
            {current.members.map((member) => {
              const ready = member.member_status === "ready";
              return (
                <div
                  className="flex flex-wrap items-center justify-between gap-4 border-b border-border-subtle bg-surface px-4 py-4 last:border-b-0"
                  key={member.id}
                >
                  <div className="flex min-w-0 items-center gap-3">
                    <span className="grid size-9 shrink-0 place-items-center rounded-control border border-border-subtle font-mono text-caption">
                      {member.seat_no ?? "-"}
                    </span>
                    <div className="min-w-0">
                      <p className="truncate font-ui text-ui font-semibold">{member.nickname}</p>
                      <p className="font-mono text-micro text-content-muted">
                        {member.room_role.toUpperCase()} / {member.public_no}
                      </p>
                    </div>
                  </div>
                  <span
                    className={`shrink-0 border px-2 py-1 font-mono text-micro ${
                      ready
                        ? "border-state-success text-state-success"
                        : "border-border-subtle text-content-muted"
                    }`}
                  >
                    {ready ? "READY" : "NOT READY"}
                  </span>
                  {isHost && member.user_id !== session.data?.user.id ? (
                    <div className="flex shrink-0 items-center gap-1">
                      <button
                        aria-label={`将房主转移给 ${member.nickname}`}
                        className="grid size-9 place-items-center rounded-control border border-border-subtle text-content-secondary hover:border-action hover:text-action"
                        onClick={() =>
                          setPendingHostAction({
                            action: "transfer_host",
                            memberID: member.id,
                            title: "转移房主",
                            detail: `确认将房主权限转移给 ${member.nickname}？你将成为普通玩家。`,
                          })
                        }
                        title="转移房主"
                        type="button"
                      >
                        <Crown aria-hidden="true" className="size-4" />
                      </button>
                      <button
                        aria-label={`将 ${member.nickname} 移出房间`}
                        className="grid size-9 place-items-center rounded-control border border-border-subtle text-content-secondary hover:border-state-danger hover:text-state-danger"
                        onClick={() =>
                          setPendingHostAction({
                            action: "kick",
                            memberID: member.id,
                            title: "移出玩家",
                            detail: `确认将 ${member.nickname} 移出等待房？`,
                          })
                        }
                        title="移出玩家"
                        type="button"
                      >
                        <UserMinus aria-hidden="true" className="size-4" />
                      </button>
                    </div>
                  ) : null}
                </div>
              );
            })}
          </div>

          <div className="mt-6 flex flex-wrap items-center gap-3">
            <button
              className="inline-flex min-h-11 items-center gap-2 rounded-control bg-action px-4 text-ui font-semibold text-action-ink disabled:opacity-50"
              disabled={!canReady && !canUnready ? true : readyMutation.isPending}
              onClick={() => readyMutation.mutate(canReady)}
              type="button"
            >
              <UserCheck aria-hidden="true" className="size-4" />
              {canUnready ? "取消准备" : "我已准备"}
            </button>
            {isHost ? (
              <button
                className="inline-flex min-h-11 items-center gap-2 rounded-control border border-border-strong px-4 text-ui font-semibold disabled:cursor-not-allowed disabled:opacity-40"
                disabled={!current.can_start || startMutation.isPending}
                onClick={() => startMutation.mutate()}
                type="button"
              >
                {startMutation.isPending ? "正在开局…" : "开始游戏"}
                <ArrowRight aria-hidden="true" className="size-4" />
              </button>
            ) : null}
            <p className="text-ui text-content-muted">
              {current.can_start ? "全部玩家已准备，房主可以开局。" : "等待全部玩家准备。"}
            </p>
          </div>
        </section>

        <section className="border border-border-subtle bg-surface">
          <div className="flex items-center justify-between border-b border-border-subtle px-4 py-3">
            <div className="flex items-center gap-2">
              <MessageSquare aria-hidden="true" className="size-4 text-content-muted" />
              <h2 className="font-ui text-ui font-semibold">等待房聊天</h2>
            </div>
            <span className="font-mono text-micro text-content-muted">
              {messages.data?.items.length ?? 0} MSG
            </span>
          </div>
          <div className="h-[420px] overflow-y-auto px-4 py-4">
            {messages.isPending ? (
              <p className="text-ui text-content-muted">正在读取消息…</p>
            ) : null}
            {messages.data?.items.length === 0 ? (
              <p className="text-ui leading-6 text-content-muted">
                还没有消息。打个招呼，确认玩家都在线。
              </p>
            ) : null}
            <div className="grid gap-4">
              {messages.data?.items.map((message) => (
                <article key={message.message_id}>
                  <div className="flex items-baseline justify-between gap-3">
                    <p className="font-ui text-ui font-semibold">{message.sender.display_name}</p>
                    <time className="font-mono text-micro text-content-muted">
                      #{message.chat_seq}
                    </time>
                  </div>
                  <p className="mt-1 whitespace-pre-wrap break-words text-ui leading-6 text-content-secondary">
                    {message.text}
                  </p>
                </article>
              ))}
            </div>
          </div>
          <form
            className="border-t border-border-subtle p-3"
            onSubmit={(event) => {
              event.preventDefault();
              if (chatText.trim()) {
                sendMutation.mutate();
              }
            }}
          >
            <label className="sr-only" htmlFor="room-chat-input">
              聊天消息
            </label>
            <div className="flex items-end gap-2">
              <textarea
                className="min-h-20 flex-1 resize-none rounded-control border border-border-strong bg-transparent px-3 py-2 text-ui outline-none focus:border-action"
                id="room-chat-input"
                maxLength={4000}
                onChange={(event) => setChatText(event.target.value)}
                placeholder="输入消息，按发送同步给房间成员"
                value={chatText}
              />
              <button
                aria-label="发送消息"
                className="grid size-11 shrink-0 place-items-center rounded-control bg-action text-action-ink disabled:opacity-50"
                disabled={!chatText.trim() || sendMutation.isPending}
                type="submit"
              >
                <Send aria-hidden="true" className="size-4" />
              </button>
            </div>
          </form>
        </section>
      </div>

      {current.room.status === "in_game" ? (
        <p className="mt-6 border-l-2 border-state-warning pl-3 text-ui text-content-secondary">
          房间已经开局。如果页面没有自动进入游戏，请刷新等待服务器同步开局事件。
        </p>
      ) : null}

      {pendingHostAction ? (
        <div
          aria-labelledby="host-action-title"
          aria-modal="true"
          className="fixed inset-0 z-40 grid place-items-center bg-canvas/80 px-4 backdrop-blur-sm"
          role="dialog"
        >
          <section className="w-full max-w-md border border-border-strong bg-surface p-6 shadow-2xl">
            <p className="font-mono text-caption text-state-warning">HOST / CONFIRM</p>
            <h2 className="mt-3 font-narrative text-h3" id="host-action-title">
              {pendingHostAction.title}
            </h2>
            <p className="mt-3 text-ui leading-6 text-content-secondary">
              {pendingHostAction.detail}
            </p>
            <div className="mt-6 flex justify-end gap-3">
              <button
                className="min-h-10 rounded-control border border-border-subtle px-4 text-ui text-content-secondary"
                disabled={hostActionMutation.isPending}
                onClick={() => setPendingHostAction(null)}
                type="button"
              >
                取消
              </button>
              <button
                className="min-h-10 rounded-control bg-state-danger px-4 text-ui font-semibold text-white disabled:opacity-50"
                disabled={hostActionMutation.isPending}
                onClick={() => hostActionMutation.mutate(pendingHostAction)}
                type="button"
              >
                {hostActionMutation.isPending ? "正在执行…" : "确认"}
              </button>
            </div>
          </section>
        </div>
      ) : null}
    </main>
  );
}

function RoomMessage({ title, detail }: { title: string; detail: string }): React.JSX.Element {
  return (
    <main className="grid min-h-[calc(100vh-4rem)] place-items-center px-6">
      <section className="w-full max-w-lg border-l-2 border-border-strong pl-5">
        <p className="font-mono text-caption text-content-muted">ROOM / STATE</p>
        <h1 className="mt-3 font-narrative text-h2">{title}</h1>
        <p className="mt-3 text-ui leading-6 text-content-secondary">{detail}</p>
      </section>
    </main>
  );
}
