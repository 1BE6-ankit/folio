import { parseDate, parseMonth } from "@folio/shared/math";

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

/** "+1,6 %" (de) / "+1.6%" (en): display-only ratio, never money. */
export function percentLabel(value: number, locale: string, signed = false): string {
  try {
    return new Intl.NumberFormat(locale, { style: "percent", maximumFractionDigits: 1, signDisplay: signed ? "exceptZero" : "auto" }).format(value / 100);
  } catch {
    return `${signed && value > 0 ? "+" : ""}${value}%`;
  }
}

/** Compact axis label for a major-unit value: "1,4 Tsd." / "1.4K". */
export function compactLabel(major: number, locale: string): string {
  try {
    return new Intl.NumberFormat(locale, { notation: "compact", maximumFractionDigits: 1 }).format(major);
  } catch {
    return String(major);
  }
}
