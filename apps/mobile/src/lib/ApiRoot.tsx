import { createFolioClient, isFolioApiError } from "@folio/shared/api";
import { FolioApiProvider } from "@folio/shared/query";
import { MutationCache, QueryCache, QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { useMemo, useState, type ReactNode } from "react";

import { Button } from "../ui/core";
import { FullScreenMessage } from "../ui/Screen";
import { ToastProvider } from "../ui/Toast";
import { useAuth } from "./auth";
import { config } from "./config";

export function createQueryClient(onGone: () => void): QueryClient {
  const onError = (e: unknown) => {
    if (isFolioApiError(e) && e.status === 410) onGone();
  };
  return new QueryClient({
    queryCache: new QueryCache({ onError }),
    mutationCache: new MutationCache({ onError }),
    defaultOptions: {
      queries: { staleTime: 30_000, retry: (n, e) => !(isFolioApiError(e) && e.status >= 400 && e.status < 500) && n < 2 },
      mutations: { retry: false },
    },
  });
}

/** API client + query cache for the signed-in user (a 401 that survives refresh signs out). */
export function ApiRoot({ children, fetchImpl, queryClient }: { children: ReactNode; fetchImpl?: typeof fetch; queryClient?: QueryClient }) {
  const auth = useAuth();
  const { getAccessToken, invalidate } = auth;
  const [gone, setGone] = useState(false);
  const [qc] = useState(() => queryClient ?? createQueryClient(() => setGone(true)));
  const client = useMemo(
    () =>
      createFolioClient({
        baseUrl: config.apiBaseUrl,
        getAccessToken,
        // A 401 drops only the in-memory access token; the offline token survives.
        onUnauthorized: () => invalidate(),
        ...(fetchImpl ? { fetch: fetchImpl } : {}),
      }),
    [getAccessToken, invalidate, fetchImpl],
  );
  if (gone)
    return (
      <FullScreenMessage title="This account was erased" body="All its data has been deleted. Sign in again to start a fresh account.">
        <Button className="mt-6" variant="primary" title="Sign out" onPress={() => void auth.forget().then(() => setGone(false))} />
      </FullScreenMessage>
    );
  return (
    <QueryClientProvider client={qc}>
      <FolioApiProvider client={client}>
        <ToastProvider>{children}</ToastProvider>
      </FolioApiProvider>
    </QueryClientProvider>
  );
}
