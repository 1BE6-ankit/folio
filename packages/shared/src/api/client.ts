import type { z } from "zod";

import * as S from "../schemas";
import type {
  BillInput,
  CategoryInput,
  CategoryPatch,
  ConfirmRecurringInput,
  ModifierInput,
  MoveCategoryInput,
  RecurringInput,
  ScanInput,
  UpdateMeInput,
  WorkspaceInput,
} from "../schemas";
import { FolioApiError } from "./errors";

export interface FolioClientOptions {
  /** API origin, e.g. "http://localhost:8080". */
  baseUrl: string;
  /** Current access token (Keycloak). Called on every request. */
  getAccessToken: () => Promise<string | null> | string | null;
  /** Injected fetch (tests, React Native polyfills). Defaults to globalThis.fetch. */
  fetch?: typeof fetch;
  /** Called on 401 (e.g. to trigger a token refresh / re-login). */
  onUnauthorized?: (error: FolioApiError) => void;
  /** Validate every response against its Zod schema (default true). */
  validateResponses?: boolean;
}

type QueryValue = string | number | boolean | null | undefined | readonly string[];

export interface BillListFilter {
  accounting_month?: string | undefined;
  status?: "draft" | "pending_recurring" | "confirmed" | undefined;
  merchant?: string | undefined;
  search?: string | undefined;
  category_id?: string | undefined;
  umbrella_ids?: readonly string[] | undefined;
  modifier_ids?: readonly string[] | undefined;
  limit?: number | undefined;
  offset?: number | undefined;
}

export interface RequestOptions<T> {
  query?: Record<string, QueryValue> | undefined;
  body?: unknown;
  form?: FormData | undefined;
  schema?: z.ZodType<T> | undefined;
  signal?: AbortSignal | undefined;
}

/** Builds a URL with comma-joined array parameters (server QueryUUIDs format). */
export function buildUrl(baseUrl: string, path: string, query?: Record<string, QueryValue>): string {
  const params: string[] = [];
  for (const [k, v] of Object.entries(query ?? {})) {
    if (v === undefined || v === null || v === "") continue;
    if (Array.isArray(v)) {
      if (v.length > 0) params.push(`${encodeURIComponent(k)}=${v.map(encodeURIComponent).join(",")}`);
    } else {
      params.push(`${encodeURIComponent(k)}=${encodeURIComponent(String(v))}`);
    }
  }
  return baseUrl.replace(/\/+$/, "") + path + (params.length ? `?${params.join("&")}` : "");
}

const seg = (s: string) => encodeURIComponent(s);

