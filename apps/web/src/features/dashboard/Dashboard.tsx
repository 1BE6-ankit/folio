import { quickAccumulators, quickBillInput } from "@folio/shared/features";
import { currentMonth, formatMinor, formatMinorForInput, parseUserAmount, todayLocal } from "@folio/shared/math";
import { useBills, useConfirmRecurring, useCreateBill, useDeleteBill, useLedger, usePendingRecurring, useSeedStarter } from "@folio/shared/query";
import type { Bill } from "@folio/shared/schemas";
import { Camera, FileUp, Keyboard, Plus, Receipt, Repeat, Sparkles } from "lucide-react";
import { useRef, useState, type ReactNode } from "react";
import { Link, useNavigate } from "react-router";

import { errorMessage } from "../../app/errors";
import { dateLabel, monthLabel } from "../../app/format";
import { useLookups, useWorkspace } from "../../app/workspace";
import { BillRow } from "../../components/domain/BillRow";
import { UmbrellaFilter } from "../../components/domain/UmbrellaFilter";
import { AmountInput, Button, Card, Delta, Dialog, EmptyState, ErrorNote, Field, Money, MonthSwitcher, SectionTitle, Skeleton, useToast } from "../../components/ui";
import { setPendingCaptureFiles } from "../capture/pendingFiles";

export default function Dashboard() {
  const { wid, workspace, user, locale } = useWorkspace();
  const { categories, isLoading: lookupsLoading } = useLookups();
  const [month, setMonth] = useState(currentMonth);
  const [umbrellas, setUmbrellas] = useState<string[]>([]);
  const ledger = useLedger(wid, month, umbrellas);
  const bills = useBills(wid, { limit: 10 });
  const recent = (bills.data?.bills ?? []).filter((b) => b.status !== "pending_recurring").slice(0, 8);
  const ccy = workspace.base_currency;
  const first = (user.display_name ?? "").split(" ")[0];

  return (
    <div className="space-y-8">
      <header className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <p className="text-sm text-muted">{greeting()}{first ? `, ${first}` : ""}</p>
          <h1 className="text-2xl font-semibold tracking-tight">Pulse</h1>
        </div>
        <MonthSwitcher month={month} onChange={setMonth} locale={locale} />
      </header>

      {!lookupsLoading && categories.length === 0 && <StarterCard />}

      <section aria-label="Spending this month" className="space-y-4">
        <UmbrellaFilter selected={umbrellas} onChange={setUmbrellas} />
        {ledger.error ? (
          <ErrorNote error={errorMessage(ledger.error)} onRetry={() => void ledger.refetch()} />
        ) : (
          <div className="grid gap-3 md:grid-cols-[1.4fr_1fr]">
            <Card className="p-6">
              <p className="text-[13px] font-medium text-muted">Total spent · {monthLabel(month, locale)}</p>
              <div className="mt-2">{ledger.data ? <Money minor={ledger.data.totals.total_minor} currency={ccy} size="hero" /> : <Skeleton className="h-14 w-56" />}</div>
              <div className="mt-3 min-h-5">{ledger.data && <Delta deltaMinor={ledger.data.delta.total_minor} previousMinor={ledger.data.previous.total_minor} currency={ccy} />}</div>
            </Card>
            <Card className="flex flex-col justify-between p-6">
              <div>
                <p className="text-[13px] font-medium text-muted">Baseline · fixed + essentials</p>
                <div className="mt-2">{ledger.data ? <Money minor={ledger.data.totals.baseline_minor} currency={ccy} size="xl" /> : <Skeleton className="h-9 w-40" />}</div>
                <div className="mt-2 min-h-5">{ledger.data && <Delta deltaMinor={ledger.data.delta.baseline_minor} previousMinor={ledger.data.previous.baseline_minor} currency={ccy} />}</div>
              </div>
              {ledger.data && (
                <div className="mt-5 grid grid-cols-3 gap-2 border-t border-hairline pt-4 text-[13px]">
                  <Stat label="Bills" value={String(ledger.data.totals.bill_count)} />
                  <Stat label="Reconciled" value={`${ledger.data.totals.reconciled_count}/${ledger.data.totals.bill_count}`} />
                  <div>
                    <p className="text-faint">Saved</p>
                    <Money minor={ledger.data.totals.discounts_saved_minor} currency={ccy} size="sm" tone="positive" className="font-medium" />
                  </div>
                </div>
              )}
            </Card>
          </div>
        )}
      </section>

      <PendingStrip month={month} />

      <QuickCapture month={month} />

      <section>
        <SectionTitle
          action={
            <Link to={`/w/${wid}/ledger?month=${month}`} className="text-[13px] font-medium text-muted hover:text-fg">
              Open ledger →
            </Link>
          }
        >
          Recent bills
        </SectionTitle>
        <Card className="divide-y divide-hairline overflow-hidden">
          {bills.isLoading && Array.from({ length: 4 }, (_, i) => <Skeleton key={i} className="m-4 h-10" />)}
          {bills.error && <div className="p-4"><ErrorNote error={errorMessage(bills.error)} onRetry={() => void bills.refetch()} /></div>}
          {bills.data && recent.length === 0 && (
            <EmptyState icon={<Receipt className="size-5" />} title="No bills yet" body="Scan a receipt or add a bill to see it here." action={<Link to={`/w/${wid}/capture`}><Button variant="primary" icon={<Plus className="size-4" />}>Add your first bill</Button></Link>} />
          )}
          {recent.map((b) => (
            <BillRow key={b.id} bill={b} />
          ))}
        </Card>
      </section>
    </div>
  );
}

