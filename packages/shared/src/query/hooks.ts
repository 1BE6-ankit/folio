import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient, type QueryClient, type UseQueryOptions } from "@tanstack/react-query";

import type { BillListFilter, UploadFile } from "../api/client";
import { attachmentForm } from "../api/client";
import { subscribeScan, type SubscribeScanOptions } from "../api/sse";
import { categoryOptions, type CategoryOption } from "../features/categorySearch";
import type {
  BillInput,
  Category,
  Modifier,
  CategoryInput,
  CategoryPatch,
  ConfirmRecurringInput,
  ModifierInput,
  MoveCategoryInput,
  RecurringInput,
  ScanJob,
  UpdateMeInput,
  WorkspaceInput,
} from "../schemas";
import { useFolioClient } from "./context";
import { folioKeys, staleKeys, type Invalidation } from "./keys";

type Opts<T> = Omit<UseQueryOptions<T, Error, T, readonly unknown[]>, "queryKey" | "queryFn">;

/** Invalidates everything a write of `kinds` makes stale. */
export async function invalidate(qc: QueryClient, ws: string, ...kinds: Invalidation[]): Promise<void> {
  const keys = new Map<string, readonly unknown[]>();
  for (const k of kinds) for (const key of staleKeys(ws, k)) keys.set(JSON.stringify(key), key);
  await Promise.all([...keys.values()].map((queryKey) => qc.invalidateQueries({ queryKey })));
}

function useInvalidate(ws: string) {
  const qc = useQueryClient();
  return (...kinds: Invalidation[]) => invalidate(qc, ws, ...kinds);
}

// ---------------------------------------------------------------- profile

export function useMe(options?: Opts<Awaited<ReturnType<ReturnType<typeof useFolioClient>["me"]["get"]>>>) {
  const c = useFolioClient();
  return useQuery({ queryKey: folioKeys.me(), queryFn: ({ signal }) => c.me.get(signal), ...options });
}

export function useUpdateMe() {
  const c = useFolioClient();
  const qc = useQueryClient();
  return useMutation({ mutationFn: (body: UpdateMeInput) => c.me.update(body), onSuccess: (me) => qc.setQueryData(folioKeys.me(), me) });
}

/** GDPR erasure. Clears every cached query on success. */
export function useEraseAccount() {
  const c = useFolioClient();
  const qc = useQueryClient();
  return useMutation({ mutationFn: () => c.me.erase(), onSuccess: () => qc.clear() });
}

export function useUpdateWorkspace(ws: string) {
  const c = useFolioClient();
  const inv = useInvalidate(ws);
  return useMutation({ mutationFn: (body: WorkspaceInput) => c.workspaces.update(ws, body), onSuccess: () => inv("workspace", "bills") });
}

export function useSeedStarter(ws: string) {
  const c = useFolioClient();
  const inv = useInvalidate(ws);
  return useMutation({ mutationFn: () => c.workspaces.seedStarter(ws), onSuccess: () => inv("categories", "modifiers") });
}

// ---------------------------------------------------------------- categories & modifiers

export function useCategories(ws: string, o: { includeArchived?: boolean } = {}) {
  const c = useFolioClient();
  return useQuery({ queryKey: folioKeys.categories(ws, !!o.includeArchived), queryFn: () => c.categories.list(ws, o), staleTime: 60_000 });
}

/** Inline "+ New category" while tagging: idempotent on the server. */
export function useCreateCategory(ws: string) {
  const c = useFolioClient();
  const inv = useInvalidate(ws);
  return useMutation({ mutationFn: (body: CategoryInput) => c.categories.create(ws, body), onSuccess: () => inv("categories") });
}

export function useUpdateCategory(ws: string) {
  const c = useFolioClient();
  const inv = useInvalidate(ws);
  return useMutation({ mutationFn: (v: { id: string; patch: CategoryPatch }) => c.categories.update(ws, v.id, v.patch), onSuccess: () => inv("categories") });
}

export function useMoveCategory(ws: string) {
  const c = useFolioClient();
  const inv = useInvalidate(ws);
  return useMutation({ mutationFn: (v: { id: string; move: MoveCategoryInput }) => c.categories.move(ws, v.id, v.move), onSuccess: () => inv("categories") });
}

