import { render, screen, waitFor } from "@testing-library/react-native";
import * as SecureStore from "expo-secure-store";
import { Text } from "react-native";

import { AuthProvider, useAuth } from "../src/lib/auth";

const mockRefresh = jest.fn();
const mockDiscovery = jest.fn();
jest.mock("expo-auth-session", () => {
  class TokenError extends Error {
    params: Record<string, string>;
    code: string;
    constructor(p: { error: string }) {
      super(p.error);
      this.params = p;
      this.code = p.error;
    }
  }
  return {
    TokenError,
    fetchDiscoveryAsync: (...a: unknown[]) => mockDiscovery(...a),
    refreshAsync: (...a: unknown[]) => mockRefresh(...a),
    makeRedirectUri: () => "folio://callback",
    ResponseType: { Code: "code" },
    TokenTypeHint: { RefreshToken: "refresh_token" },
    revokeAsync: jest.fn(),
  };
});

function Status() {
  const { status } = useAuth();
  return <Text testID="status">{status}</Text>;
}

const KEY = "folio.refreshToken";

beforeEach(async () => {
  mockRefresh.mockReset();
  mockDiscovery.mockReset();
  mockDiscovery.mockResolvedValue({ tokenEndpoint: "http://kc/token" });
  await SecureStore.setItemAsync(KEY, "offline-token");
});

describe("session restore", () => {
  it("keeps the offline token and the session when the network is down", async () => {
    mockRefresh.mockRejectedValue(new TypeError("Network request failed"));
    await render(<AuthProvider><Status /></AuthProvider>);
    await waitFor(() => expect(screen.getByTestId("status").props.children).not.toBe("loading"));
    expect(screen.getByTestId("status").props.children).toBe("signedIn");
    expect(await SecureStore.getItemAsync(KEY)).toBe("offline-token");
  });

  it("keeps the token when Keycloak itself is unreachable (discovery fails)", async () => {
    mockDiscovery.mockRejectedValue(new TypeError("Network request failed"));
    await render(<AuthProvider><Status /></AuthProvider>);
    await waitFor(() => expect(screen.getByTestId("status").props.children).toBe("signedIn"));
    expect(await SecureStore.getItemAsync(KEY)).toBe("offline-token");
  });

  it("signs out and drops the token only when Keycloak rejects the grant", async () => {
    // eslint-disable-next-line @typescript-eslint/no-require-imports
    const { TokenError } = require("expo-auth-session");
    mockRefresh.mockRejectedValue(new TokenError({ error: "invalid_grant" }));
    await render(<AuthProvider><Status /></AuthProvider>);
    await waitFor(() => expect(screen.getByTestId("status").props.children).toBe("signedOut"));
    expect(await SecureStore.getItemAsync(KEY)).toBeNull();
  });

  it("restores a session from the offline token", async () => {
    mockRefresh.mockResolvedValue({ accessToken: "at", refreshToken: "offline-token-2", issuedAt: Math.floor(Date.now() / 1000), expiresIn: 300 });
    await render(<AuthProvider><Status /></AuthProvider>);
    await waitFor(() => expect(screen.getByTestId("status").props.children).toBe("signedIn"));
    expect(await SecureStore.getItemAsync(KEY)).toBe("offline-token-2");
  });
});
