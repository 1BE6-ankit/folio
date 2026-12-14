import { readFileSync } from "node:fs";
import { resolve } from "node:path";

import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { createUserManager, shouldRedirectOnUnauthorized } from "../src/app/auth";
import { resolveConfig } from "../src/app/config";
import { Money } from "../src/components/ui";
import { renderTokensCss } from "../scripts/gen-tokens";

describe("runtime config", () => {
  it("prefers /config.json, then VITE_* env, then defaults; empty apiBaseUrl means same-origin", () => {
    expect(resolveConfig({}, {})).toEqual({ apiBaseUrl: "", keycloakUrl: "http://localhost:8180", realm: "folio", clientId: "folio-web" });
    expect(resolveConfig({}, { VITE_API_BASE_URL: "http://localhost:8080/" }).apiBaseUrl).toBe("http://localhost:8080");
    expect(resolveConfig({ apiBaseUrl: "" }, { VITE_API_BASE_URL: "http://localhost:8080" }).apiBaseUrl).toBe("");
    expect(resolveConfig({ keycloakUrl: "https://id.example.eu", realm: "r" }, {})).toMatchObject({ keycloakUrl: "https://id.example.eu", realm: "r" });
  });
});

describe("auth", () => {
  it("uses the authorization-code flow (PKCE) with refresh-token renewal and session storage", () => {
    const um = createUserManager(resolveConfig({}, {}), "http://localhost:5173");
    expect(um.settings.authority).toBe("http://localhost:8180/realms/folio");
    expect(um.settings.client_id).toBe("folio-web");
    expect(um.settings.response_type).toBe("code");
    expect(um.settings.redirect_uri).toBe("http://localhost:5173/callback");
    expect(um.settings.automaticSilentRenew).toBe(true);
  });
  it("redirects on 401 at most once every 30 s (no login loops)", () => {
    expect(shouldRedirectOnUnauthorized(1_000_000)).toBe(true);
    sessionStorage.setItem("folio.authRedirectAt", "1000000");
    expect(shouldRedirectOnUnauthorized(1_010_000)).toBe(false);
    expect(shouldRedirectOnUnauthorized(1_031_000)).toBe(true);
  });
});

describe("design tokens", () => {
  it("the committed tokens.css matches @folio/shared/tokens (run `pnpm --filter @folio/web tokens`)", () => {
    expect(readFileSync(resolve(__dirname, "../src/styles/tokens.css"), "utf8")).toBe(renderTokensCss());
  });
});

describe("<Money>", () => {
  it("renders tabular numerals with the locale's conventions", () => {
    render(
      <>
        <Money minor={123456} currency="EUR" locale="en-DE" />
        <Money minor={-2500} currency="USD" locale="en-US" />
        <Money minor={1500} currency="JPY" locale="de-DE" />
      </>,
    );
    const [eur, usd, jpy] = screen.getAllByTestId("money");
    expect(eur).toHaveClass("num");
    expect(eur!.textContent).toBe("1.234,56 €");
    expect(usd!.textContent).toBe("−$25.00");
    expect(jpy!.textContent).toBe("1.500 ¥");
  });
});
