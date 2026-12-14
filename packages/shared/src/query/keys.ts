import type { BillListFilter } from "../api/client";

/** Query keys, scoped per workspace so switching workspaces never mixes caches. */
export const folioKeys = {
  all: ["folio"] as const,
  me: () => ["folio", "me"] as const,
  workspaces: () => ["folio", "workspaces"] as const,
  workspace: (ws: string) => ["folio", "ws", ws] as const,
  categories: (ws: string, includeArchived = false) => ["folio", "ws", ws, "categories", { includeArchived }] as const,
  modifiers: (ws: string, includeArchived = false) => ["folio", "ws", ws, "modifiers", { includeArchived }] as const,
  billsAll: (ws: string) => ["folio", "ws", ws, "bills"] as const,
  bills: (ws: string, filter: BillListFilter = {}) => ["folio", "ws", ws, "bills", "list", filter] as const,
  bill: (ws: string, id: string) => ["folio", "ws", ws, "bills", "detail", id] as const,
  suggestionsAll: (ws: string) => ["folio", "ws", ws, "suggestions"] as const,
  suggestions: (ws: string, merchant: string, rawName: string) => ["folio", "ws", ws, "suggestions", merchant, rawName] as const,
  recurringAll: (ws: string) => ["folio", "ws", ws, "recurring"] as const,
  recurring: (ws: string, includeInactive = false) => ["folio", "ws", ws, "recurring", "templates", { includeInactive }] as const,
  pending: (ws: string, month: string | undefined) => ["folio", "ws", ws, "recurring", "pending", month ?? "current"] as const,
  ledgerAll: (ws: string) => ["folio", "ws", ws, "ledger"] as const,
  ledger: (ws: string, month: string | undefined, umbrellaIds: readonly string[] = []) =>
    ["folio", "ws", ws, "ledger", month ?? "current", [...umbrellaIds].sort()] as const,
  analyticsAll: (ws: string) => ["folio", "ws", ws, "analytics"] as const,
  analyticsOverview: (ws: string, from?: string, to?: string, umbrellaIds: readonly string[] = []) =>
    ["folio", "ws", ws, "analytics", "overview", from ?? "", to ?? "", [...umbrellaIds].sort()] as const,
  analyticsModifiers: (ws: string, from?: string, to?: string, umbrellaIds: readonly string[] = []) =>
    ["folio", "ws", ws, "analytics", "modifiers", from ?? "", to ?? "", [...umbrellaIds].sort()] as const,
  itemInflation: (ws: string, o: { categoryId?: string | undefined; rawName?: string | undefined; months?: number | undefined; to?: string | undefined }) =>
    ["folio", "ws", ws, "analytics", "inflation", o.categoryId ?? "", o.rawName ?? "", o.months ?? 12, o.to ?? ""] as const,
  scan: (ws: string, id: string) => ["folio", "ws", ws, "scans", id] as const,
  exportJob: (ws: string, id: string) => ["folio", "ws", ws, "exports", id] as const,
  fx: (from: string, to: string, date?: string) => ["folio", "fx", from, to, date ?? "today"] as const,
};

/** What each kind of write makes stale. */
export type Invalidation = "bills" | "categories" | "modifiers" | "recurring" | "workspace";

export function staleKeys(ws: string, kind: Invalidation): readonly (readonly unknown[])[] {
  switch (kind) {
    case "bills": // totals, rollups, mapping history and drafts all move
      return [folioKeys.billsAll(ws), folioKeys.ledgerAll(ws), folioKeys.analyticsAll(ws), folioKeys.recurringAll(ws), folioKeys.suggestionsAll(ws)];
    case "categories": // names / colors / baseline flags appear everywhere
      return [folioKeys.categories(ws).slice(0, 4), folioKeys.billsAll(ws), folioKeys.ledgerAll(ws), folioKeys.analyticsAll(ws), folioKeys.suggestionsAll(ws), folioKeys.recurringAll(ws)];
    case "modifiers":
      return [folioKeys.modifiers(ws).slice(0, 4), folioKeys.billsAll(ws), folioKeys.analyticsAll(ws), folioKeys.suggestionsAll(ws)];
    case "recurring":
      return [folioKeys.recurringAll(ws), folioKeys.billsAll(ws), folioKeys.ledgerAll(ws), folioKeys.analyticsAll(ws)];
    case "workspace":
      return [folioKeys.workspace(ws), folioKeys.me(), folioKeys.workspaces()];
  }
}
