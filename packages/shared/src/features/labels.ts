// Display helpers shared by web and mobile (Intl with safe fallbacks; Hermes-compatible).
import { isFolioApiError } from "../api/errors";
import { parseDate, parseMonth } from "../math/period";

const cache = new Map<string, Intl.DateTimeFormat>();
function fmt(locale: string, o: Intl.DateTimeFormatOptions): Intl.DateTimeFormat {
  const key = `${locale}|${JSON.stringify(o)}`;
  let f = cache.get(key);
  if (!f) {
    try {
      f = new Intl.DateTimeFormat(locale, { ...o, timeZone: "UTC" });
    } catch {
      f = new Intl.DateTimeFormat("en-GB", { ...o, timeZone: "UTC" });
    }
    cache.set(key, f);
  }
  return f;
}

/** "December 2026" */
export function monthLabel(month: string, locale: string, style: "long" | "short" = "long"): string {
  const { year, month: m } = parseMonth(month);
  return fmt(locale, { month: style, year: "numeric" }).format(Date.UTC(year, m - 1, 1));
}

/** "Dec" */
export function monthShort(month: string, locale: string): string {
  const { year, month: m } = parseMonth(month);
  return fmt(locale, { month: "short" }).format(Date.UTC(year, m - 1, 1));
}

/** "14 Dec" / "14 Dec 2025" when not the current year. */
export function dateLabel(date: string, locale: string, now = new Date()): string {
  const { year, month, day } = parseDate(date);
  const withYear = year !== now.getFullYear();
  return fmt(locale, { day: "numeric", month: "short", ...(withYear ? { year: "numeric" } : {}) }).format(Date.UTC(year, month - 1, day));
}

export function dateTimeLabel(iso: string, locale: string): string {
  try {
    return new Intl.DateTimeFormat(locale, { dateStyle: "medium", timeStyle: "short" }).format(new Date(iso));
  } catch {
    return iso;
  }
}

export function bytesLabel(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(0)} KB`;
  return `${(n / 1024 / 1024).toFixed(1)} MB`;
}

/**
 * "+1,6 %" (de) / "+1.6%" (en): display-only ratio, never money. The "+" is
 * added by hand: Hermes' Intl ignores signDisplay.
 */
export function percentLabel(value: number, locale: string, signed = false): string {
  let body: string;
  try {
    body = new Intl.NumberFormat(locale, { style: "percent", maximumFractionDigits: 1 }).format(value / 100);
  } catch {
    body = `${value}%`;
  }
  return signed && value > 0 ? `+${body}` : body;
}

/**
 * Compact axis label for a major-unit value: "1,4K" (de) / "1.4K" (en).
 * Built by hand: Hermes' Intl ignores notation: "compact".
 */
export function compactLabel(major: number, locale: string): string {
  const abs = Math.abs(major);
  const [div, suffix] = abs >= 1e9 ? [1e9, "B"] : abs >= 1e6 ? [1e6, "M"] : abs >= 1e3 ? [1e3, "K"] : [1, ""];
  try {
    return new Intl.NumberFormat(locale, { maximumFractionDigits: 1 }).format(major / div) + suffix;
  } catch {
    return `${Math.round((major / div) * 10) / 10}${suffix}`;
  }
}

/** A human sentence for any error thrown by the API client. */
export function errorMessage(e: unknown): string {
  if (isFolioApiError(e)) {
    if (e.status === 0) return "You appear to be offline. Check your connection and try again.";
    if (e.code === "category_cycle") return "A category cannot be moved inside one of its own sub-categories.";
    if (e.code === "unsupported_media_type") return "That file type is not supported. Use JPEG, PNG, WebP or PDF (on iPhone, set Camera › Formats to “Most Compatible” for JPEG).";
    if (e.status >= 500) return `Something went wrong on our side${e.requestId ? ` (ref ${e.requestId.slice(0, 8)})` : ""}. Please try again.`;
    return e.message.charAt(0).toUpperCase() + e.message.slice(1);
  }
  return e instanceof Error ? e.message : String(e);
}

/**
 * Decimal keypads type the DEVICE's decimal separator, which can differ from
 * the profile's number format (a US-region iPhone with an en-DE profile types
 * "1.99"). Keypad text has no group separators, so the device separator can be
 * mapped to the profile's one safely.
 */
export function normalizeKeypadDecimal(text: string, deviceDecimal: string, profileDecimal: string): string {
  if (!deviceDecimal || deviceDecimal === profileDecimal || !text.includes(deviceDecimal) || text.includes(profileDecimal)) return text;
  if (text.split(deviceDecimal).length > 2) return text;
  return text.replace(deviceDecimal, profileDecimal);
}
