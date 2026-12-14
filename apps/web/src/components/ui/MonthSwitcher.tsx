import { currentMonth, shiftMonth } from "@folio/shared/math";
import { ChevronLeft, ChevronRight } from "lucide-react";

import { monthLabel } from "../../app/format";
import { Button } from "./Button";

/** Previous / next month (no <input type="month">: Safari/Firefox lack it). */
export function MonthSwitcher({ month, onChange, locale, allowFuture = true }: { month: string; onChange: (m: string) => void; locale: string; allowFuture?: boolean }) {
  const now = currentMonth();
  return (
    <div className="inline-flex items-center gap-1 rounded-full bg-surface p-1">
      <Button size="iconSm" variant="ghost" aria-label="Previous month" onClick={() => onChange(shiftMonth(month, -1))} icon={<ChevronLeft className="size-4" />} />
      <button type="button" className="min-w-32 px-1 text-center text-[13px] font-semibold" onClick={() => onChange(now)} title="Jump to this month">
        {monthLabel(month, locale)}
      </button>
      <Button size="iconSm" variant="ghost" aria-label="Next month" disabled={!allowFuture && month >= now} onClick={() => onChange(shiftMonth(month, 1))} icon={<ChevronRight className="size-4" />} />
    </div>
  );
}
