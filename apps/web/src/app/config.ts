/**
 * Runtime configuration. One image serves k3d and GKE, so values are read at
 * startup from /config.json (a mounted ConfigMap in Kubernetes) and fall back
 * to the build-time VITE_* variables in development. An empty apiBaseUrl
 * means same-origin (the API behind the same ingress).
 */
export interface FolioConfig {
  apiBaseUrl: string;
  keycloakUrl: string;
  realm: string;
  clientId: string;
}

type Partial2<T> = { [K in keyof T]?: T[K] | undefined };

export function resolveConfig(file: Partial2<FolioConfig>, env: Record<string, string | undefined>): FolioConfig {
  const pick = (a: string | undefined, b: string | undefined, d: string) => (a !== undefined ? a : b !== undefined ? b : d);
  return {
    apiBaseUrl: pick(file.apiBaseUrl, env.VITE_API_BASE_URL, "").replace(/\/+$/, ""),
    keycloakUrl: pick(file.keycloakUrl, env.VITE_KEYCLOAK_URL, "http://localhost:8180").replace(/\/+$/, ""),
    realm: pick(file.realm, env.VITE_KEYCLOAK_REALM, "folio"),
    clientId: pick(file.clientId, env.VITE_KEYCLOAK_CLIENT_ID, "folio-web"),
  };
}

export async function loadConfig(): Promise<FolioConfig> {
  let file: Partial2<FolioConfig> = {};
  try {
    const res = await fetch("/config.json", { cache: "no-store" });
    if (res.ok && (res.headers.get("content-type") ?? "").includes("json")) file = (await res.json()) as Partial2<FolioConfig>;
  } catch {
    // No runtime config: use the build-time defaults.
  }
  return resolveConfig(file, import.meta.env as Record<string, string | undefined>);
}
