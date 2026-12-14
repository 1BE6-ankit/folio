import { readFileSync } from "node:fs";
import { resolve } from "node:path";

/** Loads a recorded API response from contract/api. */
export function fixture(name: string): unknown {
  return JSON.parse(readFileSync(resolve(__dirname, "../../../contract/api", `${name}.json`), "utf8"));
}

export interface Call {
  url: string;
  method: string;
  headers: Record<string, string>;
  body: unknown;
}

/** A scripted fetch: routes "METHOD path" (path without query) to responses. */
export function fakeFetch(routes: Record<string, (call: Call) => { status?: number; json?: unknown; text?: string; headers?: Record<string, string> }>) {
  const calls: Call[] = [];
  const impl = async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    const url = String(input);
    const method = init?.method ?? "GET";
    const headers = Object.fromEntries(Object.entries((init?.headers ?? {}) as Record<string, string>));
    const call: Call = { url, method, headers, body: init?.body };
    calls.push(call);
    const path = new URL(url).pathname;
    const route = routes[`${method} ${path}`];
    if (!route) return new Response(JSON.stringify({ error: { code: "not_found", message: "route not found" } }), { status: 404 });
    const r = route(call);
    const status = r.status ?? 200;
    const body = status === 204 ? null : r.text ?? JSON.stringify(r.json ?? {});
    return new Response(body, { status, headers: { "Content-Type": "application/json", ...(r.headers ?? {}) } });
  };
  return { fetch: impl as typeof fetch, calls };
}
