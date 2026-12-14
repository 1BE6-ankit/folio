import { minorExponent } from "./currency";
import { FolioMathError } from "./errors";

/**
 * Money formatting from exact integer digits (never via floats, never via
 * Intl currency output, which differs between Hermes, browsers and Node).
 */

interface LocaleFormat {
  decimal: string;
  group: string;
  symbolAfter: boolean;
}

const LOCALES: Record<string, LocaleFormat> = {
  de: { decimal: ",", group: ".", symbolAfter: true },
  en: { decimal: ".", group: ",", symbolAfter: false },
  fr: { decimal: ",", group: " ", symbolAfter: true },
  es: { decimal: ",", group: ".", symbolAfter: true },
  it: { decimal: ",", group: ".", symbolAfter: true },
  nl: { decimal: ",", group: ".", symbolAfter: false },
  pt: { decimal: ",", group: ".", symbolAfter: true },
  pl: { decimal: ",", group: " ", symbolAfter: true },
};

const SYMBOLS: Record<string, string> = { EUR: "€", USD: "$", GBP: "£", JPY: "¥", CHF: "CHF", PLN: "zł", SEK: "kr", NOK: "kr", DKK: "kr", CZK: "Kč" };

/**
 * Number conventions follow the REGION when one is given (money is a regional
 * habit): "en-DE" (English UI in Germany, Folio's default) formats like
 * German, "1.234,56 €". Without a region the language decides.
 */
const REGIONS: Record<string, LocaleFormat> = {
  DE: LOCALES.de!, AT: LOCALES.de!, ES: LOCALES.es!, IT: LOCALES.it!, PT: LOCALES.pt!, BE: LOCALES.de!, LU: LOCALES.de!,
  NL: LOCALES.nl!, FR: LOCALES.fr!, PL: LOCALES.pl!, DK: LOCALES.pl!, SE: LOCALES.pl!, NO: LOCALES.pl!, FI: LOCALES.pl!,
  CZ: LOCALES.pl!, SK: LOCALES.pl!, GR: LOCALES.de!, HR: LOCALES.de!, SI: LOCALES.de!,
  CH: { decimal: ".", group: "\u2019", symbolAfter: false },
  GB: LOCALES.en!, IE: LOCALES.en!, US: LOCALES.en!, CA: LOCALES.en!, AU: LOCALES.en!,
};

export function localeFormat(locale: string): LocaleFormat {
  const [langPart, regionPart] = locale.split(/[-_]/);
  const region = regionPart?.toUpperCase();
  if (region && REGIONS[region]) return REGIONS[region]!;
  return LOCALES[(langPart ?? "en").toLowerCase()] ?? LOCALES.en!;
}

/** Minor units as an editable input string: "12,99" (de) / "12.99" (en), no grouping, no symbol. */
export function formatMinorForInput(minor: number, currency: string, locale = "de-DE"): string {
  const p = formatMinorParts(minor, currency, { locale, symbol: "none" });
  return `${p.sign === "-" ? "-" : ""}${p.integer.split(localeFormat(locale).group).join("")}${p.decimal}${p.fraction}`;
}

export interface MoneyParts {
  sign: "" | "-" | "+";
  integer: string; // grouped, e.g. "1.234"
  decimal: string; // "," / "." ("" for exponent-0 currencies)
  fraction: string; // "56"
  symbol: string; // "€" / "CHF" / "" when symbol: "none"
  symbolAfter: boolean;
}

export interface FormatOptions {
  locale?: string;
  symbol?: "symbol" | "code" | "none";
  signDisplay?: "auto" | "always" | "exceptZero";
}

