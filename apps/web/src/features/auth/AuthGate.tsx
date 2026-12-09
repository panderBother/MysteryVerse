import { Navigate, Outlet, useLocation } from "react-router-dom";

import { AppShell } from "../../components/AppShell";
import { isAuthenticationRequired, useSessionQuery } from "./api";

export function AuthGate(): React.JSX.Element {
  const location = useLocation();
  const session = useSessionQuery();

  if (session.isPending) {
    return (
      <main className="grid min-h-screen place-items-center bg-canvas text-content-primary">
        <div className="w-full max-w-sm border-l-2 border-action pl-5">
          <p className="font-mono text-caption text-content-muted">SESSION / VERIFYING</p>
          <p className="mt-2 font-narrative text-h3">正在验证登录状态</p>
        </div>
      </main>
    );
  }

  if (session.isError) {
    if (isAuthenticationRequired(session.error)) {
      return <Navigate replace state={{ from: location.pathname }} to="/login" />;
    }
    return (
      <main className="grid min-h-screen place-items-center bg-canvas px-6 text-content-primary">
        <section className="w-full max-w-lg border-l-2 border-state-danger pl-5">
          <p className="font-mono text-caption text-state-danger">SESSION / UNAVAILABLE</p>
          <h1 className="mt-2 font-narrative text-h2">无法连接游戏服务</h1>
          <p className="mt-3 text-ui text-content-secondary">
            请确认 Go API 与数据库已经启动，然后刷新页面。
          </p>
        </section>
      </main>
    );
  }

  return (
    <AppShell>
      <Outlet />
    </AppShell>
  );
}
