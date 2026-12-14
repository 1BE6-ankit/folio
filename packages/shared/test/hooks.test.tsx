// @vitest-environment happy-dom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { describe, expect, it } from "vitest";

import { createFolioClient, type SSETransport } from "../src/api";
import { FolioApiProvider, folioKeys, useConfirmRecurring, useCreateBill, useLedger, useMappingSuggestions, useScanJob } from "../src/query";
import { fakeFetch, fixture } from "./helpers";

const WS = "11111111-1111-4111-8111-111111111111";

function setup(routes: Parameters<typeof fakeFetch>[0]) {
  const { fetch, calls } = fakeFetch(routes);
  const client = createFolioClient({ baseUrl: "http://api", getAccessToken: () => "tok", fetch });
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={qc}>
      <FolioApiProvider client={client}>{children}</FolioApiProvider>
    </QueryClientProvider>
  );
  return { qc, wrapper, calls };
}

describe("query hooks", () => {
  it("useLedger fetches the month with umbrella filters", async () => {
    const { wrapper, calls } = setup({ [`GET /api/v1/workspaces/${WS}/ledger`]: () => ({ json: fixture("ledger") }) });
    const { result } = renderHook(() => useLedger(WS, "2026-10", ["b", "a"]), { wrapper });
    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(result.current.data?.totals.total_minor).toBeTypeOf("number");
    expect(calls[0]!.url).toContain("umbrella_ids=b,a");
  });

  it("creating a bill invalidates ledger, bills, analytics, recurring and suggestions", async () => {
    const { qc, wrapper } = setup({ [`POST /api/v1/workspaces/${WS}/bills`]: () => ({ status: 201, json: fixture("bill_items_split") }) });
    const stale = [folioKeys.ledger(WS, "2026-10"), folioKeys.bills(WS, {}), folioKeys.analyticsOverview(WS), folioKeys.pending(WS, "2026-10"), folioKeys.suggestions(WS, "penny", "milch")];
    const untouched = folioKeys.categories(WS);
    for (const k of [...stale, untouched]) qc.setQueryData(k, { cached: true });
    const { result } = renderHook(() => useCreateBill(WS), { wrapper });
    let created!: Awaited<ReturnType<typeof result.current.mutateAsync>>;
    await act(async () => {
      created = await result.current.mutateAsync({ merchant_name: "Penny", transaction_date: "2026-10-03" });
    });
    for (const k of stale) expect(qc.getQueryState(k)?.isInvalidated, JSON.stringify(k)).toBe(true);
    expect(qc.getQueryState(untouched)?.isInvalidated).toBe(false);
    expect(qc.getQueryData(folioKeys.bill(WS, created.id))).toEqual(created);
  });

  it("one-tap recurring confirm invalidates the pending strip and ledger", async () => {
    const { qc, wrapper } = setup({ [`POST /api/v1/workspaces/${WS}/recurring/t1/confirm`]: () => ({ json: fixture("recurring_confirmed") }) });
    qc.setQueryData(folioKeys.pending(WS, undefined), { cached: true });
    qc.setQueryData(folioKeys.ledger(WS, undefined), { cached: true });
    const { result } = renderHook(() => useConfirmRecurring(WS), { wrapper });
    await act(() => result.current.mutateAsync({ templateId: "t1" }));
    expect(qc.getQueryState(folioKeys.pending(WS, undefined))?.isInvalidated).toBe(true);
    expect(qc.getQueryState(folioKeys.ledger(WS, undefined))?.isInvalidated).toBe(true);
  });

  it("suggestions are skipped for empty raw names", () => {
    const { wrapper, calls } = setup({});
    renderHook(() => useMappingSuggestions(WS, "Penny", "  "), { wrapper });
    expect(calls).toHaveLength(0);
  });

  it("useScanJob writes streamed updates into the cache until completed", async () => {
    const created = fixture("scan_created") as Record<string, unknown>;
    const completed = fixture("scan_completed");
    const { qc, wrapper } = setup({ [`GET /api/v1/workspaces/${WS}/scans/s1`]: () => ({ json: created }) });
    const stream: SSETransport = async (_u, _h, _s, onChunk) => {
      onChunk(`event: status\ndata: ${JSON.stringify({ ...created, status: "processing" })}\n\n`);
      onChunk(`event: completed\ndata: ${JSON.stringify(completed)}\n\n`);
    };
    const { result } = renderHook(() => useScanJob(WS, "s1", { transports: [stream] }), { wrapper });
    await waitFor(() => expect(result.current.data?.status).toBe("completed"));
    expect(result.current.data?.result?.bill_draft.items.length).toBeGreaterThan(0);
    expect(qc.getQueryData(folioKeys.scan(WS, "s1"))).toMatchObject({ status: "completed" });
  });
});

describe("useScanJob errors", () => {
  it("surfaces a hard subscription failure instead of spinning forever", async () => {
    const created = fixture("scan_created");
    const { wrapper } = setup({ [`GET /api/v1/workspaces/${WS}/scans/s1`]: () => ({ json: created }) });
    const { FolioApiError } = await import("../src/api");
    const denied: SSETransport = async () => {
      throw new FolioApiError(403, "forbidden", "no access");
    };
    const { result } = renderHook(() => useScanJob(WS, "s1", { transports: [denied] }), { wrapper });
    await waitFor(() => expect(result.current.streamError).toMatchObject({ status: 403 }));
    expect(result.current.data?.status).toBe("pending");
  });
});

describe("mergeScanJob", () => {
  it("never moves a job backwards", async () => {
    const { mergeScanJob } = await import("../src/query");
    const created = fixture("scan_created") as never as import("../src/schemas").ScanJob;
    const completed = { ...created, status: "completed" as const };
    expect(mergeScanJob(completed, created).status).toBe("completed");
    expect(mergeScanJob(created, completed).status).toBe("completed");
    expect(mergeScanJob(undefined, created)).toBe(created);
    expect(mergeScanJob({ ...completed, id: "other" }, created)).toBe(created);
  });
});
