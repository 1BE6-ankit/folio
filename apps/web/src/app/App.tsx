import { createFolioClient, isFolioApiError, type FolioClient } from "@folio/shared/api";
import { FolioApiProvider } from "@folio/shared/query";
import { MutationCache, QueryCache, QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MotionConfig } from "motion/react";
import { lazy, useMemo, useState, type ReactNode } from "react";
import { createBrowserRouter, RouterProvider, type RouteObject } from "react-router";

import { Button, ToastProvider } from "../components/ui";
import { FullPageMessage, shouldRedirectOnUnauthorized, useAuth } from "./auth";
import type { FolioConfig } from "./config";
import { NotFound, RootRedirect, RouteError, WorkspaceLayout } from "./Shell";

const Dashboard = lazy(() => import("../features/dashboard/Dashboard"));
const Ledger = lazy(() => import("../features/ledger/Ledger"));
const Capture = lazy(() => import("../features/capture/Capture"));
const BillPage = lazy(() => import("../features/capture/BillPage"));
const Analytics = lazy(() => import("../features/analytics/Analytics"));
const Manage = lazy(() => import("../features/manage/Manage"));
const Settings = lazy(() => import("../features/settings/Settings"));

export const routes: RouteObject[] = [
  { path: "/", element: <RootRedirect />, errorElement: <RouteError /> },
  { path: "/callback", element: <RootRedirect />, errorElement: <RouteError /> },
  {
    path: "/w/:wid",
    element: <WorkspaceLayout />,
    errorElement: <RouteError />,
    children: [
      { index: true, element: <Dashboard /> },
      { path: "ledger", element: <Ledger /> },
      { path: "capture", element: <Capture /> },
      { path: "bills/:billId", element: <BillPage /> },
      { path: "analytics", element: <Analytics /> },
      { path: "manage", element: <Manage /> },
      { path: "settings", element: <Settings /> },
    ],
  },
  { path: "*", element: <NotFound /> },
];

/** Query defaults: retry transient failures only (never 4xx). */
export function createQueryClient(onGone: () => void): QueryClient {
  const onError = (e: unknown) => {
    if (isFolioApiError(e) && e.status === 410) onGone();
  };
  return new QueryClient({
    queryCache: new QueryCache({ onError }),
    mutationCache: new MutationCache({ onError }),
    defaultOptions: {
      queries: {
        staleTime: 30_000,
        retry: (n, e) => !(isFolioApiError(e) && e.status >= 400 && e.status < 500) && n < 2,
        refetchOnWindowFocus: true,
      },
      mutations: { retry: false },
    },
  });
}

/** API client + query cache bound to the signed-in user. */
export function ApiRoot({ config, children }: { config: FolioConfig; children?: ReactNode }) {
  const auth = useAuth();
  const [gone, setGone] = useState(false);
  const [authFailed, setAuthFailed] = useState(false);
  const [queryClient] = useState(() => createQueryClient(() => setGone(true)));
  const client: FolioClient = useMemo(
    () =>
      createFolioClient({
        baseUrl: config.apiBaseUrl || window.location.origin,
        getAccessToken: auth.getAccessToken,
        onUnauthorized: () => {
          if (shouldRedirectOnUnauthorized()) void auth.signIn();
          else setAuthFailed(true);
        },
      }),
    [auth, config.apiBaseUrl],
  );
  const [router] = useState(() => createBrowserRouter(routes));

  if (gone)
    return (
      <FullPageMessage title="This account was erased" body="All its data has been deleted. Sign in again to start a fresh account.">
        <Button variant="primary" className="mt-6" onClick={() => void auth.forget().then(() => auth.signOut())}>
          Sign out
        </Button>
      </FullPageMessage>
    );
  if (authFailed)
    return (
      <FullPageMessage title="Your session is not accepted" body="The API rejected your sign-in. Sign out and sign in again; if it keeps happening, the server's Keycloak settings may not match this app.">
        <Button variant="primary" className="mt-6" onClick={() => void auth.signOut()}>
          Sign out
        </Button>
      </FullPageMessage>
    );
  return (
    <QueryClientProvider client={queryClient}>
      <FolioApiProvider client={client}>
        <MotionConfig reducedMotion="user">
          <ToastProvider>{children ?? <RouterProvider router={router} />}</ToastProvider>
        </MotionConfig>
      </FolioApiProvider>
    </QueryClientProvider>
  );
}
