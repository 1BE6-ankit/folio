import { apportion } from "./apportion";
import { minorExponent } from "./currency";
import { FolioMathError } from "./errors";
import { RATE_ONE, RATE_SCALE, parseRate } from "./fixed";
import { checkAmount, divRound, pow10, toAmount } from "./round";

/** A rate as wire string ("0.92345678") or scaled bigint. */
export type RateInput = string | bigint;

const toRate = (r: RateInput): bigint => (typeof r === "bigint" ? r : parseRate(r));

function fxFactor(from: string, base: string, rateIn: RateInput): [bigint, bigint] {
  const rate = toRate(rateIn);
  if (rate <= 0n) throw new FolioMathError("invalid_rate");
  if (from === base && rate !== RATE_ONE) throw new FolioMathError("invalid_rate");
  const fe = minorExponent(from);
  const be = minorExponent(base);
  let num = rate;
  let den = pow10(RATE_SCALE);
  const d = be - fe;
  if (d > 0) num *= pow10(d);
  else if (d < 0) den *= pow10(-d);
  return [num, den];
}

/** Converts minor units of `from` into minor units of `base`: round_half_away(amount × rate). */
export function convertToBase(amountMinor: number | bigint, from: string, base: string, rate: RateInput): number {
  const [num, den] = fxFactor(from, base, rate);
  return toAmount(divRound(BigInt(amountMinor) * num, den));
}

/** Converts each amount so the parts always sum exactly to the converted total. */
export function convertAllToBase(
  amountsMinor: readonly (number | bigint)[],
  from: string,
  base: string,
  rate: RateInput,
): { total: number; parts: number[] } {
  const [num, den] = fxFactor(from, base, rate);
  const parts = apportion(amountsMinor.map((a) => BigInt(a) * num), den);
  const total = parts.reduce((s, p) => s + BigInt(p), 0n);
  checkAmount(total);
  return { total: Number(total), parts };
}
