/**
 * Build-time config (Expo inlines EXPO_PUBLIC_* from apps/mobile/.env). The
 * defaults reach the native dev stack from the iOS Simulator; on the Android
 * emulator run `adb reverse tcp:8080 tcp:8080 && adb reverse tcp:8180 tcp:8180`
 * so "localhost" (and therefore the token issuer) stays the same.
 */
export interface MobileConfig {
  apiBaseUrl: string;
  keycloakUrl: string;
  realm: string;
  clientId: string;
  /** Keycloak identity providers offered as buttons (kc_idp_hint), e.g. "google,apple". */
  idpHints: string[];
}

export function resolveMobileConfig(env: Record<string, string | undefined>): MobileConfig {
  const trim = (s: string) => s.replace(/\/+$/, "");
  return {
    apiBaseUrl: trim(env.EXPO_PUBLIC_API_BASE_URL || "http://localhost:8080"),
    keycloakUrl: trim(env.EXPO_PUBLIC_KEYCLOAK_URL || "http://localhost:8180"),
    realm: env.EXPO_PUBLIC_KEYCLOAK_REALM || "folio",
    clientId: env.EXPO_PUBLIC_KEYCLOAK_CLIENT_ID || "folio-mobile",
    idpHints: (env.EXPO_PUBLIC_KEYCLOAK_IDPS ?? "").split(",").map((s) => s.trim()).filter(Boolean),
  };
}

// Static member access so Expo can inline the values at build time.
export const config = resolveMobileConfig({
  EXPO_PUBLIC_API_BASE_URL: process.env.EXPO_PUBLIC_API_BASE_URL,
  EXPO_PUBLIC_KEYCLOAK_URL: process.env.EXPO_PUBLIC_KEYCLOAK_URL,
  EXPO_PUBLIC_KEYCLOAK_REALM: process.env.EXPO_PUBLIC_KEYCLOAK_REALM,
  EXPO_PUBLIC_KEYCLOAK_CLIENT_ID: process.env.EXPO_PUBLIC_KEYCLOAK_CLIENT_ID,
  EXPO_PUBLIC_KEYCLOAK_IDPS: process.env.EXPO_PUBLIC_KEYCLOAK_IDPS,
});
