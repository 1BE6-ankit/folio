import { categoryPath, useWorkspaceLookups, type WorkspaceLookups } from "@folio/shared/query";
import type { User, Workspace } from "@folio/shared/schemas";
import { createContext, useContext, type ReactNode } from "react";

export interface WorkspaceState {
  wid: string;
  workspace: Workspace;
  workspaces: Workspace[];
  user: User;
  /** Number/date locale from the profile (Settings › Number format). */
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

export const DEFAULT_NUMBER_LOCALE = "en-DE";
export const LAST_WORKSPACE_KEY = "folio.workspace";
export const useNumberLocale = () => useContext(WorkspaceContext)?.locale ?? DEFAULT_NUMBER_LOCALE;
export const useLookups = (): WorkspaceLookups => useWorkspaceLookups(useWorkspace().wid);
export { categoryPath };
