import { useMutation, useQueryClient } from "@tanstack/react-query";
import { History, House, LogOut, MoonStar, Sun } from "lucide-react";
import { type PropsWithChildren, useEffect } from "react";
import { Link, useLocation, useNavigate } from "react-router-dom";

import { logout, SESSION_QUERY_KEY, useSessionQuery } from "../features/auth/api";
import { useAppStore } from "../stores/app-store";

export function AppShell({ children }: PropsWithChildren): React.JSX.Element {
  const location = useLocation();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const session = useSessionQuery();
  const theme = useAppStore((state) => state.theme);
  const setTheme = useAppStore((state) => state.setTheme);
  const logoutMutation = useMutation({
    mutationFn: logout,
    onSettled: () => {
      queryClient.removeQueries({ queryKey: SESSION_QUERY_KEY });
      void navigate("/login", { replace: true });
    },
  });

  useEffect(() => {
    document.documentElement.dataset["theme"] = theme;
  }, [theme]);

  const nextTheme = theme === "archive" ? "paper" : "archive";

  return (
    <div className="min-h-screen bg-canvas text-content-primary">
      <header className="sticky top-0 z-20 border-b border-border-subtle bg-canvas/95 backdrop-blur">
        <div className="mx-auto flex min-h-16 max-w-7xl items-center justify-between gap-4 px-4 sm:px-6">
          <Link className="flex min-w-0 items-center gap-3" to="/">
            <span className="grid size-9 shrink-0 place-items-center rounded-control border border-border-strong font-mono text-ui">
              MV
            </span>
            <div className="min-w-0">
              <p className="truncate font-narrative text-h3">
                {typeof import.meta.env["VITE_APP_NAME"] === "string"
                  ? import.meta.env["VITE_APP_NAME"]
                  : "MysteryVerse"}
              </p>
              <p className="truncate font-mono text-micro text-content-muted">PLAYABLE / MVP</p>
            </div>
          </Link>

          <nav aria-label="主导航" className="flex items-center gap-2">
            <Link
              aria-current={location.pathname === "/" ? "page" : undefined}
              className="grid size-10 place-items-center rounded-control border border-border-subtle text-content-secondary hover:border-border-strong hover:text-content-primary"
              title="游戏大厅"
              to="/"
            >
              <House aria-hidden="true" className="size-4" />
            </Link>
            <Link
              aria-current={location.pathname.startsWith("/me/history") ? "page" : undefined}
              className="grid size-10 place-items-center rounded-control border border-border-subtle text-content-secondary hover:border-border-strong hover:text-content-primary"
              title="游戏历史"
              to="/me/history"
            >
              <History aria-hidden="true" className="size-4" />
            </Link>
            <button
              aria-label={nextTheme === "paper" ? "切换到明亮主题" : "切换到档案主题"}
              className="grid size-10 place-items-center rounded-control border border-border-subtle text-content-secondary hover:border-border-strong hover:text-content-primary"
              onClick={() => setTheme(nextTheme)}
              type="button"
            >
              {theme === "archive" ? (
                <Sun aria-hidden="true" className="size-4" />
              ) : (
                <MoonStar aria-hidden="true" className="size-4" />
              )}
            </button>
            <div className="hidden min-w-0 border-l border-border-subtle pl-3 sm:block">
              <p className="max-w-32 truncate font-ui text-ui">
                {session.data?.profile.nickname ?? "玩家"}
              </p>
              <p className="font-mono text-micro text-content-muted">
                {session.data?.user.public_no ?? "MV"}
              </p>
            </div>
            <button
              aria-label="退出登录"
              className="grid size-10 place-items-center rounded-control border border-border-subtle text-content-secondary hover:border-state-danger hover:text-state-danger disabled:opacity-50"
              disabled={logoutMutation.isPending}
              onClick={() => logoutMutation.mutate()}
              title="退出登录"
              type="button"
            >
              <LogOut aria-hidden="true" className="size-4" />
            </button>
          </nav>
        </div>
      </header>
      {children}
    </div>
  );
}
