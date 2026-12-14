import { describe, expect, it } from "vitest";

import {
  accountingDate,
  accountingMonth,
  computeBill,
  currentMonth,
  formatMinor,
  formatMinorForInput,
  formatMinorParts,
  isValidDate,
  monthRange,
  parseUserAmount,
  parseUserDecimal,
  todayLocal,
  tryComputeBill,
} from "../src/math";
import { colors, cssBlock, tint, toCssVariables } from "../src/tokens";

describe("formatMinor (exact, locale-aware, no Intl)", () => {
  it.each([
    [105000, "EUR", "de-DE", "1.050,00 €"],
    [-25, "EUR", "de-DE", "-0,25 €"],
    [123456789, "EUR", "en-GB", "€1,234,567.89"],
    [1500, "JPY", "de-DE", "1.500 ¥"],
    [1234, "KWD", "en-US", "KWD 1.234"],
    [999, "CHF", "en-US", "CHF 9.99"],
    [5, "EUR", "fr-FR", "0,05 €"],
    [10_000_000_000_000, "EUR", "de-DE", "100.000.000.000,00 €"],
  ])("%d %s %s", (minor, ccy, locale, want) => {
    expect(formatMinor(minor, ccy, { locale })).toBe(want);
  });
  it("follows the region for numbers (en-DE formats like German)", () => {
    expect(formatMinor(123456, "EUR", { locale: "en-DE" })).toBe("1.234,56\u00a0€");
    expect(formatMinor(123456, "EUR", { locale: "de-CH" })).toBe("€1\u2019234.56");
    expect(formatMinor(123456, "EUR", { locale: "de" })).toBe("1.234,56\u00a0€");
    expect(parseUserAmount("1,99", "EUR", "en-DE")).toBe(199);
    expect(formatMinorForInput(-123456, "EUR", "en-DE")).toBe("-1234,56");
    expect(formatMinorForInput(1500, "JPY", "en-US")).toBe("1500");
  });
  it("supports sign display and styled parts", () => {
    expect(formatMinor(1231, "EUR", { locale: "de", signDisplay: "always" })).toBe("+12,31 €");
    expect(formatMinor(0, "EUR", { locale: "de", signDisplay: "exceptZero" })).toBe("0,00 €");
    expect(formatMinor(1231, "EUR", { locale: "de", symbol: "none" })).toBe("12,31");
    expect(formatMinorParts(123456, "EUR", { locale: "de" })).toMatchObject({ integer: "1.234", decimal: ",", fraction: "56", symbol: "€", symbolAfter: true });
    expect(() => formatMinor(0.5, "EUR")).toThrow();
  });
});

describe("parseUserAmount (locale-strict)", () => {
  it.each([
    ["12,99", "EUR", "de-DE", 1299], ["1.234,56", "EUR", "de-DE", 123456], ["1.999", "EUR", "de-DE", 199900], ["-0,25", "EUR", "de-DE", -25],
    ["0,25-", "EUR", "de-DE", -25], [" 4,49 € ", "EUR", "de-DE", 449], [",5", "EUR", "de-DE", 50], ["7", "EUR", "de-DE", 700],
    ["1.234.567,89", "EUR", "de-DE", 123456789], ["1,234.56", "EUR", "en-US", 123456], ["12.5", "EUR", "en-US", 1250],
    ["1,999", "EUR", "en-GB", 199900], ["1.500", "JPY", "de-DE", 1500], ["1500", "JPY", "de-DE", 1500], ["1,999", "KWD", "de-DE", 1999],
    ["1 234,56", "EUR", "fr-FR", 123456],
  ])("%s %s %s -> %d", (input, ccy, locale, want) => {
    expect(parseUserAmount(input, ccy, locale)).toBe(want);
  });
  it.each([
    ["1,999", "EUR", "de-DE"], // typo for 1,99 must not become 1.999,00 €
    ["12.5", "EUR", "de-DE"],
    ["1.999", "EUR", "en-US"],
    ["1,5", "JPY", "de-DE"],
    ["", "EUR", "de-DE"], ["abc", "EUR", "de-DE"], ["1.2.3,4,5", "EUR", "de-DE"], ["12,345,67", "EUR", "de-DE"],
    ["--1", "EUR", "de-DE"], ["12,", "EUR", "de-DE"], ["1.23,45", "EUR", "de-DE"],
  ])("rejects %s %s %s", (input, ccy, locale) => {
    expect(() => parseUserAmount(input, ccy, locale)).toThrow();
  });
  it("parses user decimals for divisors / quantities", () => {
    expect(parseUserDecimal("2,5", 2)).toBe("2.5");
    expect(parseUserDecimal(" 0,455 ", 3)).toBe("0.455");
    expect(() => parseUserDecimal("1,2,3", 2)).toThrow();
  });
});

describe("periods", () => {
  it("works on calendar strings without time-zone shifts", () => {
    expect(accountingMonth("2026-11-30")).toBe("2026-11");
    expect(accountingDate("2026-11-30", "2026-12")).toBe("2026-12-01");
    expect(accountingDate("2026-11-30")).toBe("2026-11-30");
    expect(isValidDate("2026-02-29")).toBe(false);
    expect(isValidDate("2028-02-29")).toBe(true);
    expect(monthRange("2026-11", "2027-02")).toEqual(["2026-11", "2026-12", "2027-01", "2027-02"]);
    expect(todayLocal(new Date(2026, 0, 5, 23, 59))).toBe("2026-01-05");
    expect(currentMonth(new Date(2026, 11, 31, 23, 59))).toBe("2026-12");
  });
});

describe("live preview", () => {
  it("tryComputeBill reports the offending item without throwing", () => {
    const r = tryComputeBill({ currencyCode: "EUR", baseCurrency: "EUR", exchangeRate: "1", items: [{ grossMinor: 100 }, { grossMinor: 50, discountMinor: 60 }] });
    expect(r.ok).toBe(false);
    if (!r.ok) expect(r.error).toMatchObject({ code: "discount_exceeds_base", itemIndex: 1 });
    expect(computeBill({ currencyCode: "EUR", baseCurrency: "EUR", exchangeRate: "1", grossMinor: 105000 }).effectiveMinor).toBe(105000);
  });
});

describe("tokens", () => {
  it("follows PRD §7.1 and renders CSS variables", () => {
    expect(colors.dark.background).toBe("#000000");
    expect(colors.light.textPrimary).toBe("#0A0B0E");
    expect(tint("#10B981")).toBe("rgba(16,185,129,0.12)");
    const vars = toCssVariables("dark");
    expect(vars["--folio-umbrella-emerald"]).toBe("#10B981");
    expect(cssBlock(":root", { "--a": "1" })).toBe(":root {\n  --a: 1;\n}");
  });
});
