import {
  MAX_ABS_AMOUNT_MINOR,
  NON_DEFAULT_EXPONENTS,
  SUPPORTED_CURRENCIES,
  allocateProportional,
  computeBill,
  convertAllToBase,
  convertToBase,
  divRound,
  dueDate,
  formatFixed,
  isFolioMathError,
  parseFixed,
  shiftMonth,
  type BillCalcInput,
} from "../math";
import { UMBRELLA_PALETTE } from "../tokens";

/**
 * Runtime self-check of the money math against contract/accounting-parity.v1.json
 * (produced by Go). Runs anywhere — Node/Vitest and Hermes on device — so the
 * mobile app can prove BigInt/rounding parity on the actual JS engine.
 */
export interface ParityFailure {
  section: string;
  name: string;
  detail: string;
}
export interface ParityReport {
  total: number;
  passed: number;
  failures: ParityFailure[];
  engine: string;
  millis: number;
}

type Json = Record<string, unknown>;

/** Structural equality independent of object key order. */
function canonical(v: unknown): unknown {
  if (Array.isArray(v)) return v.map(canonical);
  if (v && typeof v === "object") return Object.fromEntries(Object.keys(v as object).sort().map((k) => [k, canonical((v as Record<string, unknown>)[k])]));
  return v;
}
const same = (a: unknown, b: unknown) => JSON.stringify(canonical(a)) === JSON.stringify(canonical(b));

function errorCode(fn: () => unknown): string | undefined {
  try {
    fn();
    return undefined;
  } catch (e) {
    if (isFolioMathError(e)) return e.code;
    return `unexpected:${e instanceof Error ? e.message : String(e)}`;
  }
}

interface GoItem { gross_minor: number; discount_minor: number; split_divisor: string | null; my_share_minor: number | null }
interface GoBill {
  currency_code: string; base_currency: string; exchange_rate: string; gross_minor: number; bill_discount_minor: number;
  split_divisor: string | null; my_share_minor: number | null; items: GoItem[] | null;
}

function toInput(b: GoBill): BillCalcInput {
  return {
    currencyCode: b.currency_code, baseCurrency: b.base_currency, exchangeRate: b.exchange_rate, grossMinor: b.gross_minor,
    billDiscountMinor: b.bill_discount_minor, splitDivisor: b.split_divisor, myShareMinor: b.my_share_minor,
    items: (b.items ?? []).map((i) => ({ grossMinor: i.gross_minor, discountMinor: i.discount_minor, splitDivisor: i.split_divisor, myShareMinor: i.my_share_minor })),
  };
}

function engineName(): string {
  const g = globalThis as { HermesInternal?: unknown; process?: { versions?: { node?: string } } };
  if (g.HermesInternal) return "hermes";
  if (g.process?.versions?.node) return `node ${g.process.versions.node}`;
  return "unknown";
}