export function useDeleteCategory(ws: string) {
  const c = useFolioClient();
  const inv = useInvalidate(ws);
  return useMutation({
    mutationFn: (v: { id: string; mode?: "archive" | "delete"; reassignTo?: string }) => c.categories.remove(ws, v.id, v),
    onSuccess: () => inv("categories"),
  });
}

export function useModifiers(ws: string, o: { includeArchived?: boolean } = {}) {
  const c = useFolioClient();
  return useQuery({ queryKey: folioKeys.modifiers(ws, !!o.includeArchived), queryFn: () => c.modifiers.list(ws, o), staleTime: 60_000 });
}

export function useSaveModifier(ws: string) {
  const c = useFolioClient();
  const inv = useInvalidate(ws);
  return useMutation({
    mutationFn: (v: { id?: string; body: ModifierInput }) => (v.id ? c.modifiers.update(ws, v.id, v.body) : c.modifiers.create(ws, v.body)),
    onSuccess: () => inv("modifiers"),
  });
}

export function useDeleteModifier(ws: string) {
  const c = useFolioClient();
  const inv = useInvalidate(ws);
  return useMutation({ mutationFn: (v: { id: string; mode?: "archive" | "delete" }) => c.modifiers.remove(ws, v.id, v), onSuccess: () => inv("modifiers") });
}

// ---------------------------------------------------------------- bills

export function useBills(ws: string, filter: BillListFilter = {}) {
  const c = useFolioClient();
  return useQuery({ queryKey: folioKeys.bills(ws, filter), queryFn: ({ signal }) => c.bills.list(ws, filter, signal) });
}

export function useBill(ws: string, id: string | undefined) {
  const c = useFolioClient();
  return useQuery({ queryKey: folioKeys.bill(ws, id ?? ""), queryFn: () => c.bills.get(ws, id!), enabled: !!id });
}

export function useCreateBill(ws: string) {
  const c = useFolioClient();
  const qc = useQueryClient();
  const inv = useInvalidate(ws);
  return useMutation({
    mutationFn: (body: BillInput) => c.bills.create(ws, body),
    onSuccess: async (bill) => {
      qc.setQueryData(folioKeys.bill(ws, bill.id), bill);
      await inv("bills");
    },
  });
}

export function useUpdateBill(ws: string) {
  const c = useFolioClient();
  const qc = useQueryClient();
  const inv = useInvalidate(ws);
  return useMutation({
    mutationFn: (v: { id: string; body: BillInput }) => c.bills.update(ws, v.id, v.body),
    onSuccess: async (bill) => {
      qc.setQueryData(folioKeys.bill(ws, bill.id), bill);
      await inv("bills");
    },
  });
}

export function useDeleteBill(ws: string) {
  const c = useFolioClient();
  const inv = useInvalidate(ws);
  return useMutation({ mutationFn: (id: string) => c.bills.remove(ws, id), onSuccess: () => inv("bills") });
}

export function useReconcileBill(ws: string) {
  const c = useFolioClient();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { id: string; reconciled?: boolean }) => c.bills.reconcile(ws, v.id, v.reconciled),
    onSuccess: async (bill) => {
      qc.setQueryData(folioKeys.bill(ws, bill.id), bill);
      await Promise.all([qc.invalidateQueries({ queryKey: folioKeys.billsAll(ws) }), qc.invalidateQueries({ queryKey: folioKeys.ledgerAll(ws) })]);
    },
  });
}

/** Top-5 mapping history for an item (default + up to 4 chips). */
export function useMappingSuggestions(ws: string, merchant: string, rawName: string) {
  const c = useFolioClient();
  return useQuery({
    queryKey: folioKeys.suggestions(ws, merchant, rawName),
    queryFn: ({ signal }) => c.mappings.suggest(ws, merchant, rawName, signal),
    enabled: rawName.trim().length > 0,
    staleTime: 30_000,
  });
}

// ---------------------------------------------------------------- attachments & scans

export function useUploadAttachments(ws: string) {
  const c = useFolioClient();
  return useMutation({ mutationFn: (v: { files: readonly UploadFile[]; billId?: string }) => c.attachments.upload(ws, attachmentForm(v.files, v.billId)) });
}

