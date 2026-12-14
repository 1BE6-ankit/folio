import { describe, expect, it } from "vitest";

import { createFolioClient, createSSEParser, StreamingUnsupportedError, subscribeScan, xhrTransport, type SSEEvent, type SSETransport } from "../src/api";
import { fakeFetch, fixture } from "./helpers";

const WS = "11111111-1111-4111-8111-111111111111";

describe("SSE parser", () => {
  const stream =
    "retry: 3000\r\n\r\n: keep-alive\n\nid: 1\nevent: status\ndata: {\"a\":1}\n\nid: 2\r\nevent: completed\r\ndata: line1\r\ndata: line2\r\n\r\n" +
    "data: default event\n\nevent: incomplete\ndata: never dispatched";
  const expected: SSEEvent[] = [
    { event: "status", data: '{"a":1}', id: "1" },
    { event: "completed", data: "line1\nline2", id: "2" },
    { event: "message", data: "default event", id: "2" },
  ];

  it("parses events, comments, CRLF, multi-line data and retry", () => {
    const got: SSEEvent[] = [];
    const retries: number[] = [];
    const p = createSSEParser((e) => got.push(e), (ms) => retries.push(ms));
    p.push(stream);
    p.end();
    expect(got).toEqual(expected);
    expect(retries).toEqual([3000]);
  });

  it("is independent of how the stream is chunked (randomized splits)", () => {
    for (let trial = 0; trial < 300; trial++) {
      const got: SSEEvent[] = [];
      const p = createSSEParser((e) => got.push(e));
      let i = 0;
      while (i < stream.length) {
        const n = 1 + Math.floor(Math.random() * 7);
        p.push(stream.slice(i, i + n));
        i += n;
      }
      p.end();
      expect(got).toEqual(expected);
    }
  });
});

const completed = fixture("scan_completed") as { status: string };
const created = fixture("scan_created") as { status: string };
const processing = { ...created, status: "processing" };

function sse(...events: [string, unknown][]): string {
  return events.map(([ev, data], i) => `id: ${i + 1}\nevent: ${ev}\ndata: ${JSON.stringify(data)}\n\n`).join("");
}

/** Transport that replays scripted streams, one per connection attempt. */
function scripted(...attempts: (string | Error)[]): SSETransport & { connections: number } {
  const t = (async (_url, headers, _signal, onChunk) => {
    t.connections++;
    expect(headers.Authorization).toBe("Bearer tok");
    const next = attempts.shift();
    if (next === undefined || next instanceof Error) throw next ?? new Error("no more attempts");
    for (let i = 0; i < next.length; i += 17) onChunk(next.slice(i, i + 17));
  }) as SSETransport & { connections: number };
  t.connections = 0;
  return t;
}

function client(routes = {}) {
  return createFolioClient({ baseUrl: "http://api", getAccessToken: () => "tok", fetch: fakeFetch(routes).fetch });
}