function greeting(now = new Date()) {
  const h = now.getHours();
  return h < 5 ? "Good night" : h < 12 ? "Good morning" : h < 18 ? "Good afternoon" : "Good evening";
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <p className="text-faint">{label}</p>
      <p className="num font-medium">{value}</p>
    </div>
  );
}

function StarterCard() {
  const { wid } = useWorkspace();
  const seed = useSeedStarter(wid);
  const toast = useToast();
  return (
    <Card className="flex flex-wrap items-center justify-between gap-4 p-5">
      <div className="flex items-start gap-3">
        <span className="grid size-10 shrink-0 place-items-center rounded-full bg-positive/15 text-positive">
          <Sparkles className="size-5" />
        </span>
        <div>
          <p className="font-medium">Start with a ready-made category tree</p>
          <p className="text-sm text-muted">Essentials, Fixed, Misc and Investments with sensible sub-categories and modifiers. You can rename or remove any of them later.</p>
        </div>
      </div>
      <Button
        variant="primary"
        loading={seed.isPending}
        onClick={() =>
          seed.mutate(undefined, {
            onSuccess: (r) => toast.show(`Added ${r.categories_created} categories and ${r.modifiers_created} modifiers`),
            onError: (e) => toast.show(errorMessage(e), { tone: "error" }),
          })
        }
      >
        Use starter set
      </Button>
    </Card>
  );
}

/** Pending recurring bills for the month, each confirmable with one tap. */
function PendingStrip({ month }: { month: string }) {
  const { wid } = useWorkspace();
  const pending = usePendingRecurring(wid, month);
  const confirm = useConfirmRecurring(wid);
  const toast = useToast();
  const [adjust, setAdjust] = useState<Bill | null>(null);
  const bills = pending.data?.bills ?? [];
  if (bills.length === 0) return null;
  const run = (b: Bill, amount?: number) =>
    confirm.mutate(
      { templateId: b.recurring_template_id!, body: { month, ...(amount !== undefined ? { amount_minor: amount } : {}) } },
      {
        onSuccess: (bill) => {
          toast.show(`${bill.merchant_name} confirmed · ${formatMinor(bill.effective_amount_minor, bill.currency_code)}`);
          setAdjust(null);
        },
        onError: (e) => toast.show(errorMessage(e), { tone: "error" }),
      },
    );
  return (
    <section aria-label="Pending recurring bills">
      <SectionTitle>Due this month</SectionTitle>
      <div className="scrollbar-none -mx-4 flex snap-x gap-3 overflow-x-auto px-4 pb-1 sm:mx-0 sm:px-0">
        {bills.map((b) => (
          <PendingCard key={b.id} bill={b} busy={confirm.isPending && confirm.variables?.templateId === b.recurring_template_id} onConfirm={() => run(b)} onAdjust={() => setAdjust(b)} />
        ))}
      </div>
      {adjust && <AdjustDialog bill={adjust} onClose={() => setAdjust(null)} onConfirm={(amount) => run(adjust, amount)} busy={confirm.isPending} />}
    </section>
  );
}

function PendingCard({ bill, busy, onConfirm, onAdjust }: { bill: Bill; busy: boolean; onConfirm: () => void; onAdjust: () => void }) {
  const { locale } = useWorkspace();
  const { categoryById } = useLookups();
  const cat = categoryById.get(bill.overview_category_id ?? "");
  return (
    <Card className="w-64 shrink-0 snap-start p-4">
      <div className="flex items-center gap-2 text-[13px] text-muted">
        <Repeat className="size-3.5" aria-hidden />
        <span className="truncate">Due {dateLabel(bill.transaction_date, locale)}</span>
        {cat && <span className="ml-auto size-2 shrink-0 rounded-full" style={{ backgroundColor: cat.effective_color }} title={cat.name} />}
      </div>
      <p className="mt-2 truncate font-medium">{bill.overview_display_name || bill.merchant_name}</p>
      <Money minor={bill.effective_amount_minor} currency={bill.currency_code} size="lg" className="mt-1" />
      <div className="mt-4 flex gap-2">
        <Button variant="positive" size="sm" className="flex-1 justify-center" loading={busy} onClick={onConfirm} aria-label={`Confirm ${bill.merchant_name}`}>
          Confirm
        </Button>
        <Button size="sm" onClick={onAdjust}>
          Adjust
        </Button>
      </div>
    </Card>
  );
}

