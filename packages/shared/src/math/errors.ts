/** Stable error codes shared with services/api (see contract/accounting-parity.v1.json). */
export type MathErrorCode =
  | "negative_discount"
  | "discount_exceeds_base"
  | "invalid_divisor"
  | "split_and_share"
  | "share_out_of_range"
  | "mixed_split_levels"
  | "too_many_items"
  | "unknown_currency"
  | "invalid_rate"
  | "amount_out_of_range"
  | "invalid_decimal"
  | "divide_by_zero"
  | "invalid_month"
  | "invalid_date";

/** A money / accounting rule violation, identified by a stable code. */
export class FolioMathError extends Error {
  readonly code: MathErrorCode;
  /** Index of the offending line item, when the error concerns one. */
  readonly itemIndex: number | undefined;

  constructor(code: MathErrorCode, message?: string, itemIndex?: number) {
    super(message ?? code);
    this.name = "FolioMathError";
    this.code = code;
    this.itemIndex = itemIndex;
  }
}

export function isFolioMathError(e: unknown): e is FolioMathError {
  return e instanceof FolioMathError;
}
