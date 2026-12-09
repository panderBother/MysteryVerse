import { useMutation, useQuery } from "@tanstack/react-query";
import { ArrowRight, LogIn } from "lucide-react";
import { useState } from "react";
import { useNavigate, useParams } from "react-router-dom";

import { isAuthenticationRequired, useSessionQuery } from "../../features/auth/api";
import { resolveInvitation } from "../../features/invitation/api";
import { joinRoom } from "../../features/room/api";
import type { RoomJoinRequest } from "../../generated/contracts";
import { toAppError } from "../../lib/errors";

export function InvitePage(): React.JSX.Element {
  const { token = "" } = useParams();
  const navigate = useNavigate();
  const [password, setPassword] = useState("");
  const [actionError, setActionError] = useState<string | null>(null);
  const session = useSessionQuery();

  const invitation = useQuery({
    queryKey: ["invitation", token],
    queryFn: () => resolveInvitation({ invitation_token: token }),
    enabled: token.length > 0,
    retry: false,
  });

  const joinMutation = useMutation({
    mutationFn: () => {
      const current = invitation.data;
      if (!current) {
        throw new Error("Invitation is unavailable.");
      }
      const input: RoomJoinRequest = { invitation_token: token };
      if (current.requires_password) {
        input.password = password;
      }
      return joinRoom(current.room_id, input);
    },
    onMutate: () => setActionError(null),
    onSuccess: (result) => {
      void navigate(`/rooms/${result.room_projection.id}`, { replace: true });
    },
    onError: (error) => setActionError(toAppError(error).message),
  });

  if (token.length === 0) {
    return (
      <InviteMessage
        title="邀请链接无效"
        detail="请向房主重新获取邀请链接。"
        code="INVITATION / INVALID"
      />
    );
  }

  const sessionError = session.isError ? toAppError(session.error) : null;
  const requiresLogin =
    session.isError && sessionError !== null && isAuthenticationRequired(sessionError);
  const invitationError = invitation.isError ? toAppError(invitation.error) : null;

  return (
    <main className="grid min-h-screen place-items-center bg-canvas px-6 py-10 text-content-primary">
      <section className="w-full max-w-xl border border-border-subtle bg-surface p-8">
        <p className="font-mono text-caption text-content-muted">INVITE / JOIN</p>
        <h1 className="mt-3 font-narrative text-h2">
          {invitation.data ? invitation.data.room_title : "房间邀请"}
        </h1>

        {invitation.isPending ? (
          <p className="mt-6 text-ui text-content-secondary" role="status">
            正在验证邀请…
          </p>
        ) : null}

        {invitationError ? (
          <p
            className="mt-6 border-l-2 border-state-danger pl-3 text-ui leading-6 text-state-danger"
            role="alert"
          >
            {describeInvitationError(invitationError)}
          </p>
        ) : null}

        {invitation.data ? (
          <div className="mt-6 space-y-5">
            <dl className="grid gap-3 text-ui">
              <div className="flex justify-between gap-4 border-b border-border-subtle pb-2">
                <dt className="text-content-secondary">剧本</dt>
                <dd className="truncate font-semibold">{invitation.data.script_title}</dd>
              </div>
              <div className="flex justify-between gap-4 border-b border-border-subtle pb-2">
                <dt className="text-content-secondary">人数</dt>
                <dd className="font-semibold">
                  {invitation.data.player_count} / {invitation.data.capacity.max}
                </dd>
              </div>
              <div className="flex justify-between gap-4">
                <dt className="text-content-secondary">房间状态</dt>
                <dd className="font-mono text-caption uppercase">{invitation.data.room_status}</dd>
              </div>
            </dl>

            {requiresLogin ? (
              <button
                className="inline-flex min-h-11 w-full items-center justify-center gap-2 rounded-control bg-action px-4 text-ui font-semibold text-action-ink"
                onClick={() => {
                  void navigate("/login", {
                    replace: true,
                    state: { from: `/invite/${token}` },
                  });
                }}
                type="button"
              >
                <LogIn aria-hidden="true" className="size-4" />
                登录或注册后加入
              </button>
            ) : invitation.data.joinable ? (
              <form
                className="space-y-4"
                onSubmit={(event) => {
                  event.preventDefault();
                  joinMutation.mutate();
                }}
              >
                {invitation.data.requires_password ? (
                  <div>
                    <label
                      className="mb-1 block text-ui text-content-secondary"
                      htmlFor="invite-password"
                    >
                      房间密码
                    </label>
                    <input
                      autoComplete="current-password"
                      className="min-h-11 w-full rounded-control border border-border-subtle bg-transparent px-3 text-ui outline-none focus:border-action"
                      id="invite-password"
                      maxLength={64}
                      onChange={(event) => setPassword(event.target.value)}
                      required
                      type="password"
                      value={password}
                    />
                  </div>
                ) : null}
                <button
                  className="inline-flex min-h-11 w-full items-center justify-center gap-2 rounded-control bg-action px-4 text-ui font-semibold text-action-ink disabled:opacity-50"
                  disabled={joinMutation.isPending}
                  type="submit"
                >
                  <ArrowRight aria-hidden="true" className="size-4" />
                  {joinMutation.isPending ? "正在加入…" : "确认加入"}
                </button>
              </form>
            ) : (
              <p className="border-l-2 border-state-warning pl-3 text-ui text-state-warning">
                当前邀请有效，但房间暂时无法加入。
              </p>
            )}
          </div>
        ) : null}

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

function InviteMessage({
  title,
  detail,
  code,
}: {
  title: string;
  detail: string;
  code: string;
}): React.JSX.Element {
  return (
    <main className="grid min-h-screen place-items-center bg-canvas px-6 text-content-primary">
      <section className="w-full max-w-lg border-l-2 border-border-strong pl-5">
        <p className="font-mono text-caption text-content-muted">{code}</p>
        <h1 className="mt-3 font-narrative text-h2">{title}</h1>
        <p className="mt-3 text-ui leading-6 text-content-secondary">{detail}</p>
      </section>
    </main>
  );
}

function describeInvitationError(error: { code: string; message: string }): string {
  switch (error.code) {
    case "INVITATION_EXPIRED":
      return "邀请已过期或已用完。请向房主重新获取。";
    case "ROOM_CLOSED":
      return "房间已关闭或已过期。";
    case "ROOM_NOT_WAITING":
      return "房间已经进入游戏，无法通过邀请加入。";
    case "ROOM_FULL":
      return "房间座位已满。";
    case "INVITATION_INVALID":
      return "邀请无效，或你没有被授权使用该邀请。";
    default:
      return error.message;
  }
}
