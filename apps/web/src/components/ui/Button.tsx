import clsx from "clsx";
import type { ButtonHTMLAttributes, ReactNode } from "react";

import { Spinner } from "./Spinner";

const variants = {
  primary: "bg-fg text-bg hover:opacity-90",
  secondary: "bg-surface text-fg hover:bg-[color-mix(in_srgb,var(--folio-surface)_80%,var(--folio-text)_8%)]",
  ghost: "text-muted hover:text-fg hover:bg-surface",
  positive: "bg-positive text-black hover:opacity-90",
  danger: "bg-negative/15 text-negative hover:bg-negative/25",
} as const;

const sizes = {
  sm: "h-8 px-3 text-[13px] gap-1.5",
  md: "h-10 px-4 text-sm gap-2",
  lg: "h-12 px-5 text-[15px] gap-2",
  icon: "size-9 justify-center",
  iconSm: "size-7 justify-center",
} as const;

export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: keyof typeof variants;
  size?: keyof typeof sizes;
  loading?: boolean;
  icon?: ReactNode;
}

export function Button({ variant = "secondary", size = "md", loading, icon, className, children, disabled, type = "button", ...rest }: ButtonProps) {
  return (
    <button
      type={type}
      className={clsx(
        "inline-flex shrink-0 select-none items-center rounded-full font-medium transition-[opacity,background-color,color] duration-150 disabled:pointer-events-none disabled:opacity-40",
        variants[variant],
        sizes[size],
        className,
      )}
      disabled={disabled || loading}
      aria-busy={loading || undefined}
      {...rest}
    >
      {loading ? <Spinner className="size-4" /> : icon}
      {children}
    </button>
  );
}
