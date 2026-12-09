import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ArrowRight, UserPlus } from "lucide-react";
import { useState } from "react";
import { useLocation, useNavigate } from "react-router-dom";

import type { AuthLoginRequest, AuthRegisterRequest } from "../../generated/contracts";
import type { AuthSessionResponse } from "../../generated/contracts";
import { login, register, SESSION_QUERY_KEY } from "../../features/auth/api";
import { toAppError } from "../../lib/errors";

const TERMS_VERSION = "2026-11";
const PRIVACY_VERSION = "2026-11";

type AuthMode = "login" | "register";

function getRedirectPath(state: unknown): string {
  if (
    typeof state === "object" &&
    state !== null &&
    "from" in state &&
    typeof state.from === "string" &&
    state.from.startsWith("/")
  ) {
    return state.from;
  }
  return "/";
}

function getTrimmedFormValue(form: FormData, name: string): string {
  const value = form.get(name);
  return typeof value === "string" ? value.trim() : "";
}

export function AuthPage(): React.JSX.Element {
  const [mode, setMode] = useState<AuthMode>("login");
  const [formError, setFormError] = useState<string | null>(null);
  const navigate = useNavigate();
  const location = useLocation();
  const queryClient = useQueryClient();
  const redirectPath = getRedirectPath(location.state);

  async function completeAuthentication(result: AuthSessionResponse): Promise<void> {
    queryClient.setQueryData(SESSION_QUERY_KEY, {
      user: result.user,
      profile: result.profile,
      privacy: {
        history_visibility: "private",
        online_visibility: "friends",
        profile_visibility: "public",
        friend_request_policy: "friends_of_friends",
      },
      statistics: {
        games_started: 0,
        games_completed: 0,
        games_won: 0,
        script_murder_games: 0,
        werewolf_games: 0,
        rpg_games: 0,
        experience: 0,
        level: 1,
      },
      capabilities: [],
    });
    await queryClient.invalidateQueries({ queryKey: SESSION_QUERY_KEY });
    void navigate(redirectPath, { replace: true });
  }

  const loginMutation = useMutation({
    mutationFn: login,
    onMutate: () => setFormError(null),
    onSuccess: completeAuthentication,
    onError: (error) => setFormError(toAppError(error).message),
  });
  const registerMutation = useMutation({
    mutationFn: register,
    onMutate: () => setFormError(null),
    onSuccess: completeAuthentication,
    onError: (error) => setFormError(toAppError(error).message),
  });
  const pending = loginMutation.isPending || registerMutation.isPending;

  return (
    <main className="grid min-h-[calc(100vh-4rem)] bg-canvas lg:grid-cols-[minmax(0,1fr)_480px]">
      <section className="flex min-h-[320px] flex-col justify-between border-b border-border-subtle px-6 py-10 sm:px-10 lg:border-b-0 lg:border-r lg:px-14 lg:py-14">
        <div>
          <p className="font-mono text-caption tracking-[0.16em] text-action">CASE FILE / ACCESS</p>
          <h1 className="mt-5 max-w-2xl font-narrative text-[clamp(2.25rem,5vw,4.5rem)] leading-[1.04]">
            进入谜境，
            <br />
            和真实玩家开始一局推理。
          </h1>
          <p className="mt-6 max-w-xl text-body leading-7 text-content-secondary">
            当前版本使用确定性 Go 游戏引擎和预置内容，不依赖 AI DM、外部模型或生产密钥。
          </p>
        </div>
        <div className="mt-12 grid max-w-xl grid-cols-3 gap-4 border-t border-border-subtle pt-5">
          {[
            ["01", "注册或登录"],
            ["02", "开房与邀请"],
            ["03", "完成一局游戏"],
          ].map(([index, label]) => (
            <div key={index}>
              <p className="font-mono text-caption text-content-muted">{index}</p>
              <p className="mt-2 text-ui text-content-secondary">{label}</p>
            </div>
          ))}
        </div>
      </section>

      <section className="flex items-center px-5 py-10 sm:px-10">
        <div className="mx-auto w-full max-w-sm">
          <div className="grid grid-cols-2 border-b border-border-subtle">
            <button
              aria-pressed={mode === "login"}
              className={`min-h-11 border-b-2 px-4 text-ui font-semibold ${
                mode === "login"
                  ? "border-action text-content-primary"
                  : "border-transparent text-content-muted"
              }`}
              onClick={() => {
                setMode("login");
                setFormError(null);
              }}
              type="button"
            >
              登录
            </button>
            <button
              aria-pressed={mode === "register"}
              className={`min-h-11 border-b-2 px-4 text-ui font-semibold ${
                mode === "register"
                  ? "border-action text-content-primary"
                  : "border-transparent text-content-muted"
              }`}
              onClick={() => {
                setMode("register");
                setFormError(null);
              }}
              type="button"
            >
              注册
            </button>
          </div>

          {mode === "login" ? (
            <form
              className="mt-8 grid gap-5"
              onSubmit={(event) => {
                event.preventDefault();
                const form = new FormData(event.currentTarget);
                const input: AuthLoginRequest = {
                  provider: "email",
                  identifier: getTrimmedFormValue(form, "identifier"),
                  password: getTrimmedFormValue(form, "password"),
                  remember_device: form.get("remember_device") === "on",
                };
                loginMutation.mutate(input);
              }}
            >
              <label className="grid gap-2 text-ui">
                <span className="text-content-secondary">邮箱</span>
                <input
                  autoComplete="email"
                  className="min-h-11 rounded-control border border-border-strong bg-transparent px-3 text-content-primary outline-none focus:border-action"
                  name="identifier"
                  required
                  type="email"
                />
              </label>
              <label className="grid gap-2 text-ui">
                <span className="text-content-secondary">密码</span>
                <input
                  autoComplete="current-password"
                  className="min-h-11 rounded-control border border-border-strong bg-transparent px-3 text-content-primary outline-none focus:border-action"
                  minLength={8}
                  name="password"
                  required
                  type="password"
                />
              </label>
              <label className="flex items-center gap-3 text-ui text-content-secondary">
                <input
                  className="size-4 accent-[rgb(var(--mv-action-primary))]"
                  name="remember_device"
                  type="checkbox"
                />
                在这台设备上保持登录
              </label>
              <button
                className="inline-flex min-h-11 items-center justify-center gap-2 rounded-control bg-action px-4 font-ui text-ui font-semibold text-action-ink disabled:opacity-50"
                disabled={pending}
                type="submit"
              >
                {pending ? "正在进入…" : "进入游戏大厅"}
                <ArrowRight aria-hidden="true" className="size-4" />
              </button>
            </form>
          ) : (
            <form
              className="mt-8 grid gap-5"
              onSubmit={(event) => {
                event.preventDefault();
                const form = new FormData(event.currentTarget);
                const input: AuthRegisterRequest = {
                  provider: "email",
                  identifier: getTrimmedFormValue(form, "identifier"),
                  password: getTrimmedFormValue(form, "password"),
                  nickname: getTrimmedFormValue(form, "nickname"),
                  terms_version: TERMS_VERSION,
                  privacy_version: PRIVACY_VERSION,
                };
                registerMutation.mutate(input);
              }}
            >
              <label className="grid gap-2 text-ui">
                <span className="text-content-secondary">玩家昵称</span>
                <input
                  autoComplete="nickname"
                  className="min-h-11 rounded-control border border-border-strong bg-transparent px-3 text-content-primary outline-none focus:border-action"
                  maxLength={32}
                  name="nickname"
                  required
                />
              </label>
              <label className="grid gap-2 text-ui">
                <span className="text-content-secondary">邮箱</span>
                <input
                  autoComplete="email"
                  className="min-h-11 rounded-control border border-border-strong bg-transparent px-3 text-content-primary outline-none focus:border-action"
                  name="identifier"
                  required
                  type="email"
                />
              </label>
              <label className="grid gap-2 text-ui">
                <span className="text-content-secondary">密码</span>
                <input
                  autoComplete="new-password"
                  className="min-h-11 rounded-control border border-border-strong bg-transparent px-3 text-content-primary outline-none focus:border-action"
                  minLength={8}
                  name="password"
                  required
                  type="password"
                />
              </label>
              <label className="flex items-start gap-3 text-ui leading-6 text-content-secondary">
                <input
                  className="mt-1 size-4 shrink-0 accent-[rgb(var(--mv-action-primary))]"
                  name="accept_terms"
                  required
                  type="checkbox"
                />
                我同意服务条款与隐私说明（版本 {TERMS_VERSION}）。
              </label>
              <button
                className="inline-flex min-h-11 items-center justify-center gap-2 rounded-control bg-action px-4 font-ui text-ui font-semibold text-action-ink disabled:opacity-50"
                disabled={pending}
                type="submit"
              >
                {pending ? "正在创建账号…" : "创建账号并进入"}
                <UserPlus aria-hidden="true" className="size-4" />
              </button>
            </form>
          )}

          {formError ? (
            <p
              className="mt-5 border-l-2 border-state-danger pl-3 text-ui text-state-danger"
              role="alert"
            >
              {formError}
            </p>
          ) : null}
        </div>
      </section>
    </main>
  );
}
