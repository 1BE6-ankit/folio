import { ScanJobSchema, type ScanJob } from "../schemas";
import type { FolioClient } from "./client";
import { FolioApiError } from "./errors";

/** One Server-Sent Event. */
export interface SSEEvent {
  event: string;
  data: string;
  id?: string;
}

/**
 * Incremental SSE parser (WHATWG event-stream rules): handles chunks split
 * anywhere, LF / CRLF / CR line endings (also split across chunks), comment
 * lines, multi-line data, id and retry fields.
 */
export function createSSEParser(onEvent: (e: SSEEvent) => void, onRetry?: (ms: number) => void) {
  let buf = "";
  let skipLF = false;
  let event = "";
  let data: string[] = [];
  let id: string | undefined;

  const dispatch = () => {
    if (data.length > 0) onEvent({ event: event || "message", data: data.join("\n"), ...(id !== undefined ? { id } : {}) });
    event = "";
    data = [];
  };

  const line = (l: string) => {
    if (l === "") return dispatch();
    if (l.startsWith(":")) return;
    const i = l.indexOf(":");
    const field = i < 0 ? l : l.slice(0, i);
    let value = i < 0 ? "" : l.slice(i + 1);
    if (value.startsWith(" ")) value = value.slice(1);
    switch (field) {
      case "event":
        event = value;
        break;
      case "data":
        data.push(value);
        break;
      case "id":
        if (!value.includes("\0")) id = value;
        break;
      case "retry":
        if (/^\d+$/.test(value)) onRetry?.(Number(value));
        break;
    }
  };

  return {
    push(chunk: string) {
      for (const ch of chunk) {
        if (skipLF) {
          skipLF = false;
          if (ch === "\n") continue;
        }
        if (ch === "\r") {
          line(buf);
          buf = "";
          skipLF = true;
        } else if (ch === "\n") {
          line(buf);
          buf = "";
        } else {
          buf += ch;
        }
      }
    },
    /** Flushes at end of stream (an unterminated event is discarded, per spec). */
    end() {
      buf = "";
      event = "";
      data = [];
    },
  };
}

/** Raised by a transport that cannot stream in this runtime. */
export class StreamingUnsupportedError extends Error {
  constructor(message = "streaming responses are not supported in this runtime") {
    super(message);
    this.name = "StreamingUnsupportedError";
  }
}

/**
 * Streams the body of a GET request, calling onChunk with decoded text.
 * Resolves when the server closes the stream.
 */
export type SSETransport = (url: string, headers: Record<string, string>, signal: AbortSignal, onChunk: (text: string) => void) => Promise<void>;

/** Web: fetch + ReadableStream. Throws StreamingUnsupportedError on React Native. */
export function fetchTransport(fetchImpl: typeof fetch = globalThis.fetch?.bind(globalThis)): SSETransport {
  return async (url, headers, signal, onChunk) => {
    if (!fetchImpl) throw new StreamingUnsupportedError("fetch is unavailable");
    const res = await fetchImpl(url, { headers, signal });
    if (!res.ok) throw await httpError(res.status, () => res.text());
    const reader = res.body?.getReader?.();
    if (!reader) throw new StreamingUnsupportedError("fetch response body is not a stream");
    const decoder = new TextDecoder();
    for (;;) {
      const { done, value } = await reader.read();
      if (done) break;
      onChunk(decoder.decode(value, { stream: true }));
    }
    onChunk(decoder.decode());
  };
}

interface XHRLike {
  readyState: number;
  status: number;
  responseText: string;
  open(method: string, url: string): void;
  setRequestHeader(k: string, v: string): void;
  send(): void;
  abort(): void;
  onprogress: ((ev: unknown) => void) | null;
  onload: ((ev: unknown) => void) | null;
  onerror: ((ev: unknown) => void) | null;
  onreadystatechange: ((ev: unknown) => void) | null;
}

/** React Native: XMLHttpRequest with incremental responseText (supports headers). */
export function xhrTransport(XHR: (new () => XHRLike) | undefined = (globalThis as unknown as { XMLHttpRequest?: new () => XHRLike }).XMLHttpRequest): SSETransport {
  return (url, headers, signal, onChunk) =>
    new Promise<void>((resolve, reject) => {
      if (!XHR) return reject(new StreamingUnsupportedError("XMLHttpRequest is unavailable"));
      if (signal.aborted) return reject(abortError());
      const xhr = new XHR();
      let seen = 0;
      const flush = () => {
        const t = xhr.responseText ?? "";
        if (t.length > seen) {
          onChunk(t.slice(seen));
          seen = t.length;
        }
      };
      const onAbort = () => {
        xhr.abort();
        reject(abortError());
      };
      signal.addEventListener("abort", onAbort, { once: true });
      xhr.open("GET", url);
      for (const [k, v] of Object.entries(headers)) xhr.setRequestHeader(k, v);
      xhr.onprogress = flush;
      xhr.onreadystatechange = () => {
        if (xhr.readyState >= 2 && xhr.status >= 400) {
          signal.removeEventListener("abort", onAbort);
          const status = xhr.status;
          httpError(status, async () => xhr.responseText).then(reject);
          xhr.abort();
        }
      };
      xhr.onload = () => {
        signal.removeEventListener("abort", onAbort);
        if (xhr.status >= 400) return; // handled above
        flush();
        resolve();
      };
      xhr.onerror = () => {
        signal.removeEventListener("abort", onAbort);
        reject(new FolioApiError(0, "network_error", "event stream connection failed"));
      };
      xhr.send();
    });
}

