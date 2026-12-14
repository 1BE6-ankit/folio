import { allocateProportional } from "./apportion";
import { validateCurrency } from "./currency";
import { FolioMathError } from "./errors";
import { DIVISOR_ONE, parseDivisor, parseRate } from "./fixed";
import { convertAllToBase, convertToBase } from "./fx";
import { checkAmount, divRound } from "./round";

/** Lines per bill (a long receipt has a few hundred). */
export const MAX_ITEMS_PER_BILL = 2000;

/** One line item as entered (bill currency, minor units). */
export interface ItemCalcInput {
  grossMinor: number; // g_i, signed (refunds / Pfand returns are negative)
  discountMinor?: number; // d_i >= 0
  splitDivisor?: string | null; // k_i >= 1, wire decimal ("2", "2.5")
  myShareMinor?: number | null; // s_i
}

/** A bill as entered. grossMinor is used only when items is empty. */
export interface BillCalcInput {
  currencyCode: string;
  baseCurrency: string;
  exchangeRate: string; // wire decimal, "1" for the base currency
  grossMinor?: number;
  billDiscountMinor?: number;
  splitDivisor?: string | null;
  myShareMinor?: number | null;
  items?: readonly ItemCalcInput[];
}

export interface ItemTotals {
  netMinor: number; // n_i
  shareMinor: number; // e_i before bill-level adjustments
  effectiveMinor: number; // e_i after apportioned bill-level adjustments
  effectiveBaseMinor: number;
}

export interface BillTotals {
  grossMinor: number; // G_B
  totalDiscountMinor: number; // D_B
  netMinor: number; // N_B
  effectiveMinor: number; // E_B
  effectiveBaseMinor: number;
  items: ItemTotals[];
}

/**
 * Computes a bill exactly like services/api (PRD §2.2), for 0 ms live
 * previews. Same formulas, same rounding (half away from zero), same
 * largest-remainder apportionment of bill-level coupons / splits onto items,
 * same validation order and error codes. Parity-tested against Go
 * (contract/accounting-parity.v1.json).
 *
 * Throws FolioMathError.
 */
