import { UserManager, WebStorageStateStore, type User } from "oidc-client-ts";
import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";

import type { FolioConfig } from "./config";

/**
 * Keycloak OIDC: authorization code + PKCE (S256) for the public folio-web
 * client. Tokens live in sessionStorage (per tab, gone on close); renewal uses
 * the refresh token, not a hidden iframe (third-party cookies break that).
 */
export function createUserManager(cfg: FolioConfig, origin = window.location.origin): UserManager {
  return new UserManager({
    authority: `${cfg.keycloakUrl}/realms/${cfg.realm}`,
    client_id: cfg.clientId,
    redirect_uri: `${origin}/callback`,
    post_logout_redirect_uri: `${origin}/`,
    response_type: "code",
    scope: "openid profile email",
    automaticSilentRenew: true,
    monitorSession: false,
    userStore: new WebStorageStateStore({ store: window.sessionStorage }),
  });
}

export interface AuthState {
  user: User | null;
  getAccessToken: () => Promise<string | null>;
  signIn: (returnTo?: string) => Promise<void>;
  signOut: () => Promise<void>;
  /** Clears the local session without contacting Keycloak (erased accounts). */
  forget: () => Promise<void>;
}

export const AuthContext = createContext<AuthState | null>(null);

export function useAuth(): AuthState {
  const v = useContext(AuthContext);
  if (!v) throw new Error("useAuth must be used inside <AuthProvider>");
  return v;
}

const RETURN_KEY = "folio.returnTo";
const LOOP_KEY = "folio.authRedirectAt";

// React StrictMode mounts twice in dev; the code can only be redeemed once.
let callbackPromise: Promise<User> | null = null;
function handleCallbackOnce(um: UserManager): Promise<User> {
  callbackPromise ??= um.signinRedirectCallback();
  return callbackPromise;
}

/** For tests. */
export function resetAuthCallbackForTests() {
  callbackPromise = null;
}

type Phase = { kind: "loading" } | { kind: "signedOut" } | { kind: "signedIn"; user: User } | { kind: "error"; message: string };

export function AuthProvider({ userManager, children, signedOut }: { userManager: UserManager; children: ReactNode; signedOut: (signIn: () => void) => ReactNode }) {
  const [phase, setPhase] = useState<Phase>({ kind: "loading" });

  useEffect(() => {
    let cancelled = false;
    const done = (p: Phase) => {
      if (!cancelled) setPhase(p);
    };
    (async () => {
      if (window.location.pathname === "/callback") {
        try {
          const user = await handleCallbackOnce(userManager);
          const returnTo = sessionStorage.getItem(RETURN_KEY) ?? "/";
          sessionStorage.removeItem(RETURN_KEY);
          window.history.replaceState(null, "", returnTo.startsWith("/") && !returnTo.startsWith("//") ? returnTo : "/");
          done({ kind: "signedIn", user });
        } catch (e) {
          done({ kind: "error", message: e instanceof Error ? e.message : String(e) });
        }
        return;
      }
      let user = await userManager.getUser();
      if (user?.expired && user.refresh_token) {
        user = await userManager.signinSilent().catch(() => null);
      }
      done(user && !user.expired ? { kind: "signedIn", user } : { kind: "signedOut" });
    })();
    const onLoaded = (u: User) => done({ kind: "signedIn", user: u });
    const onUnloaded = () => done({ kind: "signedOut" });
    const onRenewError = () => void userManager.removeUser();
    userManager.events.addUserLoaded(onLoaded);
    userManager.events.addUserUnloaded(onUnloaded);
    userManager.events.addSilentRenewError(onRenewError);
    return () => {
      cancelled = true;
      userManager.events.removeUserLoaded(onLoaded);
      userManager.events.removeUserUnloaded(onUnloaded);
      userManager.events.removeSilentRenewError(onRenewError);
    };
  }, [userManager]);

  const signIn = useCallback(
    async (returnTo?: string) => {
      sessionStorage.setItem(RETURN_KEY, returnTo ?? `${window.location.pathname}${window.location.search}`);
      sessionStorage.setItem(LOOP_KEY, String(Date.now()));
      await userManager.signinRedirect();
    },
    [userManager],
  );

  const value = useMemo<AuthState>(
    () => ({
      user: phase.kind === "signedIn" ? phase.user : null,
      getAccessToken: async () => {
        let u = await userManager.getUser();
        if (u?.expired && u.refresh_token) u = await userManager.signinSilent().catch(() => null);
        return u && !u.expired ? u.access_token : null;
      },
      signIn,
      signOut: async () => {
        const u = await userManager.getUser();
        await userManager.signoutRedirect(u?.id_token ? { id_token_hint: u.id_token } : {});
      },
      forget: async () => {
        await userManager.removeUser();
      },
    }),
    [phase, signIn, userManager],
  );

  if (phase.kind === "loading") return <FullPageMessage title="Signing you in…" busy />;
  if (phase.kind === "error")
    return (
      <FullPageMessage title="Sign-in failed" body={phase.message}>
        <button className="mt-6 rounded-full bg-fg px-5 py-2.5 text-sm font-semibold text-bg" onClick={() => void signIn("/")}>
          Try again
        </button>
      </FullPageMessage>
    );
  return <AuthContext.Provider value={value}>{phase.kind === "signedOut" ? signedOut(() => void signIn()) : children}</AuthContext.Provider>;
}

/**
 * A 401 from the API sends the user to Keycloak once; a second 401 within 30s
 * means the token is rejected for another reason, so we stop instead of looping.
 */
export function shouldRedirectOnUnauthorized(now = Date.now()): boolean {
  const last = Number(sessionStorage.getItem(LOOP_KEY) ?? 0);
  return now - last > 30_000;
}

export function FullPageMessage({ title, body, busy, children }: { title: string; body?: string; busy?: boolean; children?: ReactNode }) {
  return (
    <div className="flex min-h-full flex-col items-center justify-center px-6 text-center">
      {busy && <span className="mb-5 size-6 animate-spin rounded-full border-2 border-hairline border-t-fg" aria-hidden />}
      <h1 className="text-lg font-semibold">{title}</h1>
      {body && <p className="mt-2 max-w-md text-sm text-muted">{body}</p>}
      {children}
    </div>
  );
}