async function httpError(status: number, text: () => Promise<string>): Promise<FolioApiError> {
  let code = `http_${status}`;
  let message = `event stream failed with status ${status}`;
  try {
    const body = JSON.parse(await text()) as { error?: { code?: string; message?: string } };
    if (body.error?.code) code = body.error.code;
    if (body.error?.message) message = body.error.message;
  } catch {
    /* not JSON */
  }
  return new FolioApiError(status, code, message);
}

function abortError(): Error {
  const e = new Error("aborted");
  e.name = "AbortError";
  return e;
}

/** Rejects with AbortError as soon as signal aborts (immediately if it already has). */
function raceAbort<T>(p: Promise<T>, signal: AbortSignal): Promise<T> {
  if (signal.aborted) {
    // p is already running (e.g. a fetch with this aborted signal): observe its
    // rejection so it never surfaces as an unhandled promise rejection.
    p.catch(() => {});
    return Promise.reject(abortError());
  }
  return new Promise<T>((resolve, reject) => {
    const onAbort = () => reject(abortError());
    signal.addEventListener("abort", onAbort, { once: true });
    p.then(
      (v) => {
        signal.removeEventListener("abort", onAbort);
        resolve(v);
      },
      (e: unknown) => {
        signal.removeEventListener("abort", onAbort);
        reject(e);
      },
    );
  });
}

const sleep = (ms: number, signal: AbortSignal) =>
  new Promise<void>((resolve, reject) => {
    if (signal.aborted) return reject(abortError());
    const t = setTimeout(resolve, ms);
    signal.addEventListener("abort", () => {
      clearTimeout(t);
      reject(abortError());
    }, { once: true });
  });

const terminal = (j: ScanJob) => j.status === "completed" || j.status === "failed";

export interface SubscribeScanOptions {
  /** Called for every status change (and the initial state). */
  onUpdate?: (job: ScanJob) => void;
  signal?: AbortSignal;
  /** Tried in order; a transport throwing StreamingUnsupportedError is skipped. */
  transports?: readonly SSETransport[];
  /** Polling fallback interval (default 2000 ms). */
  pollIntervalMs?: number;
  /** Stream reconnect attempts before falling back to polling (default 3). */
  maxReconnects?: number;
  /** First reconnect delay, doubled each time (default 500 ms). */
  reconnectDelayMs?: number;
}

/**
 * Follows a scan job until it completes or fails, resolving with the final
 * job. Streams SSE where possible (web: fetch, React Native: XHR) and falls
 * back to polling GET /scans/{id} when streaming is unavailable or keeps
 * failing. Auth / not-found errors reject immediately.
 */
export async function subscribeScan(client: FolioClient, workspaceId: string, scanId: string, o: SubscribeScanOptions = {}): Promise<ScanJob> {
  const controller = new AbortController();
  const signal = controller.signal;
  if (o.signal) {
    if (o.signal.aborted) controller.abort();
    else o.signal.addEventListener("abort", () => controller.abort(), { once: true });
  }
  const transports = o.transports ?? [fetchTransport(), xhrTransport()];
  const maxReconnects = o.maxReconnects ?? 3;
  let delay = o.reconnectDelayMs ?? 500;
  let lastStatus = "";
  let final: ScanJob | undefined;

  const handle = (job: ScanJob) => {
    if (job.status !== lastStatus || terminal(job)) {
      lastStatus = job.status;
      o.onUpdate?.(job);
    }
    if (terminal(job)) final = job;
  };

  let streamTransports = [...transports];
  let failures = 0;
  while (streamTransports.length > 0 && failures <= maxReconnects) {
    if (signal.aborted) throw abortError();
    const transport = streamTransports[0]!;
    try {
      const { url, headers } = await client.scans.eventsRequest(workspaceId, scanId);
      const parser = createSSEParser((e) => {
        if (e.event === "status" || e.event === "completed" || e.event === "failed") {
          const parsed = ScanJobSchema.safeParse(JSON.parse(e.data));
          if (parsed.success) handle(parsed.data);
        }
      });
      // Raced against the signal so no transport can outlive an abort.
      await raceAbort(transport(url, headers, signal, (chunk) => parser.push(chunk)), signal);
      parser.end();
      if (final) return final;
      failures++; // stream closed before a terminal event: reconnect
    } catch (e) {
      if ((e as { name?: string }).name === "AbortError" || signal.aborted) throw abortError();
      if (final) return final;
      if (e instanceof StreamingUnsupportedError) {
        streamTransports = streamTransports.slice(1);
        continue;
      }
      if (e instanceof FolioApiError && (e.status === 401 || e.status === 403 || e.status === 404)) throw e;
      failures++;
    }
    if (failures <= maxReconnects && streamTransports.length > 0) {
      await sleep(delay, signal);
      delay *= 2;
    }
  }

  // Polling fallback: transient failures (network, 5xx) are retried with
  // backoff; only auth / not-found errors end the subscription.
  const pollMs = o.pollIntervalMs ?? 2000;
  let pollFailures = 0;
  for (;;) {
    if (signal.aborted) throw abortError();
    try {
      const job = await client.scans.get(workspaceId, scanId, signal);
      pollFailures = 0;
      handle(job);
      if (final) return final;
    } catch (e) {
      if ((e as { name?: string }).name === "AbortError" || signal.aborted) throw abortError();
      if (e instanceof FolioApiError && e.status >= 400 && e.status < 500) throw e;
      pollFailures++;
    }
    await sleep(pollFailures ? Math.min(pollMs * 2 ** pollFailures, 30_000) : pollMs, signal);
  }
}
