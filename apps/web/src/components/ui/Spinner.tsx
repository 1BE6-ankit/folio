import clsx from "clsx";

export function Spinner({ className, label }: { className?: string; label?: string }) {
  return (
    <span role={label ? "status" : undefined} aria-label={label} className={clsx("inline-block size-5 animate-spin rounded-full border-2 border-current border-t-transparent opacity-70", className)} />
  );
}

export function Skeleton({ className }: { className?: string }) {
  return <div className={clsx("animate-pulse rounded-lg bg-surface", className)} aria-hidden />;
}
