import { readFileSync } from "node:fs";
import { resolve } from "node:path";

import { createFolioClient } from "@folio/shared/api";
import { FolioApiProvider } from "@folio/shared/query";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MotionConfig } from "motion/react";
import { createMemoryRouter, RouterProvider } from "react-router";
import { vi } from "vitest";

import { routes } from "../src/app/App";
import { AuthContext, type AuthState } from "../src/app/auth";
import { ThemeProvider } from "../src/app/theme";
import { ToastProvider } from "../src/components/ui";

/** A recorded API response from contract/api (Go TestAPIContractFixtures). */
export function fixture<T = Record<string, unknown>>(name: string): T {
  return JSON.parse(readFileSync(resolve(__dirname, "../../../contract/api", `${name}.json`), "utf8")) as T;
}

export const ME = fixture<{ user: { locale: string }; workspaces: { id: string }[] }>("me");
export const WS = ME.workspaces[0]!.id;
const W = `/api/v1/workspaces/${WS}`;

export interface Call {
  method: string;
  path: string;
  query: URLSearchParams;
  body: unknown;
}

type Reply = { status?: number; json?: unknown; text?: string; contentType?: string };
type Handler = (call: Call, match: RegExpMatchArray) => Reply;

/** Default routes: every view's GETs answered from fixtures. */
function defaults(): [string, RegExp, Handler][] {
  const ok = (name: string) => () => ({ json: fixture(name) });
  return [
    ["GET", /^\/api\/v1\/me$/, ok("me")],
    ["GET", new RegExp(`^${W}/categories$`), ok("categories")],
    ["GET", new RegExp(`^${W}/modifiers$`), ok("modifiers")],
    ["GET", new RegExp(`^${W}/ledger$`), ok("ledger")],
    ["GET", new RegExp(`^${W}/bills$`), ok("bill_page")],
    ["GET", new RegExp(`^${W}/bills/([^/]+)$`), (_c, m) => {
      const a = fixture<{ id: string }>("bill_items_split");
      const b = fixture<{ id: string }>("bill_overview_split");
      return m[1] === b.id ? { json: b } : m[1] === a.id ? { json: a } : { status: 404, json: { error: { code: "not_found", message: "bill not found" } } };
    }],
    ["GET", new RegExp(`^${W}/recurring/pending$`), ok("recurring_pending")],
    ["GET", new RegExp(`^${W}/recurring$`), ok("recurring_templates")],
    ["GET", new RegExp(`^${W}/analytics/overview$`), ok("analytics_overview")],
    ["GET", new RegExp(`^${W}/analytics/modifiers$`), ok("analytics_modifiers")],
    ["GET", new RegExp(`^${W}/analytics/item-inflation$`), ok("analytics_inflation")],
    ["GET", new RegExp(`^${W}/mappings/suggest$`), ok("suggestions")],
    ["GET", new RegExp(`^${W}/attachments/[^/]+/url$`), ok("signed_url")],
    ["GET", /^\/api\/v1\/fx\/rate$/, ok("fx_rate")],
  ];
}

/** A scripted API: overrides are matched before the defaults ("POST /path-regex"). */
export function fakeApi(overrides: Record<string, Handler> = {}) {
  const calls: Call[] = [];
  const table: [string, RegExp, Handler][] = [
    ...Object.entries(overrides).map(([k, h]): [string, RegExp, Handler] => {
      const [method, ...rest] = k.split(" ");
      return [method!, new RegExp(`^${rest.join(" ").replace("{W}", W)}$`), h];
    }),
    ...defaults(),
  ];
  const impl = async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    const url = new URL(String(input));
    const method = init?.method ?? "GET";
    const body = typeof init?.body === "string" ? JSON.parse(init.body) : init?.body ?? null;
    const call: Call = { method, path: url.pathname, query: url.searchParams, body };
    calls.push(call);
    for (const [m, re, h] of table) {
      const match = url.pathname.match(re);
      if (m === method && match) {
        const r = h(call, match);
        const status = r.status ?? 200;
        const text = r.text ?? JSON.stringify(r.json ?? {});
        return new Response(status === 204 ? null : text, { status, headers: { "Content-Type": r.contentType ?? "application/json" } });
      }
    }
    return new Response(JSON.stringify({ error: { code: "not_found", message: `no fake route for ${method} ${url.pathname}` } }), { status: 404, headers: { "Content-Type": "application/json" } });
  };
  return { fetch: vi.fn(impl) as unknown as typeof fetch, calls };
}

export function renderApp(path: string, api = fakeApi()) {
  const auth: AuthState = {
    user: null,
    getAccessToken: async () => "test-token",
    signIn: vi.fn(async () => {}),
    signOut: vi.fn(async () => {}),
    forget: vi.fn(async () => {}),
  };
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: 60_000 }, mutations: { retry: false } } });
  const client = createFolioClient({ baseUrl: "http://api.test", getAccessToken: () => "test-token", fetch: api.fetch });
  const router = createMemoryRouter(routes, { initialEntries: [path] });
  const user = userEvent.setup();
  const view = render(
    <ThemeProvider>
      <AuthContext.Provider value={auth}>
        <QueryClientProvider client={queryClient}>
          <FolioApiProvider client={client}>
            <ToastProvider>
              {/* happy-dom's Web Animations reject on cancel; tests don't need tweening. */}
              <MotionConfig skipAnimations>
                <RouterProvider router={router} />
              </MotionConfig>
            </ToastProvider>
          </FolioApiProvider>
        </QueryClientProvider>
      </AuthContext.Provider>
    </ThemeProvider>,
  );
  return { ...view, router, api, auth, user, queryClient };
}

export const calls = (api: ReturnType<typeof fakeApi>, method: string, pathRe: RegExp) => api.calls.filter((c) => c.method === method && pathRe.test(c.path));