export function useAttachmentUrl(ws: string, id: string | undefined) {
  const c = useFolioClient();
  // Signed URLs live 5 minutes server-side; refresh well before.
  return useQuery({ queryKey: ["folio", "ws", ws, "attachments", id, "url"], queryFn: () => c.attachments.url(ws, id!), enabled: !!id, staleTime: 3 * 60_000 });
}

export function useCreateScan(ws: string) {
  const c = useFolioClient();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (attachmentIds: string[]) => c.scans.create(ws, { attachment_ids: attachmentIds }),
    onSuccess: (job) => qc.setQueryData(folioKeys.scan(ws, job.id), job),
  });
}

/**
 * Live scan job: initial GET plus an SSE subscription (polling fallback) that
 * writes every update into the query cache. Stops at completed / failed.
 */
const scanRank: Record<ScanJob["status"], number> = { pending: 0, processing: 1, completed: 2, failed: 2 };

/** Keeps a scan job monotonic: a late, older response never overwrites newer state. */
export function mergeScanJob(prev: ScanJob | undefined, next: ScanJob): ScanJob {
  return prev && prev.id === next.id && scanRank[prev.status] > scanRank[next.status] ? prev : next;
}

export function useScanJob(ws: string, scanId: string | undefined, o: Omit<SubscribeScanOptions, "signal" | "onUpdate"> = {}) {
  const c = useFolioClient();
  const qc = useQueryClient();
  const key = folioKeys.scan(ws, scanId ?? "");
  const query = useQuery({
    queryKey: key,
    queryFn: async ({ signal }) => {
      const fetched = await c.scans.get(ws, scanId!, signal);
      // Read the cache AFTER the response: the stream may have advanced it meanwhile.
      return mergeScanJob(qc.getQueryData<ScanJob>(key), fetched);
    },
    enabled: !!scanId,
    staleTime: Infinity,
  });
  const status = query.data?.status;
  const done = status === "completed" || status === "failed";
  // A hard subscription failure (401 / 403 / 404) is surfaced, never swallowed
  // into an endless spinner.
  const [streamError, setStreamError] = useState<Error | null>(null);
  useEffect(() => {
    if (!scanId || done) return;
    setStreamError(null);
    const ac = new AbortController();
    subscribeScan(c, ws, scanId, {
      ...o,
      signal: ac.signal,
      onUpdate: (job: ScanJob) => qc.setQueryData<ScanJob>(key, (prev) => mergeScanJob(prev, job)),
    }).catch((e: unknown) => {
      if ((e as { name?: string }).name !== "AbortError") setStreamError(e instanceof Error ? e : new Error(String(e)));
    });
    return () => ac.abort();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [c, qc, ws, scanId, done]);
  return { ...query, streamError };
}

// ---------------------------------------------------------------- recurring

export function useRecurringTemplates(ws: string, o: { includeInactive?: boolean } = {}) {
  const c = useFolioClient();
  return useQuery({ queryKey: folioKeys.recurring(ws, !!o.includeInactive), queryFn: () => c.recurring.list(ws, o) });
}

export function useSaveRecurring(ws: string) {
  const c = useFolioClient();
  const inv = useInvalidate(ws);
  return useMutation({
    mutationFn: (v: { id?: string; body: RecurringInput }) => (v.id ? c.recurring.update(ws, v.id, v.body) : c.recurring.create(ws, v.body)),
    onSuccess: () => inv("recurring"),
  });
}

export function useDeleteRecurring(ws: string) {
  const c = useFolioClient();
  const inv = useInvalidate(ws);
  return useMutation({ mutationFn: (id: string) => c.recurring.remove(ws, id), onSuccess: () => inv("recurring") });
}

/** Pending recurring strip (lazily materialized drafts for the month). */
export function usePendingRecurring(ws: string, month?: string) {
  const c = useFolioClient();
  return useQuery({ queryKey: folioKeys.pending(ws, month), queryFn: () => c.recurring.pending(ws, month) });
}

/** One-tap confirm (optionally with amount / note / date overrides). */
export function useConfirmRecurring(ws: string) {
  const c = useFolioClient();
  const inv = useInvalidate(ws);
  return useMutation({
    mutationFn: (v: { templateId: string; body?: ConfirmRecurringInput }) => c.recurring.confirm(ws, v.templateId, v.body),
    onSuccess: () => inv("recurring"),
  });
}

// ---------------------------------------------------------------- ledger & analytics

export function useLedger(ws: string, month?: string, umbrellaIds: readonly string[] = []) {
  const c = useFolioClient();
  return useQuery({ queryKey: folioKeys.ledger(ws, month, umbrellaIds), queryFn: ({ signal }) => c.ledger.get(ws, month, umbrellaIds, signal) });
}

export function useAnalyticsOverview(ws: string, o: { from?: string; to?: string; umbrellaIds?: readonly string[] } = {}) {
  const c = useFolioClient();
  return useQuery({ queryKey: folioKeys.analyticsOverview(ws, o.from, o.to, o.umbrellaIds), queryFn: () => c.analytics.overview(ws, o) });
}

export function useAnalyticsModifiers(ws: string, o: { from?: string; to?: string; umbrellaIds?: readonly string[] } = {}) {
  const c = useFolioClient();
  return useQuery({ queryKey: folioKeys.analyticsModifiers(ws, o.from, o.to, o.umbrellaIds), queryFn: () => c.analytics.modifiers(ws, o) });
}

export function useItemInflation(ws: string, o: { categoryId?: string; rawName?: string; months?: number; to?: string }) {
  const c = useFolioClient();
  return useQuery({
    queryKey: folioKeys.itemInflation(ws, o),
    queryFn: () => c.analytics.itemInflation(ws, o),
    enabled: !!(o.categoryId || o.rawName),
  });
}

export function useFxRate(from: string, to: string, date?: string) {
  const c = useFolioClient();
  return useQuery({ queryKey: folioKeys.fx(from, to, date), queryFn: () => c.fx.rate(from, to, date), enabled: from !== to, staleTime: Infinity });
}

// ---------------------------------------------------------------- GDPR export

export function useCreateExport(ws: string) {
  const c = useFolioClient();
  const qc = useQueryClient();
  return useMutation({ mutationFn: () => c.exports.create(ws), onSuccess: (job) => qc.setQueryData(folioKeys.exportJob(ws, job.id), job) });
}

/** Polls an export job until it completes or fails. */
export function useExportJob(ws: string, id: string | undefined, pollMs = 2000) {
  const c = useFolioClient();
  return useQuery({
    queryKey: folioKeys.exportJob(ws, id ?? ""),
    queryFn: () => c.exports.get(ws, id!),
    enabled: !!id,
    refetchInterval: (q) => (q.state.data && ["completed", "failed", "expired"].includes(q.state.data.status) ? false : pollMs),
  });
}

// ---------------------------------------------------------------- lookups (web + mobile)

export interface WorkspaceLookups {
  categories: Category[];
  categoryById: Map<string, Category>;
  options: CategoryOption[];
  umbrellas: Category[];
  modifiers: Modifier[];
  modifierById: Map<string, Modifier>;
  isLoading: boolean;
}

/** Categories + modifiers (archived included, for history) with id maps and picker options. */
export function useWorkspaceLookups(ws: string): WorkspaceLookups {
  const cats = useCategories(ws, { includeArchived: true });
  const mods = useModifiers(ws, { includeArchived: true });
  return useMemo(() => {
    const categories = cats.data?.categories ?? [];
    const modifiers = mods.data?.modifiers ?? [];
    return {
      categories,
      categoryById: new Map(categories.map((c) => [c.id, c])),
      options: categoryOptions(categories),
      umbrellas: categories.filter((c) => c.parent_id === null && !c.archived).sort((a, b) => a.sort_order - b.sort_order || a.name.localeCompare(b.name)),
      modifiers,
      modifierById: new Map(modifiers.map((m) => [m.id, m])),
      isLoading: cats.isLoading || mods.isLoading,
    };
  }, [cats.data, cats.isLoading, mods.data, mods.isLoading]);
}

/** "Essentials › Food › Fruits" for a category id. */
export function categoryPath(c: Category | undefined, byId: Map<string, Category>): string {
  if (!c) return "Uncategorized";
  return [...c.ancestor_ids.map((id) => byId.get(id)?.name ?? "…"), c.name].join(" › ");
}
