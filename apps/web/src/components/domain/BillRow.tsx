import type { Bill } from "@folio/shared/schemas";
import clsx from "clsx";
import { Paperclip, Repeat } from "lucide-react";
import { Link } from "react-router";

import { dateLabel } from "../../app/format";
import { useLookups, useWorkspace } from "../../app/workspace";
import { Money, Tag } from "../ui";

function billColor(b: Pick<Bill, "overview_category_id" | "items">, byId: ReturnType<typeof useLookups>["categoryById"]): string {
  const id = b.overview_category_id ?? b.items[0]?.category_id;
  return (id && byId.get(id)?.effective_color) || "var(--folio-text-tertiary)";
}

/** A bill in a list: umbrella rail, merchant, date, amount, reconcile dot. */
export function BillRow({ bill }: { bill: Bill }) {
  const { wid, locale } = useWorkspace();
  const { categoryById } = useLookups();
  const cat = categoryById.get(bill.overview_category_id ?? bill.items[0]?.category_id ?? "");
  const title = bill.overview_display_name || bill.merchant_name;
  const foreign = bill.currency_code !== bill.base_currency;
  return (
    <Link to={`/w/${wid}/bills/${bill.id}`} className="group relative flex items-center gap-3 py-3 pr-2 pl-4 transition-colors hover:bg-surface/60">
      <span className="absolute top-2.5 bottom-2.5 left-0 w-[3px] rounded-full" style={{ backgroundColor: billColor(bill, categoryById) }} aria-hidden />
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-2">
          <span className="truncate font-medium">{title}</span>
          {bill.status === "draft" && <Tag>Draft</Tag>}
          {bill.status === "pending_recurring" && <Tag color="#F59E0B">Pending</Tag>}
          {bill.recurring_template_id && bill.status === "confirmed" && <Repeat className="size-3.5 shrink-0 text-faint" aria-label="Recurring" />}
          {bill.attachments.length > 0 && <Paperclip className="size-3.5 shrink-0 text-faint" aria-label="Has receipt" />}
        </div>
        <div className="mt-0.5 truncate text-[13px] text-muted">
          {dateLabel(bill.transaction_date, locale)}
          {cat && ` · ${cat.name}`}
          {bill.item_count > 0 && ` · ${bill.item_count} item${bill.item_count === 1 ? "" : "s"}`}
          {bill.overview_display_name && bill.overview_display_name !== bill.merchant_name && ` · ${bill.merchant_name}`}
        </div>
      </div>
      <div className="flex flex-col items-end">
        <Money minor={bill.effective_base_amount_minor} currency={bill.base_currency} className="font-medium" />
        {foreign && <Money minor={bill.effective_amount_minor} currency={bill.currency_code} size="xs" tone="muted" />}
      </div>
      <span
        className={clsx("size-2 shrink-0 rounded-full", bill.is_reconciled ? "bg-positive" : "border border-hairline")}
        title={bill.is_reconciled ? "Reconciled" : "Not reconciled"}
        aria-label={bill.is_reconciled ? "Reconciled" : "Not reconciled"}
      />
    </Link>
  );
}
