import { useMe } from "@folio/shared/query";
import clsx from "clsx";
import { BarChart3, FolderTree, Home, LogOut, Plus, ScrollText, Settings } from "lucide-react";
import { Suspense, useEffect } from "react";
import { isRouteErrorResponse, Navigate, NavLink, Outlet, useLocation, useNavigate, useParams, useRouteError } from "react-router";

import { Logo } from "../components/Logo";
import { Select, Spinner } from "../components/ui";
import { useAuth } from "./auth";
import { errorMessage } from "./errors";
import { FullPageMessage } from "./auth";
import { LAST_WORKSPACE_KEY, WorkspaceProvider } from "./workspace";

const NAV = [
  { to: "", label: "Home", icon: Home, end: true },
  { to: "ledger", label: "Ledger", icon: ScrollText },
  { to: "capture", label: "Capture", icon: Plus },
  { to: "analytics", label: "Insights", icon: BarChart3 },
  { to: "manage", label: "Manage", icon: FolderTree },
  { to: "settings", label: "Settings", icon: Settings },
] as const;

/** "/" → the last used (or first) workspace. */
export function RootRedirect() {
  const me = useMe();
  if (me.isLoading) return <FullPageMessage title="Loading your workspace…" busy />;
  if (me.error) return <FullPageMessage title="Folio could not load your profile" body={errorMessage(me.error)} />;
  const ws = me.data!.workspaces;
  const last = localStorage.getItem(LAST_WORKSPACE_KEY);
  const target = ws.find((w) => w.id === last) ?? ws[0];
  if (!target) return <FullPageMessage title="No workspace" body="Your account has no workspace yet." />;
  return <Navigate to={`/w/${target.id}`} replace />;
}

export function WorkspaceLayout() {
  const { wid = "" } = useParams();
  const me = useMe();
  const { signOut } = useAuth();
  const navigate = useNavigate();
  const location = useLocation();

  useEffect(() => {
    if (wid) localStorage.setItem(LAST_WORKSPACE_KEY, wid);
  }, [wid]);
  useEffect(() => {
    window.scrollTo(0, 0);
  }, [location.pathname]);

  if (me.isLoading) return <FullPageMessage title="Loading…" busy />;
  if (me.error) return <FullPageMessage title="Folio could not load your profile" body={errorMessage(me.error)} />;
  const { user, workspaces } = me.data!;
  const workspace = workspaces.find((w) => w.id === wid);
  if (!workspace) return <Navigate to="/" replace />;

  const base = `/w/${wid}`;
  return (
    <WorkspaceProvider value={{ wid, workspace, workspaces, user, locale: user.locale }}>
      <div className="min-h-full lg:grid lg:grid-cols-[232px_1fr]">
        {/* Desktop sidebar */}
        <aside className="sticky top-0 hidden h-dvh flex-col border-r border-hairline px-3 py-5 lg:flex">
          <div className="mb-6 px-3">
            <Logo />
          </div>
          {workspaces.length > 1 && (
            <Select aria-label="Workspace" value={wid} onChange={(e) => navigate(`/w/${e.target.value}`)} className="mb-4 h-9">
              {workspaces.map((w) => (
                <option key={w.id} value={w.id}>
                  {w.name}
                </option>
              ))}
            </Select>
          )}
          <nav aria-label="Main" className="flex flex-col gap-0.5">
            {NAV.map((n) => (
              <NavLink
                key={n.to}
                to={n.to ? `${base}/${n.to}` : base}
                end={"end" in n}
                className={({ isActive }) =>
                  clsx(
                    "flex h-10 items-center gap-3 rounded-xl px-3 text-sm font-medium transition-colors",
                    isActive ? "bg-surface text-fg" : "text-muted hover:text-fg",
                    n.to === "capture" && !isActive && "text-fg",
                  )
                }
              >
                <n.icon className={clsx("size-[18px]", n.to === "capture" && "rounded-md bg-positive p-0.5 text-black")} aria-hidden />
                {n.label}
              </NavLink>
            ))}
          </nav>
          <div className="mt-auto border-t border-hairline px-3 pt-4">
            <p className="truncate text-sm font-medium">{user.display_name ?? user.email}</p>
            <p className="truncate text-xs text-faint">{workspace.name}</p>
            <button onClick={() => void signOut()} className="mt-3 inline-flex items-center gap-2 text-[13px] text-muted hover:text-fg">
              <LogOut className="size-4" /> Sign out
            </button>
          </div>
        </aside>

        <div className="min-w-0">
          {/* Mobile top bar */}
          <div className="sticky top-0 z-30 flex h-14 items-center justify-between border-b border-hairline bg-bg/85 px-4 backdrop-blur-xl lg:hidden">
            <Logo />
            <NavLink to={`${base}/settings`} aria-label="Settings" className="grid size-9 place-items-center rounded-full bg-surface text-sm font-semibold">
              {(user.display_name ?? user.email).slice(0, 1).toUpperCase()}
            </NavLink>
          </div>
          <main className="mx-auto w-full max-w-6xl px-4 pt-6 pb-28 sm:px-6 lg:px-10 lg:pt-10 lg:pb-16">
            <Suspense
              fallback={
                <div className="grid h-64 place-items-center text-muted">
                  <Spinner label="Loading" />
                </div>
              }
            >
              <Outlet />
            </Suspense>
          </main>
        </div>

        {/* Mobile tab bar */}
        <nav aria-label="Main" className="fixed inset-x-0 bottom-0 z-30 border-t border-hairline bg-bg/90 pb-[env(safe-area-inset-bottom)] backdrop-blur-xl lg:hidden">
          <div className="mx-auto grid h-16 max-w-md grid-cols-5">
            {NAV.filter((n) => n.to !== "settings").map((n) => (
              <NavLink
                key={n.to}
                to={n.to ? `${base}/${n.to}` : base}
                end={"end" in n}
                aria-label={n.label}
                className={({ isActive }) => clsx("flex flex-col items-center justify-center gap-1 text-[11px] font-medium", isActive ? "text-fg" : "text-faint")}
              >
                {n.to === "capture" ? (
                  <span className="grid size-11 place-items-center rounded-full bg-positive text-black shadow-lg shadow-positive/20">
                    <Plus className="size-6" aria-hidden />
                  </span>
                ) : (
                  <>
                    <n.icon className="size-5" aria-hidden />
                    {n.label}
                  </>
                )}
              </NavLink>
            ))}
          </div>
        </nav>
      </div>
    </WorkspaceProvider>
  );
}

export function NotFound() {
  return (
    <FullPageMessage title="Page not found" body="This page does not exist.">
      <NavLink to="/" className="mt-6 rounded-full bg-fg px-5 py-2.5 text-sm font-semibold text-bg">
        Go home
      </NavLink>
    </FullPageMessage>
  );
}

/** Route error boundary: a render error or a stale lazy chunk after a redeploy. */
export function RouteError() {
  const error = useRouteError();
  const notFound = isRouteErrorResponse(error) && error.status === 404;
  return (
    <FullPageMessage
      title={notFound ? "Page not found" : "Something went wrong"}
      body={notFound ? "This page does not exist." : "Folio hit an unexpected error. Reloading usually fixes it (for example after an update)."}
    >
      <div className="mt-6 flex gap-2">
        <button className="rounded-full bg-fg px-5 py-2.5 text-sm font-semibold text-bg" onClick={() => window.location.reload()}>
          Reload
        </button>
        <a href="/" className="rounded-full bg-surface px-5 py-2.5 text-sm font-semibold">
          Home
        </a>
      </div>
    </FullPageMessage>
  );
}
