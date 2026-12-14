import { FolioMathError } from "./errors";
import { divRound, floorDivMod, toAmount } from "./round";

/**
 * Rounds the exact rationals nums[i] / den to integers summing to
 * round_half_away(Σnums / den) — the largest-remainder method, identical to
 * Go's money.Apportion including its tie-break (stable sort by remainder
 * descending, so ties go to the lowest index).
 */
export function apportion(nums: readonly bigint[], den: bigint): number[] {
  if (den === 0n) throw new FolioMathError("divide_by_zero");
  let d = den;
  let sign = 1n;
  if (d < 0n) {
    d = -d;
    sign = -1n;
  }
  const floors: bigint[] = [];
  const rems: bigint[] = [];
  let sumNum = 0n;
  let sumFloor = 0n;
  for (const x of nums) {
    const v = x * sign;
    sumNum += v;
    const [q, r] = floorDivMod(v, d);
    floors.push(q);
    rems.push(r);
    sumFloor += q;
  }
  const extra = Number(divRound(sumNum, d) - sumFloor); // provably within [0, n]
  const order = nums.map((_, i) => i);
  order.sort((a, b) => {
    const ra = rems[a]!;
    const rb = rems[b]!;
    return ra === rb ? a - b : ra > rb ? -1 : 1; // ties: lowest index first (as Go's stable sort)
  });
  for (let j = 0; j < extra && j < order.length; j++) {
    const i = order[j]!;
    floors[i] = floors[i]! + 1n;
  }
  return floors.map(toAmount);
}

/** Splits total across weights proportionally; always sums to exactly total. */
export function allocateProportional(total: number | bigint, weights: readonly (number | bigint)[]): number[] {
  const t = BigInt(total);
  let sum = 0n;
  const nums = weights.map((w) => {
    const bw = BigInt(w);
    sum += bw;
    return t * bw;
  });
  if (sum === 0n) throw new FolioMathError("divide_by_zero");
  return apportion(nums, sum);
}
