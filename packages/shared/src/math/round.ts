import { FolioMathError } from "./errors";

/** The largest absolute minor-unit amount any stored value may have (±100 bn major units). */
export const MAX_ABS_AMOUNT_MINOR = 10_000_000_000_000;

export const abs = (v: bigint): bigint => (v < 0n ? -v : v);

/**
 * a / b rounded half AWAY from zero (kaufmännisches Runden), exactly like
 * Go's money.DivRound. Note Math.round(-2.5) === -2: never use it for money.
 */
export function divRound(a: bigint, b: bigint): bigint {
  if (b === 0n) throw new FolioMathError("divide_by_zero");
  const q = a / b; // truncates toward zero, like Go
  const r = a % b; // sign of a, like Go
  if (r === 0n) return q;
  const absR = abs(r);
  const absB = abs(b);
  if (absR >= absB - absR) return a < 0n !== b < 0n ? q - 1n : q + 1n;
  return q;
}

/** Floor division (toward −∞) with remainder in [0, d) for d > 0. */
export function floorDivMod(v: bigint, d: bigint): [bigint, bigint] {
  let q = v / d;
  if (v % d !== 0n && v < 0n !== d < 0n) q -= 1n;
  return [q, v - q * d];
}

export const pow10 = (n: number): bigint => 10n ** BigInt(n);

/** Checks a stored amount against MAX_ABS_AMOUNT_MINOR. */
export function checkAmount(v: bigint | number): void {
  const b = typeof v === "bigint" ? v : BigInt(v);
  if (abs(b) > BigInt(MAX_ABS_AMOUNT_MINOR)) throw new FolioMathError("amount_out_of_range");
}

/** Converts a checked bigint amount to a (safe) number. */
export function toAmount(v: bigint): number {
  checkAmount(v);
  return Number(v);
}
