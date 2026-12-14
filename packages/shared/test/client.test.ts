import { describe, expect, it, vi } from "vitest";

import { attachmentForm, buildUrl, createFolioClient, FolioApiError, isFolioApiError } from "../src/api";
import { fakeFetch, fixture } from "./helpers";

const WS = "11111111-1111-4111-8111-111111111111";

describe("buildUrl", () => {
  it("joins arrays with commas and drops empty values", () => {
    expect(buildUrl("http://api/", "/x", { a: ["1", "2"], b: undefined, c: null, d: "", e: [], f: 3, g: "ä b" })).toBe(
      "http://api/x?a=1,2&f=3&g=%C3%A4%20b",
    );
  });
});

describe("FolioClient", () => {
  it("sends the bearer token, validates and returns typed DTOs", async () => {
    const { fetch, calls } = fakeFetch({
      "GET /api/v1/me": () => ({ json: fixture("me") }),
      [`GET /api/v1/workspaces/${WS}/ledger`]: () => ({ json: fixture("ledger") }),
    });
    const c = createFolioClient({ baseUrl: "http://api", getAccessToken: async () => "tok-1", fetch });
    const me = await c.me.get();
    expect(me.user.email).toContain("@");
    expect(calls[0]!.headers.Authorization).toBe("Bearer tok-1");
    const ledger = await c.ledger.get(WS, "2026-10", ["aaaa", "bbbb"]);
    expect(ledger.month).toBe("2026-10");
    expect(calls[1]!.url).toBe(`http://api/api/v1/workspaces/${WS}/ledger?month=2026-10&umbrella_ids=aaaa,bbbb`);
    expect(calls.every((call) => !call.url.includes("tok-1"))).toBe(true);
  });

  it("sends JSON bodies and handles 204", async () => {
    const { fetch, calls } = fakeFetch({
      [`POST /api/v1/workspaces/${WS}/bills`]: () => ({ status: 201, json: fixture("bill_items_split") }),
      [`DELETE /api/v1/workspaces/${WS}/bills/b1`]: () => ({ status: 204 }),
      [`POST /api/v1/workspaces/${WS}/bills/b1/reconcile`]: () => ({ json: fixture("bill_items_split") }),
    });
    const c = createFolioClient({ baseUrl: "http://api", getAccessToken: () => null, fetch });
    const bill = await c.bills.create(WS, { merchant_name: "Penny", transaction_date: "2026-10-03", items: [] });
    expect(bill.items.length).toBeGreaterThan(0);
    expect(calls[0]!.headers["Content-Type"]).toBe("application/json");
    expect(calls[0]!.headers.Authorization).toBeUndefined();
    expect(await c.bills.remove(WS, "b1")).toBeUndefined();
    await c.bills.reconcile(WS, "b1");
    expect(calls[2]!.body).toBe("{}");
  });

  it("parses problem+json into FolioApiError with item index", async () => {
    const { fetch } = fakeFetch({
      [`POST /api/v1/workspaces/${WS}/bills`]: () => ({
        status: 422,
        json: { error: { code: "validation_failed", message: "item 0: discount exceeds", details: { item_index: 0 } } },
        headers: { "X-Request-ID": "req-9" },
      }),
    });
    const c = createFolioClient({ baseUrl: "http://api", getAccessToken: () => "t", fetch });
    const err = await c.bills.create(WS, { merchant_name: "x", transaction_date: "2026-10-03" }).catch((e) => e);
    expect(isFolioApiError(err)).toBe(true);
    expect(err).toMatchObject({ status: 422, code: "validation_failed", requestId: "req-9", itemIndex: 0, isValidation: true });
  });

  it("calls onUnauthorized on 401 and reports network / shape failures", async () => {
    const onUnauthorized = vi.fn();
    const { fetch } = fakeFetch({
      "GET /api/v1/me": () => ({ status: 401, json: { error: { code: "unauthorized", message: "invalid token" } } }),
      "GET /api/v1/workspaces": () => ({ json: { workspaces: [{ id: "not-a-uuid" }] } }),
      "GET /api/v1/fx/rate": () => ({ status: 502, text: "<html>bad gateway</html>" }),
    });
    const c = createFolioClient({ baseUrl: "http://api", getAccessToken: () => "t", fetch, onUnauthorized });
    await expect(c.me.get()).rejects.toMatchObject({ status: 401, isUnauthorized: true });
    expect(onUnauthorized).toHaveBeenCalledOnce();
    await expect(c.workspaces.list()).rejects.toMatchObject({ code: "invalid_response" });
    await expect(c.fx.rate("USD", "EUR")).rejects.toMatchObject({ status: 502, code: "http_502" });
    const down = createFolioClient({ baseUrl: "http://api", getAccessToken: () => "t", fetch: (() => Promise.reject(new TypeError("Failed to fetch"))) as typeof globalThis.fetch });
    await expect(down.me.get()).rejects.toBeInstanceOf(FolioApiError);
    await expect(down.me.get()).rejects.toMatchObject({ status: 0, code: "network_error" });
  });

  it("builds the scan events request with headers, never a token in the URL", async () => {
    const c = createFolioClient({ baseUrl: "http://api", getAccessToken: () => "secret", fetch: fakeFetch({}).fetch });
    const r = await c.scans.eventsRequest(WS, "scan-1");
    expect(r.url).toBe(`http://api/api/v1/workspaces/${WS}/scans/scan-1/events`);
    expect(r.headers).toEqual({ Accept: "text/event-stream", Authorization: "Bearer secret" });
  });

  it("builds multipart upload forms for web Blobs and RN file descriptors", () => {
    const form = attachmentForm([new Blob(["x"], { type: "image/jpeg" }), { uri: "file:///r.jpg", name: "r.jpg", type: "image/jpeg" }], "bill-1");
    expect(form.getAll("file")).toHaveLength(2);
    expect(form.get("bill_id")).toBe("bill-1");
  });
});