describe("subscribeScan", () => {
  it("streams status updates until completed", async () => {
    const updates: string[] = [];
    const t = scripted(sse(["status", created], ["status", processing], ["completed", completed]));
    const job = await subscribeScan(client(), WS, "s1", { transports: [t], onUpdate: (j) => updates.push(j.status) });
    expect(job.status).toBe("completed");
    expect(job.result?.items.length).toBeGreaterThan(0);
    expect(updates).toEqual(["pending", "processing", "completed"]);
  });

  it("reconnects after a dropped stream", async () => {
    const t = scripted(sse(["status", processing]), new Error("connection reset"), sse(["completed", completed]));
    const job = await subscribeScan(client(), WS, "s1", { transports: [t], reconnectDelayMs: 1 });
    expect(job.status).toBe("completed");
    expect(t.connections).toBe(3);
  });

  it("falls through unsupported transports, then polls", async () => {
    let gets = 0;
    const c = client({ [`GET /api/v1/workspaces/${WS}/scans/s1`]: () => ({ json: ++gets < 3 ? processing : completed }) });
    const unsupported: SSETransport = async () => {
      throw new StreamingUnsupportedError();
    };
    const updates: string[] = [];
    const job = await subscribeScan(c, WS, "s1", { transports: [unsupported, unsupported], pollIntervalMs: 1, onUpdate: (j) => updates.push(j.status) });
    expect(job.status).toBe("completed");
    expect(gets).toBe(3);
    expect(updates).toEqual(["processing", "completed"]);
  });

  it("polling survives transient failures (network, 5xx) and keeps going", async () => {
    const script = [{ status: 503, json: { error: { code: "unavailable", message: "x" } } }, { json: processing }, { status: 502, text: "<html>" }, { json: completed }];
    let gets = 0;
    const c = client({ [`GET /api/v1/workspaces/${WS}/scans/s1`]: () => script[Math.min(gets++, script.length - 1)]! });
    const unsupported: SSETransport = async () => {
      throw new StreamingUnsupportedError();
    };
    const job = await subscribeScan(c, WS, "s1", { transports: [unsupported], pollIntervalMs: 1 });
    expect(job.status).toBe("completed");
    expect(gets).toBe(4);
  });

  it("polling stops on not-found", async () => {
    const c = client({});
    const unsupported: SSETransport = async () => {
      throw new StreamingUnsupportedError();
    };
    await expect(subscribeScan(c, WS, "missing", { transports: [unsupported], pollIntervalMs: 1 })).rejects.toMatchObject({ status: 404 });
  });

  it("falls back to polling after repeated stream failures", async () => {
    const c = client({ [`GET /api/v1/workspaces/${WS}/scans/s1`]: () => ({ json: completed }) });
    const t = scripted(new Error("x"), new Error("x"), new Error("x"));
    const job = await subscribeScan(c, WS, "s1", { transports: [t], maxReconnects: 2, reconnectDelayMs: 1, pollIntervalMs: 1 });
    expect(job.status).toBe("completed");
    expect(t.connections).toBe(3);
  });

  it("rejects on auth errors and on abort", async () => {
    const { FolioApiError } = await import("../src/api");
    const denied: SSETransport = async () => {
      throw new FolioApiError(404, "not_found", "scan not found");
    };
    await expect(subscribeScan(client(), WS, "s1", { transports: [denied] })).rejects.toMatchObject({ status: 404 });
    const ac = new AbortController();
    let connected = false;
    const hang: SSETransport = (_u, _h, signal) =>
      new Promise((_, reject) => {
        connected = true;
        signal.addEventListener("abort", () => reject(Object.assign(new Error("aborted"), { name: "AbortError" })));
      });
    // Abort while the stream is open...
    const p = subscribeScan(client(), WS, "s1", { transports: [hang], signal: ac.signal });
    await new Promise((r) => setTimeout(r, 10));
    expect(connected).toBe(true);
    ac.abort();
    await expect(p).rejects.toMatchObject({ name: "AbortError" });
    // ...and before it is even opened (no transport may hang on a dead signal).
    const early = new AbortController();
    const p2 = subscribeScan(client(), WS, "s1", { transports: [hang], signal: early.signal });
    early.abort();
    await expect(p2).rejects.toMatchObject({ name: "AbortError" });
  });

  it("xhrTransport streams incremental responseText with headers (React Native path)", async () => {
    class FakeXHR {
      static last: FakeXHR;
      readyState = 0;
      status = 0;
      responseText = "";
      headers: Record<string, string> = {};
      onprogress: ((e: unknown) => void) | null = null;
      onload: ((e: unknown) => void) | null = null;
      onerror: ((e: unknown) => void) | null = null;
      onreadystatechange: ((e: unknown) => void) | null = null;
      constructor() {
        FakeXHR.last = this;
      }
      open() {}
      setRequestHeader(k: string, v: string) {
        this.headers[k] = v;
      }
      abort() {}
      send() {
        this.status = 200;
        this.readyState = 2;
        this.onreadystatechange?.({});
        const body = sse(["status", processing], ["completed", completed]);
        for (let i = 0; i < body.length; i += 40) {
          this.responseText = body.slice(0, i + 40);
          this.onprogress?.({});
        }
        this.readyState = 4;
        this.onload?.({});
      }
    }
    const job = await subscribeScan(client(), WS, "s1", { transports: [xhrTransport(FakeXHR as never)] });
    expect(job.status).toBe("completed");
    expect(FakeXHR.last.headers.Authorization).toBe("Bearer tok");
  });
});

describe("subscribeScan abort while authenticating", () => {
  it("never leaves the transport's rejection unhandled when the signal aborts before the stream starts", async () => {
    const ac = new AbortController();
    const unhandled: unknown[] = [];
    const onUnhandled = (e: unknown) => unhandled.push(e);
    process.on("unhandledRejection", onUnhandled);
    try {
      // The token lookup is where React StrictMode's dev unmount lands.
      const c = createFolioClient({
        baseUrl: "http://api",
        getAccessToken: async () => {
          ac.abort();
          return "tok";
        },
        fetch: fakeFetch({}).fetch,
      });
      // Like fetch(): rejects as soon as it is called with an aborted signal.
      const transport: SSETransport = (_u, _h, signal) => (signal.aborted ? Promise.reject(new DOMException("signal is aborted without reason", "AbortError")) : new Promise(() => {}));
      await expect(subscribeScan(c, "w", "s", { signal: ac.signal, transports: [transport] })).rejects.toMatchObject({ name: "AbortError" });
      await new Promise((r) => setTimeout(r, 20));
      expect(unhandled).toEqual([]);
    } finally {
      process.off("unhandledRejection", onUnhandled);
    }
  });
});
