import { formatMinorParts } from "@folio/shared/math";
import clsx from "clsx";

import { useNumberLocale } from "../../app/workspace";

const sizes = {
  xs: { int: "text-xs", frac: "text-xs" },
  sm: { int: "text-sm", frac: "text-sm" },
  md: { int: "text-base", frac: "text-base" },
  lg: { int: "text-xl font-semibold", frac: "text-base font-semibold" },
  xl: { int: "text-3xl font-semibold tracking-tight", frac: "text-xl font-semibold" },
  hero: { int: "text-5xl font-semibold tracking-hero sm:text-6xl", frac: "text-2xl font-semibold sm:text-3xl" },
} as const;

const SHRINK: Partial<Record<keyof typeof sizes, [keyof typeof sizes, keyof typeof sizes]>> = {
  hero: ["xl", "lg"],
  xl: ["lg", "md"],
  lg: ["md", "sm"],
};

function fitSize(size: keyof typeof sizes, integerChars: number): keyof typeof sizes {
  const steps = SHRINK[size];
  if (!steps) return size;
  return integerChars > 17 ? steps[1] : integerChars > 11 ? steps[0] : size;
}

export interface MoneyProps {
  minor: number;
  currency: string;
  size?: keyof typeof sizes;
  /** Show "+" for positive values (deltas). */
  signed?: boolean;
  tone?: "default" | "muted" | "positive" | "negative" | "auto";
  className?: string;
  locale?: string;
}

/**
 * Every figure in Folio: tabular numerals, a large integer part and smaller
 * decimals (Trade Republic style), symbol placed per locale.
 */
export function Money({ minor, currency, size = "md", signed, tone = "default", className, locale }: MoneyProps) {
  const fallback = useNumberLocale();
  const loc = locale ?? fallback;
  const p = formatMinorParts(minor, currency, { locale: loc, signDisplay: signed ? "exceptZero" : "auto" });
  // Display sizes step down for very long figures so they never overflow a card.
  const s = sizes[fitSize(size, p.integer.length)];
  const toneClass =
    tone === "muted" ? "text-muted" : tone === "positive" ? "text-positive" : tone === "negative" ? "text-negative" : tone === "auto" ? (minor > 0 ? "text-negative" : minor < 0 ? "text-positive" : "text-muted") : "";
  const sym = p.symbol ? <span className={clsx(s.frac, "font-normal opacity-80")}>{p.symbol}</span> : null;
  const sep = /^[A-Za-z]/.test(p.symbol) ? " " : "";
  return (
    <span className={clsx("num inline-flex items-baseline whitespace-nowrap", toneClass, className)} data-testid="money">
      {p.sign && <span className={s.int}>{p.sign === "-" ? "−" : p.sign}</span>}
      {!p.symbolAfter && sym}
      {!p.symbolAfter && sep}
      <span className={s.int}>{p.integer}</span>
      {p.decimal && (
        <span className={s.frac}>
          {p.decimal}
          {p.fraction}
        </span>
      )}
      {p.symbolAfter && " "}
      {p.symbolAfter && sym}
    </span>
  );
}
