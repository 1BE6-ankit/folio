import { readFileSync } from "node:fs";
import { resolve } from "node:path";

import { createFolioClient } from "@folio/shared/api";
import { FolioApiProvider } from "@folio/shared/query";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render } from "@testing-library/react-native";
import type { ReactElement } from "react";
import { GestureHandlerRootView } from "react-native-gesture-handler";
import { SafeAreaProvider } from "react-native-safe-area-context";

import { AuthContext, type AuthState } from "../src/lib/auth";
import { ThemeProvider, type ThemePreference } from "../src/lib/theme";
import { WorkspaceProvider } from "../src/lib/workspace";
import { ToastProvider } from "../src/ui/Toast";

export function fixture<T = Record<string, unknown>>(name: string): T {
  return JSON.parse(readFileSync(resolve(__dirname, "../../../contract/api", `${name}.json`), "utf8")) as T;
}

type Me = { user: { locale: string } & Record<string, unknown>; workspaces: ({ id: string; base_currency: string } & Record<string, unknown>)[] };
export const ME = fixture<Me>("me");
export const WS = ME.workspaces[0]!.id;
const W = `/api/v1/workspaces/${WS}`;

export interface Call {
  method: string;
  path: string;
  query: URLSearchParams;
  body: unknown;
}
type Reply = { status?: number; json?: unknown };
type Handler = (call: Call, match: RegExpMatchArray) => Reply;

function defaults(): [string, RegExp, Handler][] {
  const ok = (name: string) => () => ({ json: fixture(name) });
  return [
    ["GET", /^\/api\/v1\/me$/, ok("me")],
    ["GET", new RegExp(`^${W}/categories$`), ok("categories")],
    ["GET", new RegExp(`^${W}/modifiers$`), ok("modifiers")],
    ["GET", new RegExp(`^${W}/ledger$`), ok("ledger")],
    ["GET", new RegExp(`^${W}/bills$`), ok("bill_page")],
    ["GET", new RegExp(`^${W}/bills/([^/]+)$`), (_c, m) => {
      for (const n of ["bill_items_split", "bill_overview_split"]) {
        const b = fixture<{ id: string }>(n);
        if (b.id === m[1]) return { json: b };
      }
      return { status: 404, json: { error: { code: "not_found", message: "bill not found" } } };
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

/** Scripted API backed by the recorded contract/api fixtures ("METHOD path-regex" overrides first). */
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
    const body = typeof init?.body === "string" ? JSON.parse(init.body) : (init?.body ?? null);
    const call: Call = { method, path: url.pathname, query: url.searchParams, body };
    calls.push(call);
    for (const [m, re, h] of table) {
      const match = url.pathname.match(re);
      if (m === method && match) {
        const r = h(call, match);
        const status = r.status ?? 200;
        return new Response(status === 204 ? null : JSON.stringify(r.json ?? {}), { status, headers: { "Content-Type": "application/json" } });
      }
    }
    return new Response(JSON.stringify({ error: { code: "not_found", message: `no fake route for ${method} ${url.pathname}` } }), { status: 404, headers: { "Content-Type": "application/json" } });
  };
  return { fetch: impl as typeof fetch, calls };
}

export const calls = (api: ReturnType<typeof fakeApi>, method: string, re: RegExp) => api.calls.filter((c) => c.method === method && re.test(c.path));

const metrics = { frame: { x: 0, y: 0, width: 390, height: 844 }, insets: { top: 47, left: 0, right: 0, bottom: 34 } };

export async function renderScreen(ui: ReactElement, o: { api?: ReturnType<typeof fakeApi>; theme?: ThemePreference; locale?: string } = {}) {
  const api = o.api ?? fakeApi();
  const auth: AuthState = { status: "signedIn", error: null, signIn: jest.fn(async () => {}), signOut: jest.fn(async () => {}), forget: jest.fn(async () => {}), invalidate: jest.fn(), getAccessToken: async () => "test-token" };
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false, staleTime: 60_000, gcTime: Infinity }, mutations: { retry: false } } });
  const client = createFolioClient({ baseUrl: "http://api.test", getAccessToken: () => "test-token", fetch: api.fetch });
  const ws = ME.workspaces[0]!;
  const utils = await render(
    <GestureHandlerRootView style={{ flex: 1 }}>
      <SafeAreaProvider initialMetrics={metrics}>
        <ThemeProvider initial={o.theme ?? "dark"}>
          <AuthContext.Provider value={auth}>
            <QueryClientProvider client={qc}>
              <FolioApiProvider client={client}>
                <WorkspaceProvider value={{ wid: WS, workspace: ws as never, workspaces: ME.workspaces as never, user: ME.user as never, locale: o.locale ?? ME.user.locale }}>
                  <ToastProvider>{ui}</ToastProvider>
                </WorkspaceProvider>
              </FolioApiProvider>
            </QueryClientProvider>
          </AuthContext.Provider>
        </ThemeProvider>
      </SafeAreaProvider>
    </GestureHandlerRootView>,
  );
  return { ...utils, api, auth, qc };
}
