import clsx from "clsx";
import { ArrowDownRight, ArrowUpRight } from "lucide-react";

import { percentLabel } from "../../app/format";
import { useNumberLocale } from "../../app/workspace";
import { Money } from "./Money";

/** Month-over-month change. Spending more is red, less is green. */
export function Delta({ deltaMinor, previousMinor, currency, label = "vs last month" }: { deltaMinor: number; previousMinor: number; currency: string; label?: string }) {
  const locale = useNumberLocale();
  const pct = previousMinor !== 0 ? Math.round((deltaMinor / Math.abs(previousMinor)) * 1000) / 10 : null;
  const up = deltaMinor > 0;
  const Icon = up ? ArrowUpRight : ArrowDownRight;
  return (
    <span className="inline-flex flex-wrap items-center gap-x-1.5 gap-y-0.5 text-[13px]">
      <span className={clsx("inline-flex items-center gap-0.5 font-medium", deltaMinor === 0 ? "text-muted" : up ? "text-negative" : "text-positive")}>
        {deltaMinor !== 0 && <Icon className="size-3.5" aria-hidden />}
        <Money minor={deltaMinor} currency={currency} size="sm" signed />
        {pct !== null && <span className="num">({percentLabel(pct, locale, true)})</span>}
      </span>
      <span className="text-faint">{label}</span>
    </span>
  );
}
