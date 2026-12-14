import { Redirect } from "expo-router";
import { Text, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";

import { useAuth } from "../src/lib/auth";
import { config } from "../src/lib/config";
import { Logo } from "../src/ui/Logo";
import { Button } from "../src/ui/core";

const IDP_LABEL: Record<string, string> = { google: "Continue with Google", apple: "Continue with Apple" };

export default function SignIn() {
  const { status, signIn, error } = useAuth();
  const insets = useSafeAreaInsets();
  if (status === "signedIn") return <Redirect href="/" />;
  return (
    <View className="flex-1 justify-center bg-bg px-8" style={{ paddingBottom: insets.bottom }}>
      <View className="mb-10 items-center">
        <Logo />
      </View>
      <Text className="text-center text-[30px] font-semibold tracking-tight text-fg">Every receipt, understood.</Text>
      <Text className="mt-3 text-center text-[15px] text-muted">Scan bills, split them, and see where your money really goes — item by item.</Text>
      <Button className="mt-10" size="lg" variant="primary" title="Sign in" onPress={() => void signIn()} />
      {config.idpHints.map((idp) => (
        <Button key={idp} className="mt-3" size="lg" title={IDP_LABEL[idp] ?? `Continue with ${idp}`} onPress={() => void signIn(idp)} />
      ))}
      {error ? <Text accessibilityRole="alert" className="mt-4 text-center text-[13px] text-negative">{error}</Text> : null}
      {__DEV__ ? (
        <View className="mt-10 rounded-2xl border border-dashed border-hairline p-4">
          <Text className="text-[13px] font-semibold text-fg">Local dev quick login</Text>
          <Text className="mt-1 text-[13px] text-muted">Keycloak test user dev@folio.local; its password is in infra/keycloak/folio-realm.json (README › Mobile app).</Text>
        </View>
      ) : null}
    </View>
  );
}
