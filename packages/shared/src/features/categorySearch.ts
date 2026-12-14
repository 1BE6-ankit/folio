import type { Category } from "../schemas";

export interface CategoryOption {
  id: string;
  name: string;
  path: string[]; // names from umbrella to this node
  label: string; // "Essentials › Food › Fruits"
  depth: number;
  parentId: string | null;
  rootId: string;
  color: string;
  archived: boolean;
}

export const PATH_SEPARATOR = " › ";

/** Options in tree order with full paths (for pickers and search). */
export function categoryOptions(categories: readonly Category[], includeArchived = false): CategoryOption[] {
  const byId = new Map(categories.map((c) => [c.id, c]));
  const out: CategoryOption[] = [];
  for (const c of categories) {
    if (c.archived && !includeArchived) continue;
    const path = [...c.ancestor_ids.map((id) => byId.get(id)?.name ?? "…"), c.name];
    out.push({ id: c.id, name: c.name, path, label: path.join(PATH_SEPARATOR), depth: c.depth, parentId: c.parent_id, rootId: c.root_umbrella_id, color: c.effective_color, archived: c.archived });
  }
  // Tree order: sort by the sequence of (sort_order, name) along the path.
  const keyOf = (c: Category) => [...c.ancestor_ids, c.id].map((id) => {
    const n = byId.get(id);
    return `${String((n?.sort_order ?? 0) + 100000).padStart(7, "0")}:${(n?.name ?? "").toLowerCase()}`;
  }).join("/");
  const keys = new Map(categories.map((c) => [c.id, keyOf(c)]));
  return out.sort((a, b) => (keys.get(a.id)! < keys.get(b.id)! ? -1 : keys.get(a.id)! > keys.get(b.id)! ? 1 : 0));
}

/** Lower-case and strip diacritics ("Müller" -> "muller", "ß" -> "ss"). */
export function foldText(s: string): string {
  let t = s.toLowerCase().replace(/ß/g, "ss");
  if (typeof t.normalize === "function") t = t.normalize("NFD").replace(/[̀-ͯ]/g, "");
  return t.replace(/ä/g, "a").replace(/ö/g, "o").replace(/ü/g, "u");
}

function subsequence(needle: string, hay: string): boolean {
  let i = 0;
  for (const ch of hay) if (ch === needle[i]) i++;
  return i === needle.length;
}

function score(opt: CategoryOption, token: string): number {
  const name = foldText(opt.name);
  const label = foldText(opt.label);
  if (name === token) return 100;
  if (name.startsWith(token)) return 80;
  if (name.split(/[\s/&-]+/).some((w) => w.startsWith(token))) return 70;
  if (name.includes(token)) return 60;
  if (label.includes(token)) return 40;
  if (token.length >= 2 && subsequence(token, name)) return 20;
  return 0;
}

/**
 * Fuzzy category search over names and full paths: every query word must
 * match; exact / prefix name matches rank first, shallower nodes break ties.
 */
export function searchCategories(options: readonly CategoryOption[], query: string, limit = 30): CategoryOption[] {
  const tokens = foldText(query).split(/\s+/).filter(Boolean);
  if (tokens.length === 0) return options.slice(0, limit);
  const scored: { opt: CategoryOption; s: number; i: number }[] = [];
  options.forEach((opt, i) => {
    let s = 0;
    for (const t of tokens) {
      const v = score(opt, t);
      if (v === 0) return;
      s += v;
    }
    scored.push({ opt, s: s - opt.depth, i });
  });
  return scored.sort((a, b) => b.s - a.s || a.i - b.i).slice(0, limit).map((x) => x.opt);
}