export function computeBill(input: BillCalcInput): BillTotals {
  // Wire decimals are parsed first, in the same order as the Go reference.
  const rate = parseRate(input.exchangeRate);
  const billDiv = input.splitDivisor == null ? null : parseDivisor(input.splitDivisor);
  const items = (input.items ?? []).map((it) => ({
    gross: BigInt(it.grossMinor),
    discount: BigInt(it.discountMinor ?? 0),
    div: it.splitDivisor == null ? null : parseDivisor(it.splitDivisor),
    share: it.myShareMinor == null ? null : BigInt(it.myShareMinor),
  }));
  const gross = BigInt(input.grossMinor ?? 0);
  const billDiscount = BigInt(input.billDiscountMinor ?? 0);
  const billShare = input.myShareMinor == null ? null : BigInt(input.myShareMinor);

  validateCurrency(input.currencyCode);
  validateCurrency(input.baseCurrency);
  if (items.length > MAX_ITEMS_PER_BILL) throw new FolioMathError("too_many_items");
  if (billDiscount < 0n) throw new FolioMathError("negative_discount", "bill discount must be >= 0");
  checkSplit(billDiv, billShare);
  const hasBillSplit = billDiv !== null || billShare !== null;
  if (hasBillSplit && items.some((it) => it.div !== null || it.share !== null)) {
    throw new FolioMathError("mixed_split_levels", "a bill-level split cannot be combined with per-item splits");
  }
  checkAmount(gross);
  checkAmount(billDiscount);

  if (items.length === 0) {
    if (billDiscount > max(gross, 0n)) throw new FolioMathError("discount_exceeds_base", "bill discount exceeds the amount");
    const net = gross - billDiscount;
    const eff = applySplit(net, billDiv, billShare);
    const base = convertToBase(eff, input.currencyCode, input.baseCurrency, rate);
    return { grossMinor: Number(gross), totalDiscountMinor: Number(billDiscount), netMinor: Number(net), effectiveMinor: Number(eff), effectiveBaseMinor: base, items: [] };
  }

  const nets: bigint[] = [];
  const shares: bigint[] = [];
  let sumGross = 0n;
  let itemDiscounts = 0n;
  let sumShares = 0n;
  let positiveNet = 0n;
  items.forEach((it, i) => {
    try {
      checkAmount(it.gross);
      if (it.discount < 0n) throw new FolioMathError("negative_discount", "discount must be >= 0");
      if (it.discount > max(it.gross, 0n)) throw new FolioMathError("discount_exceeds_base", "discount exceeds the item amount");
      checkSplit(it.div, it.share);
      const net = it.gross - it.discount;
      const share = applySplit(net, it.div, it.share);
      nets.push(net);
      shares.push(share);
      sumGross += it.gross;
      itemDiscounts += it.discount;
      sumShares += share;
      if (net > 0n) positiveNet += net;
    } catch (e) {
      if (e instanceof FolioMathError) throw new FolioMathError(e.code, `item ${i}: ${e.message}`, i);
      throw e;
    }
  });
  if (billDiscount > positiveNet) throw new FolioMathError("discount_exceeds_base", "bill discount exceeds the purchased items");
  const totalDiscount = billDiscount + itemDiscounts;
  const netTotal = sumGross - billDiscount - itemDiscounts;
  checkAmount(sumGross);
  checkAmount(totalDiscount);
  checkAmount(netTotal);

  let effective: bigint;
  let itemEff: bigint[];
  if (hasBillSplit) {
    const netAfterCoupon = spread(nets, billDiscount, nets);
    effective = applySplit(netTotal, billDiv, billShare);
    itemEff = netTotal !== 0n ? allocateProportional(effective, netAfterCoupon).map(BigInt) : nets.map(() => 0n);
  } else {
    const weights = shares.some((s) => s > 0n) ? shares : nets;
    itemEff = spread(weights, billDiscount, shares);
    effective = sumShares - billDiscount;
  }
  const { total: baseTotal, parts } = convertAllToBase(itemEff, input.currencyCode, input.baseCurrency, rate);
  checkAmount(effective);
  return {
    grossMinor: Number(sumGross),
    totalDiscountMinor: Number(totalDiscount),
    netMinor: Number(netTotal),
    effectiveMinor: Number(effective),
    effectiveBaseMinor: baseTotal,
    items: nets.map((n, i) => ({ netMinor: Number(n), shareMinor: Number(shares[i]!), effectiveMinor: Number(itemEff[i]!), effectiveBaseMinor: parts[i]! })),
  };
}

/** Non-throwing variant for live previews. */
export function tryComputeBill(input: BillCalcInput): { ok: true; totals: BillTotals } | { ok: false; error: FolioMathError } {
  try {
    return { ok: true, totals: computeBill(input) };
  } catch (e) {
    if (e instanceof FolioMathError) return { ok: false, error: e };
    throw e;
  }
}

const max = (a: bigint, b: bigint): bigint => (a > b ? a : b);
const min = (a: bigint, b: bigint): bigint => (a < b ? a : b);

function checkSplit(div: bigint | null, share: bigint | null): void {
  if (div !== null && share !== null) throw new FolioMathError("split_and_share", "split divisor and explicit share are mutually exclusive");
  if (div !== null && div < DIVISOR_ONE) throw new FolioMathError("invalid_divisor", "split divisor must be >= 1");
}

/** s | round(net / k) | net, with s constrained to [min(0,net), max(0,net)]. */
function applySplit(net: bigint, div: bigint | null, share: bigint | null): bigint {
  if (share !== null) {
    if (share < min(0n, net) || share > max(0n, net)) throw new FolioMathError("share_out_of_range", "my share must lie between 0 and the net amount");
    return share;
  }
  if (div !== null) return divRound(net * DIVISOR_ONE, div);
  return net;
}

/** Subtracts `discount` from values, apportioned over the positive part of weights. */
function spread(weights: readonly bigint[], discount: bigint, values: readonly bigint[]): bigint[] {
  const out = [...values];
  if (discount === 0n) return out;
  let portions: number[];
  try {
    portions = allocateProportional(discount, weights.map((w) => max(w, 0n)));
  } catch {
    throw new FolioMathError("discount_exceeds_base", "bill discount exceeds the purchased items");
  }
  return out.map((v, i) => v - BigInt(portions[i]!));
}