function AdjustDialog({ bill, onClose, onConfirm, busy }: { bill: Bill; onClose: () => void; onConfirm: (amount: number) => void; busy: boolean }) {
  const { locale } = useWorkspace();
  const [text, setText] = useState(formatMinorForInput(bill.gross_amount_minor, bill.currency_code, locale));
  let amount: number | null = null;
  try {
    amount = parseUserAmount(text, bill.currency_code, locale);
  } catch {
    amount = null;
  }
  return (
    <Dialog
      open
      onClose={onClose}
      title={`Confirm ${bill.merchant_name}`}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="positive" disabled={amount === null} loading={busy} onClick={() => amount !== null && onConfirm(amount)}>
            Confirm
          </Button>
        </>
      }
    >
      <Field label="Amount this month" error={amount === null ? "Enter a valid amount" : undefined}>
        {(id, d) => <AmountInput id={id} aria-describedby={d} value={text} onChange={(e) => setText(e.target.value)} invalid={amount === null} suffix={bill.currency_code} data-autofocus />}
      </Field>
    </Dialog>
  );
}

/** Scan / upload / manual entry, plus one-tap repeats of this month's accumulators. */
function QuickCapture({ month }: { month: string }) {
  const { wid, workspace } = useWorkspace();
  const navigate = useNavigate();
  const camera = useRef<HTMLInputElement>(null);
  const files = useRef<HTMLInputElement>(null);
  const ledger = useLedger(wid, month);
  const create = useCreateBill(wid);
  const remove = useDeleteBill(wid);
  const toast = useToast();
  const quick = quickAccumulators(ledger.data);
  const onFiles = (list: FileList | null) => {
    if (!list || list.length === 0) return;
    setPendingCaptureFiles(Array.from(list));
    navigate(`/w/${wid}/capture`);
  };
  return (
    <section aria-label="Quick capture">
      <SectionTitle>Quick capture</SectionTitle>
      <Card className="p-3">
        <div className="grid grid-cols-3 gap-2">
          <DockButton icon={<Camera className="size-5" />} label="Scan receipt" onClick={() => camera.current?.click()} primary />
          <DockButton icon={<FileUp className="size-5" />} label="Upload" onClick={() => files.current?.click()} />
          <DockButton icon={<Keyboard className="size-5" />} label="Type it in" onClick={() => navigate(`/w/${wid}/capture?mode=manual`)} />
        </div>
        <input ref={camera} type="file" accept="image/*" capture="environment" multiple hidden onChange={(e) => onFiles(e.target.files)} data-testid="camera-input" />
        <input ref={files} type="file" accept="image/jpeg,image/png,image/webp,application/pdf" multiple hidden onChange={(e) => onFiles(e.target.files)} data-testid="file-input" />
        {quick.length > 0 && (
          <div className="mt-3 flex flex-wrap gap-2 border-t border-hairline px-1 pt-3">
            {quick.map((q) => (
              <button
                key={`${q.merchantName}-${q.categoryId}`}
                type="button"
                disabled={create.isPending}
                className="inline-flex h-9 items-center gap-2 rounded-full bg-surface px-3.5 text-[13px] font-medium hover:bg-[color-mix(in_srgb,var(--folio-surface)_80%,var(--folio-text)_10%)] disabled:opacity-50"
                onClick={() =>
                  create.mutate(quickBillInput(q, todayLocal()), {
                    onSuccess: (bill) =>
                      toast.show(`Added ${q.merchantName} · ${formatMinor(q.lastAmountMinor, workspace.base_currency)}`, {
                        action: { label: "Undo", run: () => remove.mutate(bill.id) },
                      }),
                    onError: (e) => toast.show(errorMessage(e), { tone: "error" }),
                  })
                }
              >
                <Plus className="size-3.5 text-positive" aria-hidden />
                <Money minor={q.lastAmountMinor} currency={workspace.base_currency} size="sm" />
                <span className="text-muted">{q.merchantName}</span>
                <span className="num text-xs text-faint">×{q.count}</span>
              </button>
            ))}
          </div>
        )}
      </Card>
    </section>
  );
}

function DockButton({ icon, label, onClick, primary }: { icon: ReactNode; label: string; onClick: () => void; primary?: boolean }) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={
        primary
          ? "flex flex-col items-center justify-center gap-2 rounded-2xl bg-positive py-4 text-[13px] font-semibold text-black transition-opacity hover:opacity-90"
          : "flex flex-col items-center justify-center gap-2 rounded-2xl bg-surface py-4 text-[13px] font-medium text-fg transition-colors hover:bg-[color-mix(in_srgb,var(--folio-surface)_80%,var(--folio-text)_8%)]"
      }
    >
      {icon}
      {label}
    </button>
  );
}
