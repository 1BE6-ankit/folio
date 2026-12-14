import { allNodeIds, defaultExpanded, flattenLedger, toggleExpanded, type LedgerRow } from "@folio/shared/features";
import { currentMonth, formatMinor, isValidMonth } from "@folio/shared/math";
import { useBill, useLedger, useReconcileBill } from "@folio/shared/query";
import type { Accumulator, LedgerEntry } from "@folio/shared/schemas";
import { tint } from "@folio/shared/tokens";
import clsx from "clsx";
import { Check, ChevronRight, ChevronsDownUp, ChevronsUpDown, Layers, ScrollText, StickyNote } from "lucide-react";
import { useMemo, useState } from "react";
import { Link, useSearchParams } from "react-router";

import { errorMessage } from "../../app/errors";
import { dateLabel } from "../../app/format";
import { useLookups, useWorkspace } from "../../app/workspace";
import { ModifierTags } from "../../components/domain/Modifiers";
import { AttachmentThumb, Lightbox } from "../../components/domain/Lightbox";
import { UmbrellaFilter } from "../../components/domain/UmbrellaFilter";
import { Button, Card, EmptyState, ErrorNote, Money, MonthSwitcher, PageHeader, SectionTitle, Skeleton, Spinner, Tag, useToast } from "../../components/ui";

export default function Ledger() {
  const { wid, workspace, locale } = useWorkspace();
  const [params, setParams] = useSearchParams();
  const qMonth = params.get("month");
  const month = qMonth && isValidMonth(qMonth) ? qMonth : currentMonth();
  const [umbrellas, setUmbrellas] = useState<string[]>([]);
  const ledger = useLedger(wid, month, umbrellas);
  const ccy = workspace.base_currency;
  const [expanded, setExpanded] = useState<Set<string> | null>(null);
  const [openBills, setOpenBills] = useState<Set<string>>(new Set());
  const data = ledger.data;
  const exp = useMemo(() => expanded ?? (data ? defaultExpanded(data.umbrellas) : new Set<string>()), [expanded, data]);
  const rows = useMemo(() => (data ? flattenLedger(data.umbrellas, exp) : []), [data, exp]);

  const setMonth = (m: string) => {
    setParams(m === currentMonth() ? {} : { month: m }, { replace: true });
    setOpenBills(new Set());
  };

  return (
    <div>
      <PageHeader
        title="Ledger"
        subtitle="Every euro of the month, rolled up by category."
        actions={<MonthSwitcher month={month} onChange={setMonth} locale={locale} />}
      />
      <div className="mb-5">
        <UmbrellaFilter selected={umbrellas} onChange={setUmbrellas} />
      </div>

      {ledger.error && <ErrorNote error={errorMessage(ledger.error)} onRetry={() => void ledger.refetch()} />}
      {ledger.isLoading && <Skeleton className="h-96" />}

      {data && (
        <div className="space-y-8">
          <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
            <Summary label="Total" minor={data.totals.total_minor} ccy={ccy} className="col-span-2 lg:col-span-1" />
            <Summary label="Baseline" minor={data.totals.baseline_minor} ccy={ccy} />
            <Summary label="Discounts saved" minor={data.totals.discounts_saved_minor} ccy={ccy} tone="positive" />
            <Card className="p-4">
              <p className="text-[13px] text-muted">Reconciled</p>
              <p className="num mt-1 text-xl font-semibold">
                {data.totals.reconciled_count}
                <span className="text-base text-faint">/{data.totals.bill_count}</span>
              </p>
              <div className="mt-2 h-1 overflow-hidden rounded-full bg-surface">
                <div className="h-full rounded-full bg-positive" style={{ width: `${data.totals.bill_count ? (data.totals.reconciled_count / data.totals.bill_count) * 100 : 0}%` }} />
              </div>
            </Card>
          </div>

          {data.accumulators.length > 0 && (
            <section aria-label="Accumulators">
              <SectionTitle>Accumulators</SectionTitle>
              <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
                {data.accumulators.map((a) => (
                  <AccumulatorCard key={`${a.normalized_merchant}-${a.category_id}`} acc={a} ccy={ccy} />
                ))}
              </div>
            </section>
          )}

          <section aria-label="Category sheet">
            <SectionTitle
              action={
                rows.length > 0 && (
                  <div className="flex gap-1">
                    <Button size="sm" variant="ghost" icon={<ChevronsUpDown className="size-4" />} onClick={() => setExpanded(allNodeIds(data.umbrellas))}>
                      Expand all
                    </Button>
                    <Button size="sm" variant="ghost" icon={<ChevronsDownUp className="size-4" />} onClick={() => setExpanded(new Set())}>
                      Collapse
                    </Button>
                  </div>
                )
              }
            >
              Sheet
            </SectionTitle>
            <Card className="overflow-hidden">
              {rows.length === 0 ? (
                <EmptyState icon={<ScrollText className="size-5" />} title="Nothing booked this month" body="Bills you add show up here, rolled up by umbrella and category." />
              ) : (
                <div role="treegrid" aria-label="Ledger" className="divide-y divide-hairline">
                  {rows.map((r) =>
                    r.kind === "node" ? (
                      <NodeRow key={r.id} row={r} ccy={ccy} onToggle={() => setExpanded(toggleExpanded(exp, r.node.category_id))} />
                    ) : (
                      <EntryRow key={r.id} row={r} ccy={ccy} open={openBills.has(r.entry.bill_id)} onToggle={() => setOpenBills(toggleExpanded(openBills, r.entry.bill_id))} />
                    ),
                  )}
                </div>
              )}
              {rows.length > 0 && (
                <div className="flex items-center justify-between border-t border-hairline bg-surface/40 px-4 py-3 text-sm">
                  <span className="font-semibold">Month total</span>
                  <Money minor={data.totals.total_minor} currency={ccy} size="lg" />
                </div>
              )}
            </Card>
            {data.totals.discounts_saved_minor > 0 && (
              <p className="mt-3 text-[13px] text-muted">
                Coupons and line discounts saved you <Money minor={data.totals.discounts_saved_minor} currency={ccy} size="xs" tone="positive" className="font-semibold" /> this month.
              </p>
            )}
            {data.pending_recurring.length > 0 && (
              <p className="mt-2 text-[13px] text-warning">
                {data.pending_recurring.length} recurring bill{data.pending_recurring.length === 1 ? " is" : "s are"} waiting for confirmation on{" "}
                <Link to={`/w/${wid}`} className="underline underline-offset-2">
                  Home
                </Link>{" "}
                and not counted yet.
              </p>
            )}
          </section>
        </div>
      )}
    </div>
  );
}

