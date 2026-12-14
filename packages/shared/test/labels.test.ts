import { describe, expect, it } from "vitest";

import { FolioApiError } from "../src/api";
import { compactLabel, dateLabel, errorMessage, monthLabel, normalizeKeypadDecimal, percentLabel } from "../src/features";
import { localeFormat, parseUserAmount } from "../src/math";

describe("keypad decimal mapping", () => {
  it("maps a US keypad '.' to the profile's ',' so en-DE users can type cents", () => {
    const profile = localeFormat("en-DE").decimal;
    const typed = normalizeKeypadDecimal("1.99", ".", profile);
    expect(typed).toBe("1,99");
    expect(parseUserAmount(typed, "EUR", "en-DE")).toBe(199);
  });
  it("leaves text alone when separators agree or input is ambiguous", () => {
    expect(normalizeKeypadDecimal("1,99", ",", ",")).toBe("1,99");
    expect(normalizeKeypadDecimal("12", ".", ",")).toBe("12");
    expect(normalizeKeypadDecimal("1.2.3", ".", ",")).toBe("1.2.3");
    expect(normalizeKeypadDecimal("1.234,5", ".", ",")).toBe("1.234,5");
    expect(normalizeKeypadDecimal("4,5", ",", ".")).toBe("4.5");
  });
});

describe("labels", () => {
  it("formats months, dates, percentages and compact numbers per locale", () => {
    expect(monthLabel("2026-12", "en-GB")).toBe("December 2026");
    expect(dateLabel("2026-12-03", "en-GB", new Date(Date.UTC(2026, 11, 14)))).toBe("3 Dec");
    expect(dateLabel("2025-12-03", "en-GB", new Date(Date.UTC(2026, 11, 14)))).toBe("3 Dec 2025");
    expect(percentLabel(1.6, "de-DE", true)).toMatch(/^\+1,6\s?%$/);
    expect(percentLabel(1.6, "en-US", true)).toBe("+1.6%");
    expect(percentLabel(-4.5, "en-US", true)).toBe("-4.5%");
    expect(percentLabel(0, "en-US", true)).toBe("0%");
    expect(compactLabel(1400, "en-US")).toBe("1.4K");
    expect(compactLabel(1400, "de-DE")).toBe("1,4K");
    expect(compactLabel(350, "de-DE")).toBe("350");
    expect(compactLabel(2_500_000, "en-GB")).toBe("2.5M");
  });
  it("turns API errors into sentences", () => {
    expect(errorMessage(new FolioApiError(0, "network_error", "x"))).toMatch(/offline/);
    expect(errorMessage(new FolioApiError(409, "category_cycle", "x"))).toMatch(/own sub-categories/);
    expect(errorMessage(new FolioApiError(422, "validation_failed", "name is required"))).toBe("Name is required");
  });
});
