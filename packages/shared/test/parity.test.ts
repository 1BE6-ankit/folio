import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";

import {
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
  MAX_ABS_AMOUNT_MINOR,
  parseFixed,
  shiftMonth,
  type BillCalcInput,
} from "../src/math";
import { UMBRELLA_PALETTE } from "../src/tokens";

/**
 * Go ⇄ TypeScript parity: every case in contract/accounting-parity.v1.json
 * was produced by services/api (TestAccountingParityContract). The TS port
 * must reproduce each result — or each error code — exactly.
 */
const parity = JSON.parse(readFileSync(resolve(__dirname, "../../../contract/accounting-parity.v1.json"), "utf8"));

const code = (fn: () => unknown): string | undefined => {
  try {
    fn();
    return undefined;
  } catch (e) {
    if (isFolioMathError(e)) return e.code;
    throw e;
  }
};

describe("Go parity: constants", () => {
  it("shares the amount bound, currency table and umbrella palette", () => {
    expect(MAX_ABS_AMOUNT_MINOR).toBe(parity.max_abs_amount_minor);
    expect([...SUPPORTED_CURRENCIES].sort()).toEqual(parity.supported_currencies);
    expect(NON_DEFAULT_EXPONENTS).toEqual(parity.non_default_exponents);
    expect(UMBRELLA_PALETTE.map((u) => u.hex)).toEqual(parity.umbrella_palette);
  });
});

describe("Go parity: divRound", () => {
  it.each(parity.div_round as { a: string; b: string; want?: string; error?: string }[])("$a / $b", (c) => {
    if (c.error) {
      expect(code(() => divRound(BigInt(c.a), BigInt(c.b)))).toBe(c.error);
    } else {
      expect(divRound(BigInt(c.a), BigInt(c.b)).toString()).toBe(c.want);
    }
  });
});

describe("Go parity: fixed-point parsing", () => {
  const scales: Record<string, number> = { rate: 8, divisor: 2, quantity: 3 };
  it.each(parity.parse_fixed as { kind: string; in: string; scaled?: string; format?: string; error?: string }[])("$kind $in", (c) => {
    const scale = scales[c.kind]!;
    if (c.error) {
      expect(code(() => parseFixed(c.in, scale))).toBe(c.error);
    } else {
      const v = parseFixed(c.in, scale);
      expect(v.toString()).toBe(c.scaled);
      expect(formatFixed(v, scale)).toBe(c.format);
    }
  });
});

describe("Go parity: FX", () => {
  it.each(parity.convert_to_base as { amount: number; from: string; base: string; rate: string; want?: number; error?: string }[])(
    "$amount $from->$base @ $rate",
    (c) => {
      if (c.error) expect(code(() => convertToBase(c.amount, c.from, c.base, c.rate))).toBe(c.error);
      else expect(convertToBase(c.amount, c.from, c.base, c.rate)).toBe(c.want);
    },
  );
  it("convertAllToBase apportions exactly like Go", () => {
    for (const c of parity.convert_all_to_base as { amounts: number[]; from: string; base: string; rate: string; total: number; parts: number[] }[]) {
      expect(convertAllToBase(c.amounts, c.from, c.base, c.rate)).toEqual({ total: c.total, parts: c.parts });
    }
  });
});

describe("Go parity: largest-remainder allocation", () => {
  it("matches every case incl. remainder ties", () => {
    for (const c of parity.allocate_proportional as { total: number; weights: number[]; want?: number[]; error?: string }[]) {
      if (c.error) expect(code(() => allocateProportional(c.total, c.weights))).toBe(c.error);
      else expect(allocateProportional(c.total, c.weights)).toEqual(c.want);
    }
  });
});

describe("Go parity: periods", () => {
  it("dueDate clamps like Go", () => {
    for (const c of parity.due_date as { month: string; day: number; want?: string; error?: string }[]) {
      if (c.error) expect(code(() => dueDate(c.month, c.day))).toBeDefined();
      else expect(dueDate(c.month, c.day)).toBe(c.want);
    }
  });
  it("shiftMonth", () => {
    for (const c of parity.shift_month as { month: string; n: number; want: string }[]) expect(shiftMonth(c.month, c.n)).toBe(c.want);
  });
});

interface GoItem { gross_minor: number; discount_minor: number; split_divisor: string | null; my_share_minor: number | null }
interface GoBill {
  currency_code: string; base_currency: string; exchange_rate: string; gross_minor: number; bill_discount_minor: number;
  split_divisor: string | null; my_share_minor: number | null; items: GoItem[] | null;
}

const toInput = (b: GoBill): BillCalcInput => ({
  currencyCode: b.currency_code, baseCurrency: b.base_currency, exchangeRate: b.exchange_rate, grossMinor: b.gross_minor,
  billDiscountMinor: b.bill_discount_minor, splitDivisor: b.split_divisor, myShareMinor: b.my_share_minor,
  items: (b.items ?? []).map((i) => ({ grossMinor: i.gross_minor, discountMinor: i.discount_minor, splitDivisor: i.split_divisor, myShareMinor: i.my_share_minor })),
});

describe("Go parity: computeBill", () => {
  const cases = parity.compute as { name: string; input: GoBill; want?: Record<string, unknown> & { items: Record<string, number>[] }; error?: string }[];
  it("covers valid bills and every error class", () => {
    expect(cases.filter((c) => !c.error).length).toBeGreaterThan(200);
    expect(new Set(cases.filter((c) => c.error).map((c) => c.error)).size).toBeGreaterThanOrEqual(9);
  });
  it.each(cases)("$name", (c) => {
    if (c.error) {
      expect(code(() => computeBill(toInput(c.input)))).toBe(c.error);
      return;
    }
    const got = computeBill(toInput(c.input));
    const w = c.want!;
    expect({
      gross_minor: got.grossMinor, total_discount_minor: got.totalDiscountMinor, net_minor: got.netMinor,
      effective_minor: got.effectiveMinor, effective_base_minor: got.effectiveBaseMinor,
      items: got.items.map((i) => ({ net_minor: i.netMinor, share_minor: i.shareMinor, effective_minor: i.effectiveMinor, effective_base_minor: i.effectiveBaseMinor })),
    }).toEqual(w);
  });
});

describe("runtime parity self-check (used on device under Hermes)", () => {
  it("reports every contract case passing", async () => {
    const { runParityContract } = await import("../src/diagnostics");
    const r = runParityContract(parity);
    expect(r.failures).toEqual([]);
    expect(r.total).toBeGreaterThan(1300);
  });
  it("detects a wrong result", async () => {
    const { runParityContract } = await import("../src/diagnostics");
    const broken = JSON.parse(JSON.stringify(parity));
    broken.compute.find((c: { want?: { net_minor: number } }) => c.want)!.want!.net_minor += 1;
    expect(runParityContract(broken).failures).toHaveLength(1);
  });
});
