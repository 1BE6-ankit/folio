import { Logo } from "../components/Logo";
import { Button } from "../components/ui";

/** Signed-out screen. In dev, shows the seeded Keycloak test user. */
export function Landing({ onSignIn }: { onSignIn: () => void }) {
  return (
    <div className="flex min-h-full flex-col items-center justify-center px-6">
      <div className="w-full max-w-sm text-center">
        <div className="mb-10 flex justify-center">
          <Logo />
        </div>
        <h1 className="text-3xl font-semibold tracking-tight">Every receipt, understood.</h1>
        <p className="mt-3 text-muted">Scan bills, split them, and see where your money really goes — item by item.</p>
        <Button variant="primary" size="lg" className="mt-8 w-full justify-center" onClick={onSignIn}>
          Sign in
        </Button>
        {import.meta.env.DEV && (
          <div className="mt-8 rounded-2xl border border-dashed border-hairline p-4 text-left text-[13px] text-muted">
            <p className="font-semibold text-fg">Local dev quick login</p>
            <p className="mt-1">
              Keycloak test user <code className="text-fg">dev@folio.local</code>; its password is in <code>infra/keycloak/folio-realm.json</code> (see README › Web app).
            </p>
          </div>
        )}
      </div>
    </div>
  );
}
