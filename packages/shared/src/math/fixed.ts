import { FolioMathError } from "./errors";

/**
 * Exact fixed-point decimals, transported as strings on the wire:
 *   Rate     NUMERIC(18,8)  "1.0825"  (1 unit of bill currency = rate units of base)
 *   Divisor  NUMERIC(6,2)   "2.5"     (split divisor, >= 1)
 *   Quantity NUMERIC(10,3)  "0.455"
 * Values are represented in TS as bigint scaled by 10^scale.
 */
export const RATE_SCALE = 8;
export const DIVISOR_SCALE = 2;
export const QUANTITY_SCALE = 3;
export const RATE_ONE = 100_000_000n;
export const DIVISOR_ONE = 100n;
export const QUANTITY_ONE = 1000n;

const PRECISION = { [RATE_SCALE]: 18, [DIVISOR_SCALE]: 6, [QUANTITY_SCALE]: 10 } as Record<number, number>;

/**
 * Parses a WIRE decimal exactly like Go's money.parseFixed: plain digits with
 * an optional sign and '.', no exponents, no comma, at most `scale` decimals
 * (trailing zeros ignored) and at most `precision - scale` integer digits.
 */
export function parseFixed(input: string, scale: number, precision = PRECISION[scale] ?? 18): bigint {
  let s = input.trim();
  const bad = (why: string) => new FolioMathError("invalid_decimal", `invalid decimal ${JSON.stringify(input)}: ${why}`);
  if (s === "") throw bad("empty");
  let neg = false;
  if (s[0] === "-") {
    neg = true;
    s = s.slice(1);
  } else if (s[0] === "+") {
    s = s.slice(1);
  }
  const dot = s.indexOf(".");
  let intPart = dot >= 0 ? s.slice(0, dot) : s;
  let frac = dot >= 0 ? s.slice(dot + 1) : "";
  if (intPart === "" && frac === "") throw bad("no digits");
  if (!/^[0-9]*$/.test(intPart) || !/^[0-9]*$/.test(frac)) throw bad("not a plain decimal");
  frac = frac.replace(/0+$/, "");
  if (frac.length > scale) throw bad(`more than ${scale} decimal places`);
  intPart = intPart.replace(/^0+/, "");
  if (intPart.length > precision - scale) throw bad("too many integer digits");
  const digits = intPart + frac + "0".repeat(scale - frac.length);
  if (digits === "") return 0n;
  const v = BigInt(digits);
  return neg ? -v : v;
}

/** Renders a scaled value with trailing fractional zeros trimmed ("1.0825", "2", "-1.5"). */
export function formatFixed(v: bigint, scale: number): string {
  const neg = v < 0n;
  let s = (neg ? -v : v).toString();
  if (s.length <= scale) s = "0".repeat(scale - s.length + 1) + s;
  const intPart = s.slice(0, s.length - scale);
  const frac = s.slice(s.length - scale).replace(/0+$/, "");
  const out = frac ? `${intPart}.${frac}` : intPart;
  return neg && out !== "0" ? `-${out}` : out;
}

export const parseRate = (s: string): bigint => parseFixed(s, RATE_SCALE);
export const parseDivisor = (s: string): bigint => parseFixed(s, DIVISOR_SCALE);
export const parseQuantity = (s: string): bigint => parseFixed(s, QUANTITY_SCALE);
export const formatRate = (v: bigint): string => formatFixed(v, RATE_SCALE);
export const formatDivisor = (v: bigint): string => formatFixed(v, DIVISOR_SCALE);
export const formatQuantity = (v: bigint): string => formatFixed(v, QUANTITY_SCALE);

/**
 * Parses a decimal TYPED BY A USER ("2,5", "0,455", " 1.5 ") into the
 * canonical wire string, or throws invalid_decimal. Accepts a comma or a dot
 * as the decimal separator (no thousands separators in these fields).
 */
export function parseUserDecimal(input: string, scale: number): string {
  const s = input.trim().replace(/\s+/g, "");
  if ((s.match(/[.,]/g) ?? []).length > 1) {
    throw new FolioMathError("invalid_decimal", `invalid decimal ${JSON.stringify(input)}`);
  }
  return formatFixed(parseFixed(s.replace(",", "."), scale), scale);
}
