import { colors } from "@folio/shared/tokens";

import { resolveMobileConfig } from "../src/lib/config";
import { hexToChannels, themeVariables } from "../src/theme/vars";

describe("mobile config", () => {
  it("defaults to the native dev stack and the folio-mobile PKCE client", () => {
    expect(resolveMobileConfig({})).toEqual({ apiBaseUrl: "http://localhost:8080", keycloakUrl: "http://localhost:8180", realm: "folio", clientId: "folio-mobile", idpHints: [] });
    expect(resolveMobileConfig({ EXPO_PUBLIC_API_BASE_URL: "https://api.folio.example/", EXPO_PUBLIC_KEYCLOAK_IDPS: "google, apple" })).toMatchObject({ apiBaseUrl: "https://api.folio.example", idpHints: ["google", "apple"] });
  });
});

describe("theme variables", () => {
  it("come from @folio/shared/tokens (same source as the web stylesheet)", () => {
    expect(hexToChannels("#10B981")).toBe("16 185 129");
    expect(hexToChannels("rgba(0,0,0,0.5)")).toBeNull();
    const dark = themeVariables("dark");
    const light = themeVariables("light");
    expect(dark["--folio-bg"]).toBe(hexToChannels(colors.dark.background));
    expect(light["--folio-bg"]).toBe(hexToChannels(colors.light.background));
    expect(dark["--folio-hairline"]).toBe(colors.dark.hairline);
  });
});
