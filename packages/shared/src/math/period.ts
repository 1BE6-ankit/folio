import { FolioMathError } from "./errors";

/**
 * Calendar helpers on plain strings ("YYYY-MM-DD", "YYYY-MM"). Never use
 * new Date("2026-11-03"): it parses as UTC midnight and shows the previous
 * day west of Greenwich.
 */

const monthRe = /^(\d{4})-(0[1-9]|1[0-2])$/;
const dateRe = /^(\d{4})-(\d{2})-(\d{2})$/;

export function parseMonth(month: string): { year: number; month: number } {
  const m = monthRe.exec(month);
  const year = m ? Number(m[1]) : 0;
  if (!m || year < 1900 || year > 9999) throw new FolioMathError("invalid_month", `month must be YYYY-MM: ${JSON.stringify(month)}`);
  return { year, month: Number(m[2]) };
}

export const isValidMonth = (month: string): boolean => {
  try {
    parseMonth(month);
    return true;
  } catch {
    return false;
  }
};

export function daysInMonth(year: number, month: number): number {
  return new Date(Date.UTC(year, month, 0)).getUTCDate();
}

const pad = (n: number, w = 2) => String(n).padStart(w, "0");

export function formatMonth(year: number, month: number): string {
  return `${pad(year, 4)}-${pad(month)}`;
}

export function parseDate(date: string): { year: number; month: number; day: number } {
  const m = dateRe.exec(date);
  if (m) {
    const year = Number(m[1]);
    const month = Number(m[2]);
    const day = Number(m[3]);
    if (month >= 1 && month <= 12 && day >= 1 && day <= daysInMonth(year, month)) return { year, month, day };
  }
  throw new FolioMathError("invalid_date", `date must be YYYY-MM-DD: ${JSON.stringify(date)}`);
}

export const isValidDate = (date: string): boolean => {
  try {
    parseDate(date);
    return true;
  } catch {
    return false;
  }
};

/** "2026-11-03" -> "2026-11". */
export function accountingMonth(date: string): string {
  const d = parseDate(date);
  return formatMonth(d.year, d.month);
}

/** The month n months after (n < 0: before) month. */
export function shiftMonth(month: string, n: number): string {
  const { year, month: m } = parseMonth(month);
  const idx = year * 12 + (m - 1) + n;
  return formatMonth(Math.floor(idx / 12), (idx % 12 + 12) % 12 + 1);
}

/** Accounting date: the transaction date, or the 1st of an override month. */
export function accountingDate(transactionDate: string, overrideMonth?: string | null): string {
  parseDate(transactionDate);
  if (!overrideMonth) return transactionDate;
  const { year, month } = parseMonth(overrideMonth);
  return `${formatMonth(year, month)}-01`;
}

/** Day a recurring template falls on in month (31 -> last day of February). */
export function dueDate(month: string, dayOfMonth: number): string {
  if (!Number.isInteger(dayOfMonth) || dayOfMonth < 1 || dayOfMonth > 31) {
    throw new FolioMathError("invalid_date", `day_of_month ${dayOfMonth} out of range 1..31`);
  }
  const { year, month: m } = parseMonth(month);
  return `${formatMonth(year, m)}-${pad(Math.min(dayOfMonth, daysInMonth(year, m)))}`;
}

/** Today's calendar date in the device's local time zone. */
export function todayLocal(now: Date = new Date()): string {
  return `${pad(now.getFullYear(), 4)}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`;
}

export const currentMonth = (now: Date = new Date()): string => todayLocal(now).slice(0, 7);

/** Inclusive list of months from..to (both YYYY-MM). */
export function monthRange(from: string, to: string): string[] {
  parseMonth(from);
  parseMonth(to);
  const out: string[] = [];
  for (let m = from; m <= to; m = shiftMonth(m, 1)) out.push(m);
  return out;
}