function Summary({ label, minor, ccy, tone, className }: { label: string; minor: number; ccy: string; tone?: "positive"; className?: string }) {
  return (
    <Card className={clsx("min-w-0 p-4", className)}>
      <p className="text-[13px] text-muted">{label}</p>
      <Money minor={minor} currency={ccy} size="lg" className="mt-1" tone={tone ?? "default"} />
    </Card>
  );
}

const INDENT = 18;

function NodeRow({ row, ccy, onToggle }: { row: Extract<LedgerRow, { kind: "node" }>; ccy: string; onToggle: () => void }) {
  const n = row.node;
  const root = row.depth === 0;
  return (
    <div
      role="row"
      aria-level={row.depth + 1}
      aria-expanded={row.hasChildren ? row.expanded : undefined}
      className={clsx("relative flex min-h-12 cursor-pointer items-center gap-2 pr-4 select-none hover:bg-surface/50", root && "bg-surface/30")}
      style={{ paddingLeft: 12 + row.indent * INDENT }}
      onClick={row.hasChildren ? onToggle : undefined}
    >
      {root && <span className="absolute top-0 bottom-0 left-0 w-[3px]" style={{ backgroundColor: n.color }} aria-hidden />}
      <ChevronRight className={clsx("size-4 shrink-0 text-faint transition-transform", row.expanded && "rotate-90", !row.hasChildren && "invisible")} aria-hidden />
      {!root && <span className="size-2 shrink-0 rounded-full" style={{ backgroundColor: tint(row.rootColor, 0.7) }} aria-hidden />}
      <span role="gridcell" className={clsx("min-w-0 flex-1 truncate", root ? "font-semibold" : "font-medium")}>
        {row.hasChildren ? (
          <button type="button" className="text-left" aria-label={`${row.expanded ? "Collapse" : "Expand"} ${n.name}`} onClick={(e) => (e.stopPropagation(), onToggle())}>
            {n.name}
          </button>
        ) : (
          n.name
        )}
        {root && n.include_in_baseline && <Tag className="ml-2 align-middle">Baseline</Tag>}
      </span>
      {n.own_minor !== 0 && n.own_minor !== n.total_minor && row.expanded && (
        <span className="hidden text-xs text-faint sm:inline">
          direct <Money minor={n.own_minor} currency={ccy} size="xs" tone="muted" />
        </span>
      )}
      <span role="gridcell">
        <Money minor={n.total_minor} currency={ccy} className={root ? "font-semibold" : "font-medium"} />
      </span>
    </div>
  );
}

