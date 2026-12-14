import { createContext, useContext, type ReactNode } from "react";

import type { FolioClient } from "../api/client";

const FolioClientContext = createContext<FolioClient | null>(null);

/**
 * Provides the Folio API client to the shared hooks. Apps own their
 * QueryClientProvider (and its defaults); this only injects the client.
 */
export function FolioApiProvider({ client, children }: { client: FolioClient; children: ReactNode }) {
  return <FolioClientContext.Provider value={client}>{children}</FolioClientContext.Provider>;
}

export function useFolioClient(): FolioClient {
  const c = useContext(FolioClientContext);
  if (!c) throw new Error("useFolioClient: wrap the app in <FolioApiProvider client={...}>");
  return c;
}
