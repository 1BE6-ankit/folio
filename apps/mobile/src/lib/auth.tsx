import * as AuthSession from "expo-auth-session";
import * as WebBrowser from "expo-web-browser";
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";

import { config } from "./config";
import { prefs } from "./prefs";

WebBrowser.maybeCompleteAuthSession();

const REFRESH_KEY = "folio.refreshToken";
const issuer = `${config.keycloakUrl}/realms/${config.realm}`;

/**
 * Keycloak OIDC for the public folio-mobile client: authorization code + PKCE
 * (S256) in the system browser session; Google / Apple go through Keycloak
 * (kc_idp_hint). Only the (offline) refresh token is persisted — in the
 * keychain; access tokens live in memory and are refreshed single-flight.
 */
export interface AuthState {
  status: "loading" | "signedOut" | "signedIn";
  error: string | null;
  signIn: (idpHint?: string) => Promise<void>;
  signOut: () => Promise<void>;
  /** Drop the session locally (after account erasure). */
  forget: () => Promise<void>;
  /** The API rejected the access token (401): refresh before the next call. */
  invalidate: () => void;
  getAccessToken: () => Promise<string | null>;
}

export const AuthContext = createContext<AuthState | null>(null);

export function useAuth(): AuthState {
  const v = useContext(AuthContext);
  if (!v) throw new Error("useAuth must be used inside <AuthProvider>");
  return v;
}

export const redirectUri = () => AuthSession.makeRedirectUri({ scheme: "folio", path: "callback" });

/** Keycloak refused the refresh token itself: the session is over. */
function isRejected(e: unknown): boolean {
  if (!(e instanceof AuthSession.TokenError)) return false;
  const code = (e as { params?: Record<string, string>; code?: string }).params?.error ?? (e as { code?: string }).code;
  return code === "invalid_grant" || code === "invalid_client" || code === "unauthorized_client";
}

interface Session {
  accessToken: string;
  expiresAt: number;
}

export function AuthProvider({ children }: { children: ReactNode }) {
  const [status, setStatus] = useState<AuthState["status"]>("loading");
  const [error, setError] = useState<string | null>(null);
  const discovery = useRef<AuthSession.DiscoveryDocument | null>(null);
  const session = useRef<Session | null>(null);
  const refreshing = useRef<Promise<string | null> | null>(null);

  const discover = useCallback(async () => {
    discovery.current ??= await AuthSession.fetchDiscoveryAsync(issuer);
    return discovery.current;
  }, []);

  const adopt = useCallback(async (t: AuthSession.TokenResponse) => {
    session.current = { accessToken: t.accessToken, expiresAt: (t.issuedAt + (t.expiresIn ?? 60)) * 1000 };
    if (t.refreshToken) await prefs.set(REFRESH_KEY, t.refreshToken);
  }, []);

  const refresh = useCallback((): Promise<string | null> => {
    refreshing.current ??= (async () => {
      try {
        const refreshToken = await prefs.get(REFRESH_KEY);
        if (!refreshToken) return null;
        const t = await AuthSession.refreshAsync({ clientId: config.clientId, refreshToken }, await discover());
        await adopt(t);
        return t.accessToken;
      } catch (e) {
        session.current = null;
        if (isRejected(e)) {
          await prefs.set(REFRESH_KEY, null);
          setStatus("signedOut");
        }
        // Offline / Keycloak unreachable: keep the offline token; calls fail as "offline"
        // and the next one tries again.
        return null;
      } finally {
        refreshing.current = null;
      }
    })();
    return refreshing.current;
  }, [adopt, discover]);

  useEffect(() => {
    let alive = true;
    (async () => {
      if (await prefs.get(REFRESH_KEY)) await refresh();
      // Still holding a token (refreshed, or kept because the network is down) = signed in.
      const stillHeld = !!(await prefs.get(REFRESH_KEY));
      if (alive) setStatus(stillHeld ? "signedIn" : "signedOut");
    })().catch(() => alive && setStatus("signedOut"));
    return () => {
      alive = false;
    };
  }, [refresh]);

  const signIn = useCallback(
    async (idpHint?: string) => {
      setError(null);
      try {
        const d = await discover();
        const request = new AuthSession.AuthRequest({
          clientId: config.clientId,
          redirectUri: redirectUri(),
          scopes: ["openid", "profile", "email", "offline_access"],
          usePKCE: true,
          responseType: AuthSession.ResponseType.Code,
          ...(idpHint ? { extraParams: { kc_idp_hint: idpHint } } : {}),
        });
        const result = await request.promptAsync(d);
        if (result.type !== "success") {
          if (result.type === "error") setError(result.error?.message ?? "Sign-in failed");
          return;
        }
        const t = await AuthSession.exchangeCodeAsync(
          { clientId: config.clientId, code: result.params.code!, redirectUri: redirectUri(), extraParams: { code_verifier: request.codeVerifier! } },
          d,
        );
        await adopt(t);
        setStatus("signedIn");
      } catch (e) {
        setError(e instanceof Error ? e.message : String(e));
      }
    },
    [adopt, discover],
  );

  const forget = useCallback(async () => {
    session.current = null;
    await prefs.set(REFRESH_KEY, null);
    setStatus("signedOut");
  }, []);

  const signOut = useCallback(async () => {
    const refreshToken = await prefs.get(REFRESH_KEY);
    if (refreshToken) {
      try {
        // Revoking the offline token ends the Keycloak session for this device.
        await AuthSession.revokeAsync({ token: refreshToken, tokenTypeHint: AuthSession.TokenTypeHint.RefreshToken, clientId: config.clientId }, await discover());
      } catch {
        // offline: the token is dropped locally anyway
      }
    }
    await forget();
  }, [discover, forget]);

  const lastInvalidated = useRef(0);
  const invalidate = useCallback(() => {
    // A second 401 right after a fresh token means the API refuses this session.
    if (Date.now() - lastInvalidated.current < 15_000) {
      void forget();
      return;
    }
    lastInvalidated.current = Date.now();
    session.current = null;
  }, [forget]);

  const getAccessToken = useCallback(async () => {
    const s = session.current;
    if (s && s.expiresAt - Date.now() > 30_000) return s.accessToken;
    return refresh();
  }, [refresh]);

  const value = useMemo<AuthState>(() => ({ status, error, signIn, signOut, forget, invalidate, getAccessToken }), [status, error, signIn, signOut, forget, invalidate, getAccessToken]);
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}