function EntryRow({ row, ccy, open, onToggle }: { row: Extract<LedgerRow, { kind: "entry" }>; ccy: string; open: boolean; onToggle: () => void }) {
  const { wid, locale } = useWorkspace();
  const e = row.entry;
  const reconcile = useReconcileBill(wid);
  const toast = useToast();
  const isOverview = e.kind === "overview";
  return (
    <>
      <div role="row" aria-level={row.depth + 1} className="group flex min-h-12 items-center gap-2 pr-4 hover:bg-surface/40" style={{ paddingLeft: 12 + row.indent * INDENT }}>
        {isOverview ? (
          <button type="button" onClick={onToggle} aria-expanded={open} aria-label={`${open ? "Hide" : "Show"} items of ${e.label}`} className="grid size-4 shrink-0 place-items-center text-faint">
            <ChevronRight className={clsx("size-4 transition-transform", open && "rotate-90")} />
          </button>
        ) : (
          <span className="w-4 shrink-0" />
        )}
        <div role="gridcell" className="min-w-0 flex-1 py-2">
          <Link to={`/w/${wid}/bills/${e.bill_id}`} className="block truncate text-sm hover:underline">
            {e.label}
          </Link>
          <p className="truncate text-xs text-faint">
            {dateLabel(e.transaction_date, locale)}
            {e.kind !== "bill" && e.merchant_name !== e.label && ` · ${e.merchant_name}`}
            {isOverview && (
              <>
                {" · "}
                <Layers className="inline size-3 align-[-2px]" aria-hidden /> {e.item_count} items
              </>
            )}
            {e.note && (
              <>
                {" · "}
                <StickyNote className="inline size-3 align-[-2px]" aria-hidden /> {e.note}
              </>
            )}
          </p>
        </div>
        <Money minor={e.amount_minor} currency={ccy} size="sm" />
        <ReconcileToggle
          entry={e}
          busy={reconcile.isPending}
          onToggle={() =>
            reconcile.mutate({ id: e.bill_id, reconciled: !e.is_reconciled }, { onError: (err) => toast.show(errorMessage(err), { tone: "error" }) })
          }
        />
      </div>
      {isOverview && open && <OverviewItems billId={e.bill_id} indent={12 + (row.indent + 1) * INDENT} />}
    </>
  );
}

function ReconcileToggle({ entry, busy, onToggle }: { entry: LedgerEntry; busy: boolean; onToggle: () => void }) {
  return (
    <button
      type="button"
      role="checkbox"
      aria-checked={entry.is_reconciled}
      aria-label={`Reconciled: ${entry.label}`}
      disabled={busy}
      onClick={onToggle}
      className={clsx(
        "grid size-6 shrink-0 place-items-center rounded-full border transition-colors",
        entry.is_reconciled ? "border-positive bg-positive text-black" : "border-hairline text-transparent hover:border-positive/60",
      )}
    >
      <Check className="size-3.5" strokeWidth={3} />
    </button>
  );
}

/** Expanded overview row: the bill's own items and its receipt. */
function OverviewItems({ billId, indent }: { billId: string; indent: number }) {
  const { wid, locale } = useWorkspace();
  const { categoryById } = useLookups();
  const bill = useBill(wid, billId);
  const [lightbox, setLightbox] = useState<number | null>(null);
  if (bill.isLoading)
    return (
      <div className="py-3" style={{ paddingLeft: indent }}>
        <Spinner className="size-4 text-faint" label="Loading items" />
      </div>
    );
  if (!bill.data) return null;
  const b = bill.data;
  return (
    <div className="bg-surface/30 py-2 pr-4" style={{ paddingLeft: indent }}>
      <ul className="space-y-1.5" aria-label="Bill items">
        {b.items.map((it) => {
          const c = categoryById.get(it.category_id);
          return (
            <li key={it.id} className="flex items-center gap-2 text-[13px]">
              <span className="size-1.5 shrink-0 rounded-full" style={{ backgroundColor: c?.effective_color }} aria-hidden />
              <span className="min-w-0 flex-1 truncate">
                {it.display_name || it.raw_name}
                <span className="text-faint"> · {c?.name}</span>
              </span>
              <ModifierTags ids={it.modifier_ids} />
              {it.discount_amount_minor > 0 && <Tag color="#10B981" title="Discount">−{formatMinor(it.discount_amount_minor, b.currency_code, { locale, symbol: "none" })}</Tag>}
              <Money minor={it.effective_base_amount_minor} currency={b.base_currency} size="xs" tone="muted" />
            </li>
          );
        })}
      </ul>
      {b.attachments.length > 0 && (
        <div className="mt-3 flex gap-2">
          {b.attachments.map((a, i) => (
            <AttachmentThumb key={a.id} attachment={a} onOpen={() => setLightbox(i)} className="relative size-14 shrink-0 overflow-hidden rounded-lg border border-hairline bg-surface" />
          ))}
        </div>
      )}
      <Lightbox attachments={b.attachments} index={lightbox} onClose={() => setLightbox(null)} />
    </div>
  );
}

function AccumulatorCard({ acc, ccy }: { acc: Accumulator; ccy: string }) {
  const { locale } = useWorkspace();
  const { categoryById } = useLookups();
  const c = categoryById.get(acc.category_id);
  return (
    <Card className="p-4">
      <div className="flex items-center justify-between gap-2">
        <div className="min-w-0">
          <p className="truncate font-medium">{acc.merchant_name}</p>
          <p className="truncate text-xs text-faint">{c?.name ?? "—"}</p>
        </div>
        <span className="num rounded-full bg-surface px-2 py-0.5 text-xs font-semibold">×{acc.count}</span>
      </div>
      <Money minor={acc.total_minor} currency={ccy} size="lg" className="mt-3" />
      <div className="mt-3 flex flex-wrap gap-1">
        {acc.entries.slice(0, 8).map((e, i) => (
          <span key={`${e.bill_id}-${i}`} className="num rounded-md bg-surface px-1.5 py-0.5 text-[11px] text-muted">
            {dateLabel(e.transaction_date, locale)}
          </span>
        ))}
      </div>
    </Card>
  );
}