/** Splits an amount into styled parts (Trade Republic-style big integers, small decimals). */
export function formatMinorParts(minor: number | bigint, currency: string, opts: FormatOptions = {}): MoneyParts {
  if (typeof minor === "number" && !Number.isSafeInteger(minor)) throw new FolioMathError("amount_out_of_range", "amount must be a safe integer");
  const exp = minorExponent(currency);
  const lf = localeFormat(opts.locale ?? "de-DE");
  const v = BigInt(minor);
  const neg = v < 0n;
  const digits = (neg ? -v : v).toString().padStart(exp + 1, "0");
  const intDigits = digits.slice(0, digits.length - exp);
  const fraction = exp > 0 ? digits.slice(digits.length - exp) : "";
  const integer = intDigits.replace(/\B(?=(\d{3})+(?!\d))/g, lf.group);
  const display = opts.signDisplay ?? "auto";
  const sign: MoneyParts["sign"] = neg ? "-" : (display === "always" || (display === "exceptZero" && v !== 0n)) ? "+" : "";
  const mode = opts.symbol ?? "symbol";
  const symbol = mode === "none" ? "" : mode === "code" ? currency : SYMBOLS[currency] ?? currency;
  return { sign, integer, decimal: exp > 0 ? lf.decimal : "", fraction, symbol, symbolAfter: lf.symbolAfter };
}

/** "1.234,56 €" (de) / "€1,234.56" (en) / "-0,25 €". */
export function formatMinor(minor: number | bigint, currency: string, opts: FormatOptions = {}): string {
  const p = formatMinorParts(minor, currency, opts);
  const number = `${p.integer}${p.decimal}${p.fraction}`;
  if (!p.symbol) return `${p.sign}${number}`;
  if (p.symbolAfter) return `${p.sign}${number} ${p.symbol}`;
  const sep = /^[A-Za-z]/.test(p.symbol) ? " " : "";
  return `${p.sign}${p.symbol}${sep}${number}`;
}

/**
 * Parses an amount TYPED BY A USER into minor units, strictly in the user's
 * locale (never the receipt heuristics: a German "1,999" typo must not become
 * 1.999,00 €):
 *   - the locale's decimal separator always means decimal; more digits after
 *     it than the currency has decimals is an error;
 *   - the locale's group separator is accepted only between well-formed
 *     groups of exactly three digits;
 *   - a leading or trailing minus, spaces and currency symbols are allowed.
 *   de-DE: "12,99" -> 1299, "1.234,56" -> 123456, "1.999" -> 199900, "1,999" -> error
 *   en-US: "12.5" -> 1250, "1,999" -> 199900, "1.999" -> error
 */
export function parseUserAmount(input: string, currency: string, locale = "de-DE"): number {
  const exp = minorExponent(currency);
  const lf = localeFormat(locale);
  const bad = (why: string) => new FolioMathError("invalid_decimal", `not an amount (${why}): ${JSON.stringify(input)}`);
  let s = input.trim().replace(/[\s\u00a0\u202f€$£¥]/g, "").replace(/[A-Za-z]/g, "");
  let neg = false;
  if (s.startsWith("-") || s.startsWith("\u2212")) {
    neg = true;
    s = s.slice(1);
  } else if (s.endsWith("-")) {
    neg = true;
    s = s.slice(0, -1);
  }
  const group = lf.group.trim() === "" ? "" : lf.group; // fr/pl group with spaces, already stripped
  for (const ch of s) {
    if (!/\d/.test(ch) && ch !== lf.decimal && ch !== group) throw bad(`unexpected "${ch}"`);
  }
  const parts = s.split(lf.decimal);
  if (parts.length > 2) throw bad("decimal separator twice");
  const intPart = parts[0]!;
  const frac = parts[1] ?? "";
  if (intPart === "" && frac === "") throw bad("no digits");
  if (parts.length === 2 && frac === "") throw bad("missing decimals");
  if (frac.length > exp) throw bad(`more than ${exp} decimals`);
  let digits = intPart;
  if (group && intPart.includes(group)) {
    const groups = intPart.split(group);
    if (!/^\d{1,3}$/.test(groups[0]!) || groups.slice(1).some((g) => !/^\d{3}$/.test(g))) throw bad("malformed thousands groups");
    digits = groups.join("");
  }
  const v = BigInt((digits || "0") + frac.padEnd(exp, "0"));
  const out = neg ? -v : v;
  if ((out < 0n ? -out : out) > 10_000_000_000_000n) throw new FolioMathError("amount_out_of_range");
  return Number(out);
}
