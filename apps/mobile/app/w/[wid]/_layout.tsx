import { errorMessage } from "@folio/shared/features";
import { useMe } from "@folio/shared/query";
import { Redirect, Stack, useLocalSearchParams } from "expo-router";
import { useEffect } from "react";

import { useAuth } from "../../../src/lib/auth";
import { useTheme } from "../../../src/lib/theme";
import { prefs } from "../../../src/lib/prefs";
import { LAST_WORKSPACE_KEY, WorkspaceProvider } from "../../../src/lib/workspace";
import { Spinner } from "../../../src/ui/core";
import { FullScreenMessage } from "../../../src/ui/Screen";

export default function WorkspaceLayout() {
  const { wid = "" } = useLocalSearchParams<{ wid: string }>();
  const { status } = useAuth();
  const { colors } = useTheme();
  const me = useMe({ enabled: status === "signedIn" });
  useEffect(() => {
    if (wid) void prefs.set(LAST_WORKSPACE_KEY, wid);
  }, [wid]);
  if (status === "signedOut") return <Redirect href="/sign-in" />;
  if (me.error) return <FullScreenMessage title="Folio could not load your profile" body={errorMessage(me.error)} />;
  if (!me.data) return <FullScreenMessage title="Loading…"><Spinner /></FullScreenMessage>;
  const workspace = me.data.workspaces.find((w) => w.id === wid);
  if (!workspace) return <Redirect href="/" />;
  return (
    <WorkspaceProvider value={{ wid, workspace, workspaces: me.data.workspaces, user: me.data.user, locale: me.data.user.locale }}>
      <Stack screenOptions={{ headerShown: false, contentStyle: { backgroundColor: colors.background } }}>
        <Stack.Screen name="(tabs)" />
        <Stack.Screen name="camera" options={{ presentation: "fullScreenModal", animation: "slide_from_bottom" }} />
      </Stack>
    </WorkspaceProvider>
  );
}
