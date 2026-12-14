import { categoryOptions, type CategoryOption } from "@folio/shared/features";
import { useCategories, useModifiers } from "@folio/shared/query";
import type { Category, Modifier, User, Workspace } from "@folio/shared/schemas";
import { createContext, useContext, useMemo, type ReactNode } from "react";

export interface WorkspaceState {
  wid: string;
  workspace: Workspace;
  workspaces: Workspace[];
  user: User;
  /** Number/date locale (from the profile; Settings changes it). */
  locale: string;
}

const WorkspaceContext = createContext<WorkspaceState | null>(null);

export function WorkspaceProvider({ value, children }: { value: WorkspaceState; children: ReactNode }) {
  return <WorkspaceContext.Provider value={value}>{children}</WorkspaceContext.Provider>;
}

export function useWorkspace(): WorkspaceState {
  const v = useContext(WorkspaceContext);
  if (!v) throw new Error("useWorkspace must be used inside a workspace route");
  return v;
}

/** The locale for <Money> outside a workspace (falls back to the profile). */
export function useNumberLocale(): string {
  return useContext(WorkspaceContext)?.locale ?? DEFAULT_NUMBER_LOCALE;
}

/** Folio's default profile locale: English UI, German number conventions. */
export const DEFAULT_NUMBER_LOCALE = "en-DE";

export const LAST_WORKSPACE_KEY = "folio.workspace";

export interface Lookups {
  categories: Category[];
  categoryById: Map<string, Category>;
  options: CategoryOption[];
  umbrellas: Category[];
  modifiers: Modifier[];
  modifierById: Map<string, Modifier>;
  isLoading: boolean;
}

/** Categories + modifiers with id maps (shared by most views). */
export function useLookups(): Lookups {
  const { wid } = useWorkspace();
  const cats = useCategories(wid, { includeArchived: true });
  const mods = useModifiers(wid, { includeArchived: true });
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

export function categoryPath(c: Category | undefined, byId: Map<string, Category>): string {
  if (!c) return "Uncategorized";
  return [...c.ancestor_ids.map((id) => byId.get(id)?.name ?? "…"), c.name].join(" › ");
}
