import { tint } from "@folio/shared/tokens";
import clsx from "clsx";
import type { ButtonHTMLAttributes, ReactNode } from "react";

export interface PillProps extends Omit<ButtonHTMLAttributes<HTMLButtonElement>, "color"> {
  color?: string | undefined;
  active?: boolean;
  dot?: boolean;
  children: ReactNode;
}

/** Umbrella / modifier pill: tinted with its color when active. */
export function Pill({ color, active, dot = true, className, children, type = "button", ...rest }: PillProps) {
  const style = active && color ? { backgroundColor: tint(color, 0.16), color, borderColor: tint(color, 0.45) } : undefined;
  return (
    <button
      type={type}
      aria-pressed={active}
      className={clsx(
        "inline-flex h-8 shrink-0 items-center gap-1.5 rounded-full border px-3 text-[13px] font-medium transition-colors",
        active ? (color ? "" : "border-fg bg-fg text-bg") : "border-hairline text-muted hover:text-fg",
        className,
      )}
      style={style}
      {...rest}
    >
      {dot && color && <span className="size-2 rounded-full" style={{ backgroundColor: color }} aria-hidden />}
      {children}
    </button>
  );
}

/** Static colored tag (modifier short codes, statuses). */
export function Tag({ color, children, className, title }: { color?: string | undefined; children: ReactNode; className?: string; title?: string }) {
  return (
    <span
      title={title}
      className={clsx("inline-flex h-5 items-center rounded-md px-1.5 text-[11px] font-semibold tracking-wide", !color && "bg-surface text-muted", className)}
      style={color ? { backgroundColor: tint(color, 0.16), color } : undefined}
    >
      {children}
    </span>
  );
}
