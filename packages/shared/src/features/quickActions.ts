import type { BillInput, Ledger } from "../schemas";

/** A one-tap "+3,00 € Laundry" shortcut learned from the month's accumulators. */
export interface QuickAccumulator {
  merchantName: string;
  categoryId: string;
  lastAmountMinor: number;
  count: number;
  totalMinor: number;
}

export function quickAccumulators(ledger: Pick<Ledger, "accumulators"> | undefined, limit = 4): QuickAccumulator[] {
  if (!ledger) return [];
  return ledger.accumulators.slice(0, limit).map((a) => {
    const last = [...a.entries].sort((x, y) => (x.transaction_date < y.transaction_date ? 1 : -1))[0];
    return { merchantName: a.merchant_name, categoryId: a.category_id, lastAmountMinor: last?.amount_minor ?? 0, count: a.count, totalMinor: a.total_minor };
  });
}

/** The bill a quick-accumulator tap creates (base currency, today). */
export function quickBillInput(q: QuickAccumulator, transactionDate: string): BillInput {
  return { merchant_name: q.merchantName, transaction_date: transactionDate, overview_category_id: q.categoryId, gross_amount_minor: q.lastAmountMinor };
}