export function runParityContract(contract: Json): ParityReport {
  const started = Date.now();
  let total = 0;
  const failures: ParityFailure[] = [];
  const check = (section: string, name: string, ok: boolean, detail: () => string) => {
    total++;
    if (!ok) failures.push({ section, name, detail: detail() });
  };
  const list = <T>(k: string) => (contract[k] as T[] | undefined) ?? [];

  check("constants", "max amount", contract.max_abs_amount_minor === MAX_ABS_AMOUNT_MINOR, () => `${MAX_ABS_AMOUNT_MINOR}`);
  check("constants", "currencies", same([...SUPPORTED_CURRENCIES].sort(), contract.supported_currencies), () => "currency table differs");
  check("constants", "exponents", same(NON_DEFAULT_EXPONENTS, contract.non_default_exponents), () => "exponent table differs");
  check("constants", "palette", same(UMBRELLA_PALETTE.map((u) => u.hex), contract.umbrella_palette), () => "palette differs");

  for (const c of list<{ a: string; b: string; want?: string; error?: string }>("div_round")) {
    const got = c.error ? errorCode(() => divRound(BigInt(c.a), BigInt(c.b))) : divRound(BigInt(c.a), BigInt(c.b)).toString();
    check("div_round", `${c.a}/${c.b}`, got === (c.error ?? c.want), () => `got ${got}, want ${c.error ?? c.want}`);
  }
  const scales: Record<string, number> = { rate: 8, divisor: 2, quantity: 3 };
  for (const c of list<{ kind: string; in: string; scaled?: string; format?: string; error?: string }>("parse_fixed")) {
    const scale = scales[c.kind]!;
    if (c.error) {
      const got = errorCode(() => parseFixed(c.in, scale));
      check("parse_fixed", `${c.kind} ${c.in}`, got === c.error, () => `got ${got}`);
    } else {
      let got = "";
      try {
        const v = parseFixed(c.in, scale);
        got = `${v}|${formatFixed(v, scale)}`;
      } catch (e) {
        got = String(e);
      }
      check("parse_fixed", `${c.kind} ${c.in}`, got === `${c.scaled}|${c.format}`, () => `got ${got}`);
    }
  }
  for (const c of list<{ amount: number; from: string; base: string; rate: string; want?: number; error?: string }>("convert_to_base")) {
    const got = c.error ? errorCode(() => convertToBase(c.amount, c.from, c.base, c.rate)) : safe(() => convertToBase(c.amount, c.from, c.base, c.rate));
    check("convert_to_base", `${c.amount} ${c.from}->${c.base}`, got === (c.error ?? c.want), () => `got ${got}`);
  }
  for (const c of list<{ amounts: number[]; from: string; base: string; rate: string; total: number; parts: number[] }>("convert_all_to_base")) {
    const got = safe(() => convertAllToBase(c.amounts, c.from, c.base, c.rate));
    check("convert_all_to_base", `${c.from}->${c.base}`, same(got, { total: c.total, parts: c.parts }), () => `got ${JSON.stringify(got)}`);
  }
  for (const c of list<{ total: number; weights: number[]; want?: number[]; error?: string }>("allocate_proportional")) {
    const got = c.error ? errorCode(() => allocateProportional(c.total, c.weights)) : safe(() => allocateProportional(c.total, c.weights));
    check("allocate_proportional", `${c.total}/${c.weights.join(",")}`, same(got, c.error ?? c.want), () => `got ${JSON.stringify(got)}`);
  }
  for (const c of list<{ month: string; day: number; want?: string; error?: string }>("due_date")) {
    const got = c.error ? (errorCode(() => dueDate(c.month, c.day)) ? "error" : "ok") : safe(() => dueDate(c.month, c.day));
    check("due_date", `${c.month}/${c.day}`, got === (c.error ? "error" : c.want), () => `got ${got}`);
  }
  for (const c of list<{ month: string; n: number; want: string }>("shift_month")) {
    const got = safe(() => shiftMonth(c.month, c.n));
    check("shift_month", `${c.month}+${c.n}`, got === c.want, () => `got ${got}`);
  }
  for (const c of list<{ name: string; input: GoBill; want?: Json; error?: string }>("compute")) {
    if (c.error) {
      const got = errorCode(() => computeBill(toInput(c.input)));
      check("compute", c.name, got === c.error, () => `got ${got}, want ${c.error}`);
      continue;
    }
    const got = safe(() => {
      const t = computeBill(toInput(c.input));
      return {
        gross_minor: t.grossMinor, total_discount_minor: t.totalDiscountMinor, net_minor: t.netMinor,
        effective_minor: t.effectiveMinor, effective_base_minor: t.effectiveBaseMinor,
        items: t.items.map((i) => ({ net_minor: i.netMinor, share_minor: i.shareMinor, effective_minor: i.effectiveMinor, effective_base_minor: i.effectiveBaseMinor })),
      };
    });
    check("compute", c.name, same(got, c.want), () => `got ${JSON.stringify(got)}`);
  }
  return { total, passed: total - failures.length, failures, engine: engineName(), millis: Date.now() - started };
}

function safe<T>(fn: () => T): T | string {
  try {
    return fn();
  } catch (e) {
    return `threw ${e instanceof Error ? e.message : String(e)}`;
  }
}