/** Creates the typed Folio API client (shared by web and mobile). */
export function createFolioClient(opts: FolioClientOptions) {
  const fetchImpl = opts.fetch ?? globalThis.fetch.bind(globalThis);
  const validate = opts.validateResponses ?? true;

  async function authHeaders(): Promise<Record<string, string>> {
    const token = await opts.getAccessToken();
    return token ? { Authorization: `Bearer ${token}` } : {};
  }

  async function request<T>(method: string, path: string, o: RequestOptions<T> = {}): Promise<T> {
    const headers: Record<string, string> = { Accept: "application/json", ...(await authHeaders()) };
    let body: BodyInit | null = null;
    if (o.form) {
      body = o.form; // the runtime sets the multipart boundary
    } else if (o.body !== undefined) {
      headers["Content-Type"] = "application/json";
      body = JSON.stringify(o.body);
    }
    let res: Response;
    try {
      res = await fetchImpl(buildUrl(opts.baseUrl, path, o.query), { method, headers, body, signal: o.signal ?? null });
    } catch (e) {
      if ((e as { name?: string })?.name === "AbortError") throw e;
      throw new FolioApiError(0, "network_error", e instanceof Error ? e.message : "network request failed");
    }
    const requestId = res.headers.get("X-Request-ID") ?? undefined;
    if (res.status === 204) return undefined as T;
    const text = await res.text();
    let json: unknown = undefined;
    if (text) {
      try {
        json = JSON.parse(text);
      } catch {
        if (res.ok) throw new FolioApiError(res.status, "invalid_response", "response was not JSON", undefined, requestId);
      }
    }
    if (!res.ok) {
      const parsed = S.ApiErrorBodySchema.safeParse(json);
      const err = parsed.success
        ? new FolioApiError(res.status, parsed.data.error.code, parsed.data.error.message, parsed.data.error.details, requestId)
        : new FolioApiError(res.status, `http_${res.status}`, `request failed with status ${res.status}`, undefined, requestId);
      if (res.status === 401) opts.onUnauthorized?.(err);
      throw err;
    }
    if (!o.schema || !validate) return json as T;
    const parsed = o.schema.safeParse(json);
    if (!parsed.success) {
      throw new FolioApiError(res.status, "invalid_response", `unexpected response shape for ${method} ${path}: ${parsed.error.issues[0]?.message ?? ""}`, undefined, requestId);
    }
    return parsed.data;
  }

  const ws = (wid: string) => `/api/v1/workspaces/${seg(wid)}`;

  return {
    baseUrl: opts.baseUrl,
    request,
    authHeaders,

    me: {
      get: (signal?: AbortSignal) => request("GET", "/api/v1/me", { schema: S.MeSchema, signal }),
      update: (body: UpdateMeInput) => request("PATCH", "/api/v1/me", { body, schema: S.MeSchema }),
      /** GDPR Art. 17 erasure of the caller (all sole-member workspaces, files, identity). */
      erase: () => request("DELETE", "/api/v1/me", { schema: S.ErasureReportSchema }),
    },

    workspaces: {
      list: () => request("GET", "/api/v1/workspaces", { schema: S.WorkspacesSchema }),
      create: (body: WorkspaceInput) => request("POST", "/api/v1/workspaces", { body, schema: S.WorkspaceSchema }),
      update: (wid: string, body: WorkspaceInput) => request("PATCH", ws(wid), { body, schema: S.WorkspaceSchema }),
      seedStarter: (wid: string) => request("POST", `${ws(wid)}/seed-starter`, { schema: S.SeedReportSchema }),
    },

    categories: {
      list: (wid: string, o: { includeArchived?: boolean } = {}) =>
        request("GET", `${ws(wid)}/categories`, { query: { include_archived: o.includeArchived ? "true" : undefined }, schema: S.CategoriesSchema }),
      /** Idempotent inline create: an active sibling with the same name is returned (200 instead of 201). */
      create: (wid: string, body: CategoryInput) => request("POST", `${ws(wid)}/categories`, { body, schema: S.CategorySchema }),
      update: (wid: string, id: string, body: CategoryPatch) => request("PATCH", `${ws(wid)}/categories/${seg(id)}`, { body, schema: S.CategorySchema }),
      move: (wid: string, id: string, body: MoveCategoryInput) => request("POST", `${ws(wid)}/categories/${seg(id)}/move`, { body, schema: S.CategorySchema }),
      remove: (wid: string, id: string, o: { mode?: "archive" | "delete"; reassignTo?: string } = {}) =>
        request<void>("DELETE", `${ws(wid)}/categories/${seg(id)}`, { query: { mode: o.mode, reassign_to: o.reassignTo } }),
    },

    modifiers: {
      list: (wid: string, o: { includeArchived?: boolean } = {}) =>
        request("GET", `${ws(wid)}/modifiers`, { query: { include_archived: o.includeArchived ? "true" : undefined }, schema: S.ModifiersSchema }),
      create: (wid: string, body: ModifierInput) => request("POST", `${ws(wid)}/modifiers`, { body, schema: S.ModifierSchema }),
      update: (wid: string, id: string, body: ModifierInput) => request("PATCH", `${ws(wid)}/modifiers/${seg(id)}`, { body, schema: S.ModifierSchema }),
      remove: (wid: string, id: string, o: { mode?: "archive" | "delete" } = {}) =>
        request<void>("DELETE", `${ws(wid)}/modifiers/${seg(id)}`, { query: { mode: o.mode } }),
    },

    bills: {
      list: (wid: string, f: BillListFilter = {}, signal?: AbortSignal) =>
        request("GET", `${ws(wid)}/bills`, { query: { ...f }, schema: S.BillPageSchema, signal }),
      get: (wid: string, id: string) => request("GET", `${ws(wid)}/bills/${seg(id)}`, { schema: S.BillSchema }),
      create: (wid: string, body: BillInput) => request("POST", `${ws(wid)}/bills`, { body, schema: S.BillSchema }),
      /** Full replacement (header, items, tags, attachment order). */
      update: (wid: string, id: string, body: BillInput) => request("PATCH", `${ws(wid)}/bills/${seg(id)}`, { body, schema: S.BillSchema }),
      remove: (wid: string, id: string) => request<void>("DELETE", `${ws(wid)}/bills/${seg(id)}`),
      /** reconciled omitted = toggle. */
      reconcile: (wid: string, id: string, reconciled?: boolean) =>
        request("POST", `${ws(wid)}/bills/${seg(id)}/reconcile`, { body: reconciled === undefined ? {} : { reconciled }, schema: S.BillSchema }),
    },

    mappings: {
      suggest: (wid: string, merchant: string, rawName: string, signal?: AbortSignal) =>
        request("GET", `${ws(wid)}/mappings/suggest`, { query: { merchant, raw_name: rawName }, schema: S.SuggestionsSchema, signal }),
    },

    attachments: {
      /** form: multipart with one or more "file" parts (see appendFile) and optional "bill_id". */
      upload: (wid: string, form: FormData) => request("POST", `${ws(wid)}/attachments`, { form, schema: S.AttachmentsSchema }),
      url: (wid: string, id: string) => request("GET", `${ws(wid)}/attachments/${seg(id)}/url`, { schema: S.SignedUrlSchema }),
      remove: (wid: string, id: string) => request<void>("DELETE", `${ws(wid)}/attachments/${seg(id)}`),
    },

    scans: {
      create: (wid: string, body: ScanInput) => request("POST", `${ws(wid)}/scans`, { body, schema: S.ScanJobSchema }),
      get: (wid: string, id: string, signal?: AbortSignal) => request("GET", `${ws(wid)}/scans/${seg(id)}`, { schema: S.ScanJobSchema, signal }),
      /** URL + headers for the SSE stream (Bearer header; never a token in the URL). */
      eventsRequest: async (wid: string, id: string) => ({
        url: buildUrl(opts.baseUrl, `${ws(wid)}/scans/${seg(id)}/events`),
        headers: { Accept: "text/event-stream", ...(await authHeaders()) },
      }),
    },

    recurring: {
      list: (wid: string, o: { includeInactive?: boolean } = {}) =>
        request("GET", `${ws(wid)}/recurring`, { query: { include_inactive: o.includeInactive ? "true" : undefined }, schema: S.RecurringTemplatesSchema }),
      create: (wid: string, body: RecurringInput) => request("POST", `${ws(wid)}/recurring`, { body, schema: S.RecurringTemplateSchema }),
      update: (wid: string, id: string, body: RecurringInput) => request("PATCH", `${ws(wid)}/recurring/${seg(id)}`, { body, schema: S.RecurringTemplateSchema }),
      remove: (wid: string, id: string) => request<void>("DELETE", `${ws(wid)}/recurring/${seg(id)}`),
      /** Lazily materializes this month's drafts, then lists them. */
      pending: (wid: string, month?: string) => request("GET", `${ws(wid)}/recurring/pending`, { query: { month }, schema: S.PendingRecurringSchema }),
      confirm: (wid: string, templateId: string, body: ConfirmRecurringInput = {}) =>
        request("POST", `${ws(wid)}/recurring/${seg(templateId)}/confirm`, { body, schema: S.BillSchema }),
    },

    ledger: {
      get: (wid: string, month?: string, umbrellaIds?: readonly string[], signal?: AbortSignal) =>
        request("GET", `${ws(wid)}/ledger`, { query: { month, umbrella_ids: umbrellaIds }, schema: S.LedgerSchema, signal }),
    },

    analytics: {
      overview: (wid: string, o: { from?: string; to?: string; umbrellaIds?: readonly string[] } = {}) =>
        request("GET", `${ws(wid)}/analytics/overview`, { query: { from: o.from, to: o.to, umbrella_ids: o.umbrellaIds }, schema: S.AnalyticsOverviewSchema }),
      modifiers: (wid: string, o: { from?: string; to?: string; umbrellaIds?: readonly string[] } = {}) =>
        request("GET", `${ws(wid)}/analytics/modifiers`, { query: { from: o.from, to: o.to, umbrella_ids: o.umbrellaIds }, schema: S.AnalyticsModifiersSchema }),
      itemInflation: (wid: string, o: { categoryId?: string; rawName?: string; months?: number; to?: string }) =>
        request("GET", `${ws(wid)}/analytics/item-inflation`, {
          query: { category_id: o.categoryId, raw_name: o.rawName, months: o.months, to: o.to },
          schema: S.ItemInflationSchema,
        }),
    },

    fx: {
      rate: (from: string, to: string, date?: string) => request("GET", "/api/v1/fx/rate", { query: { from, to, date }, schema: S.FxRateSchema }),
    },

    exports: {
      create: (wid: string) => request("POST", `${ws(wid)}/exports`, { schema: S.ExportJobSchema }),
      get: (wid: string, id: string) => request("GET", `${ws(wid)}/exports/${seg(id)}`, { schema: S.ExportJobSchema }),
    },
  };
}

export type FolioClient = ReturnType<typeof createFolioClient>;

/** A file for upload: a web Blob/File, or a React Native {uri, name, type} descriptor. */
export type UploadFile = Blob | { uri: string; name: string; type: string };

/** Adds a receipt file to a multipart form in a way both web and RN accept. */
export function appendFile(form: FormData, file: UploadFile, filename?: string): void {
  if (typeof Blob !== "undefined" && file instanceof Blob) {
    form.append("file", file, filename ?? (file as { name?: string }).name ?? "receipt");
  } else {
    // React Native's FormData accepts {uri, name, type} objects.
    form.append("file", file as unknown as Blob);
  }
}

/** Builds the attachments upload form. */
export function attachmentForm(files: readonly UploadFile[], billId?: string): FormData {
  const form = new FormData();
  for (const f of files) appendFile(form, f);
  if (billId) form.append("bill_id", billId);
  return form;
}
