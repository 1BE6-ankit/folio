import type { LedgerEntry, LedgerNode } from "../schemas";

/** A visible row of the Monthly Ledger Sheet. */
export type LedgerRow =
  | { kind: "node"; id: string; node: LedgerNode; depth: number; indent: number; hasChildren: boolean; expanded: boolean; rootColor: string }
  | { kind: "entry"; id: string; entry: LedgerEntry; depth: number; indent: number; parentId: string; rootColor: string };

/** Umbrellas expanded by default (one level open). */
export function defaultExpanded(umbrellas: readonly LedgerNode[]): Set<string> {
  return new Set(umbrellas.map((u) => u.category_id));
}

/** Every node id (expand all). */
export function allNodeIds(umbrellas: readonly LedgerNode[]): Set<string> {
  const out = new Set<string>();
  const walk = (n: LedgerNode) => {
    out.add(n.category_id);
    n.children.forEach(walk);
  };
  umbrellas.forEach(walk);
  return out;
}

/**
 * Flattens the umbrella → group → label tree into rows for a virtualizable
 * list. A node's own entries come before its children. Indentation is capped
 * so unlimited depth never pushes amounts off screen.
 */
export function flattenLedger(umbrellas: readonly LedgerNode[], expanded: ReadonlySet<string>, maxIndent = 5): LedgerRow[] {
  const rows: LedgerRow[] = [];
  const walk = (n: LedgerNode, depth: number, rootColor: string) => {
    const hasChildren = n.children.length > 0 || n.entries.length > 0;
    const open = expanded.has(n.category_id);
    rows.push({ kind: "node", id: `n:${n.category_id}`, node: n, depth, indent: Math.min(depth, maxIndent), hasChildren, expanded: open, rootColor });
    if (!open) return;
    n.entries.forEach((e, i) => {
      rows.push({ kind: "entry", id: `e:${n.category_id}:${e.bill_id}:${e.item_id ?? i}`, entry: e, depth: depth + 1, indent: Math.min(depth + 1, maxIndent), parentId: n.category_id, rootColor });
    });
    n.children.forEach((c) => walk(c, depth + 1, rootColor));
  };
  umbrellas.forEach((u) => walk(u, 0, u.color));
  return rows;
}

export function toggleExpanded(expanded: ReadonlySet<string>, id: string): Set<string> {
  const next = new Set(expanded);
  if (next.has(id)) next.delete(id);
  else next.add(id);
  return next;
}
