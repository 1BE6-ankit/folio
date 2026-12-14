export function Logo() {
  return (
    <span className="inline-flex items-center gap-2 text-[17px] font-semibold tracking-tight">
      <svg viewBox="0 0 32 32" className="size-6" aria-hidden>
        <rect width="32" height="32" rx="8" fill="var(--folio-text)" />
        <rect x="8" y="7" width="3" height="18" rx="1.5" fill="#10B981" />
        <path d="M14 9h10M14 16h7M14 23h9" stroke="var(--folio-bg)" strokeWidth="2.4" strokeLinecap="round" />
      </svg>
      Folio
    </span>
  );
}
