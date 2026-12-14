import { errorMessage } from "@folio/shared/features";
import { useMe } from "@folio/shared/query";
import { Redirect } from "expo-router";
import { useEffect, useState } from "react";

import { useAuth } from "../src/lib/auth";
import { prefs } from "../src/lib/prefs";
import { LAST_WORKSPACE_KEY } from "../src/lib/workspace";
import { Spinner } from "../src/ui/core";
import { FullScreenMessage } from "../src/ui/Screen";

/** Entry: signed out → sign-in; signed in → the first workspace. */
export default function Index() {
  const { status } = useAuth();
  const me = useMe({ enabled: status === "signedIn" });
  // Reopen the workspace used last (same behaviour as web).
  const [last, setLast] = useState<string | null | undefined>(undefined);
  useEffect(() => {
    void prefs.get(LAST_WORKSPACE_KEY).then(setLast);
  }, []);
  if (status === "loading") return <FullScreenMessage title="Folio"><Spinner /></FullScreenMessage>;
  if (status === "signedOut") return <Redirect href="/sign-in" />;
  if (me.error) return <FullScreenMessage title="Folio could not load your profile" body={errorMessage(me.error)} />;
  const ws = me.data?.workspaces.find((w) => w.id === last) ?? me.data?.workspaces[0];
  if (!me.data || last === undefined) return <FullScreenMessage title="Loading your workspace…"><Spinner /></FullScreenMessage>;
  if (!ws) return <FullScreenMessage title="No workspace" body="Your account has no workspace yet." />;
  return <Redirect href={`/w/${ws.id}`} />;
}
