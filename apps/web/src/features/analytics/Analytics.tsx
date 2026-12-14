import { currentMonth, formatMinor, formatQuantity, minorExponent, monthRange, parseQuantity, shiftMonth } from "@folio/shared/math";
import { useAnalyticsModifiers, useAnalyticsOverview, useItemInflation } from "@folio/shared/query";
import type { AnalyticsNode } from "@folio/shared/schemas";
import clsx from "clsx";
import { ChevronRight, Search } from "lucide-react";
import { useMemo, useState } from "react";
import { Bar, BarChart, CartesianGrid, Line, LineChart, ReferenceLine, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";

import { errorMessage } from "../../app/errors";
import { compactLabel, monthLabel, monthShort, percentLabel } from "../../app/format";
import { useDebounced } from "../../app/useDebounced";
import { useLookups, useWorkspace } from "../../app/workspace";
import { CategoryPicker } from "../../components/domain/CategoryPicker";
import { UmbrellaFilter } from "../../components/domain/UmbrellaFilter";
import { Card, EmptyState, ErrorNote, Input, Money, PageHeader, Segmented, SectionTitle, Skeleton } from "../../components/ui";

type Range = "3" | "6" | "12";

export default function Analytics() {
  const { wid, workspace, locale } = useWorkspace();
  const [range, setRange] = useState<Range>("6");
  const [umbrellas, setUmbrellas] = useState<string[]>([]);
  const to = currentMonth();
  const from = shiftMonth(to, -(Number(range) - 1));
  const overview = useAnalyticsOverview(wid, { from, to, umbrellaIds: umbrellas });
  const modifiers = useAnalyticsModifiers(wid, { from, to, umbrellaIds: umbrellas });
  const ccy = workspace.base_currency;
  const d = overview.data;

  return (
    <div className="space-y-8">
      <PageHeader
        title="Insights"
        subtitle={`${monthLabel(from, locale, "short")} – ${monthLabel(to, locale, "short")}`}
        actions={
          <Segmented
            label="Range"
            value={range}
            onChange={setRange}
            options={[
              { value: "3", label: "3M" },
              { value: "6", label: "6M" },
              { value: "12", label: "12M" },
            ]}
          />
        }
      />
      <UmbrellaFilter selected={umbrellas} onChange={setUmbrellas} />
      {overview.error && <ErrorNote error={errorMessage(overview.error)} onRetry={() => void overview.refetch()} />}
      {overview.isLoading && <Skeleton className="h-80" />}
      {d && (
        <>
          <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
            <Kpi label="Total spent" minor={d.total_minor} ccy={ccy} />
            <Kpi label="Per month" minor={d.total_average_minor} ccy={ccy} />
            <Kpi label="Baseline total" minor={d.baseline_minor} ccy={ccy} />
            <Kpi label="Baseline per month" minor={d.baseline_average_minor} ccy={ccy} />
          </div>
          <TrendChart months={d.months} from={from} to={to} avg={d.total_average_minor} ccy={ccy} />
          <DrillDown tree={d.tree} ccy={ccy} />
        </>
      )}
      <section aria-label="Modifiers">
        <SectionTitle>Modifiers</SectionTitle>
        <Card className="p-5">
          {modifiers.isLoading && <Skeleton className="h-32" />}
          {modifiers.error && <ErrorNote error={errorMessage(modifiers.error)} />}
          {modifiers.data && modifiers.data.modifiers.length === 0 && <EmptyState title="No modifiers used yet" body="Tag items as Healthy, Lazy or Treat to see where those habits add up." />}
          {modifiers.data && modifiers.data.modifiers.length > 0 && (
            <BarList
              rows={modifiers.data.modifiers.map((m) => ({
                id: m.modifier_id,
                label: m.name,
                sub: `${m.short_code} · ${m.line_count} line${m.line_count === 1 ? "" : "s"}${m.by_umbrella.length ? " · " + m.by_umbrella.map((u) => `${u.name} ${formatMinor(u.amount_minor, ccy, { locale })}`).join(", ") : ""}`,
                minor: m.total_minor,
                color: m.color_hex,
              }))}
              ccy={ccy}
            />
          )}
        </Card>
      </section>
      <Inflation />
    </div>
  );
}

function Kpi({ label, minor, ccy }: { label: string; minor: number; ccy: string }) {
  return (
    <Card className="p-4">
      <p className="text-[13px] text-muted">{label}</p>
      <Money minor={minor} currency={ccy} size="lg" className="mt-1" />
    </Card>
  );
}

/** Compact axis ticks from minor units ("1.2K"), integer math only. */
function axisTick(minor: number, ccy: string, locale: string): string {
  return compactLabel(Math.round(minor / 10 ** minorExponent(ccy)), locale);
}

function ChartTooltip({ active, payload, label, ccy, locale }: { active?: boolean; payload?: { name?: string; value?: number; color?: string; dataKey?: string }[]; label?: string; ccy: string; locale: string }) {
  if (!active || !payload?.length) return null;
  return (
    <div className="rounded-xl border border-hairline bg-surface px-3 py-2 text-xs shadow-xl">
      <p className="mb-1 font-semibold">{label ? monthLabel(label, locale) : ""}</p>
      {payload.map((p) => (
        <p key={String(p.dataKey)} className="flex items-center gap-2">
          <span className="size-2 rounded-sm" style={{ backgroundColor: p.color }} />
          <span className="text-muted">{p.name}</span>
          <span className="num ml-auto pl-3 font-medium">{formatMinor(p.value ?? 0, ccy, { locale })}</span>
        </p>
      ))}
    </div>
  );
}

/** Monthly totals stacked as baseline + everything else, with the average as a reference line. */
function TrendChart({ months, from, to, avg, ccy }: { months: { month: string; total_minor: number; baseline_minor: number }[]; from: string; to: string; avg: number; ccy: string }) {
  const { locale } = useWorkspace();
  const byMonth = new Map(months.map((m) => [m.month, m]));
  const data = monthRange(from, to).map((m) => {
    const r = byMonth.get(m);
    const total = r?.total_minor ?? 0;
    const base = r?.baseline_minor ?? 0;
    return { month: m, baseline: base, other: total - base, total };
  });
  return (
    <section aria-label="Monthly trend">
      <SectionTitle>Baseline vs total</SectionTitle>
      <Card className="p-5">
        <div className="mb-4 flex flex-wrap gap-4 text-xs text-muted">
          <Legend color="var(--folio-text)" label="Baseline (fixed + essentials)" />
          <Legend color="var(--folio-text-tertiary)" label="Everything else" />
          <span className="inline-flex items-center gap-1.5">
            <span className="w-4 border-t-[1.5px] border-dashed border-muted" /> Average {formatMinor(avg, ccy, { locale })}
          </span>
        </div>
        <div className="h-64" role="img" aria-label="Monthly spending, baseline and other">
          <ResponsiveContainer width="100%" height="100%">
            <BarChart data={data} margin={{ top: 8, right: 8, bottom: 0, left: 0 }} barCategoryGap="30%">
              <CartesianGrid vertical={false} stroke="var(--folio-hairline)" />
              <XAxis dataKey="month" tickFormatter={(m: string) => monthShort(m, locale)} tickLine={false} axisLine={false} tick={{ fill: "var(--folio-text-tertiary)", fontSize: 12 }} />
              <YAxis tickFormatter={(v: number) => axisTick(v, ccy, locale)} tickLine={false} axisLine={false} width={44} tick={{ fill: "var(--folio-text-tertiary)", fontSize: 12 }} />
              <Tooltip cursor={{ fill: "var(--folio-surface)" }} content={<ChartTooltip ccy={ccy} locale={locale} />} />
              <Bar dataKey="baseline" name="Baseline" stackId="a" fill="var(--folio-text)" maxBarSize={24} isAnimationActive={false} />
              <Bar dataKey="other" name="Everything else" stackId="a" fill="var(--folio-text-tertiary)" radius={[4, 4, 0, 0]} maxBarSize={24} isAnimationActive={false} />
              <ReferenceLine y={avg} stroke="var(--folio-text-secondary)" strokeDasharray="6 4" strokeWidth={1.5} />
            </BarChart>
          </ResponsiveContainer>
        </div>
        <details className="mt-3 text-xs text-muted">
          <summary className="cursor-pointer">Show as table</summary>
          <table className="num mt-2 w-full">
            <thead>
              <tr className="text-faint">
                <th className="py-1 text-left font-medium">Month</th>
                <th className="text-right font-medium">Baseline</th>
                <th className="text-right font-medium">Total</th>
              </tr>
            </thead>
            <tbody>
              {data.map((r) => (
                <tr key={r.month} className="border-t border-hairline">
                  <td className="py-1">{monthLabel(r.month, locale)}</td>
                  <td className="text-right">{formatMinor(r.baseline, ccy, { locale })}</td>
                  <td className="text-right">{formatMinor(r.total, ccy, { locale })}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </details>
      </Card>
    </section>
  );
}

function Legend({ color, label }: { color: string; label: string }) {
  return (
    <span className="inline-flex items-center gap-1.5">
      <span className="size-2.5 rounded-sm" style={{ backgroundColor: color }} />
      {label}
    </span>
  );
}

/** Hierarchy drill-down: ranked bars for the current level; tap to go deeper. */
function DrillDown({ tree, ccy }: { tree: AnalyticsNode[]; ccy: string }) {
  const [path, setPath] = useState<AnalyticsNode[]>([]);
  // Re-resolve the path against fresh data (filters change the tree).
  const resolved = useMemo(() => {
    const out: AnalyticsNode[] = [];
    let level = tree;
    for (const p of path) {
      const n = level.find((x) => x.category_id === p.category_id);
      if (!n) break;
      out.push(n);
      level = n.children;
    }
    return out;
  }, [tree, path]);
  const current = resolved.at(-1);
  const nodes = (current ? current.children : tree).filter((n) => n.total_minor !== 0);
  const total = current ? current.total_minor : tree.reduce((s, n) => s + n.total_minor, 0);
  return (
    <section aria-label="Where it went">
      <SectionTitle>Where it went</SectionTitle>
      <Card className="p-5">
        <nav aria-label="Breadcrumb" className="mb-4 flex flex-wrap items-center gap-1 text-[13px]">
          <button type="button" className={clsx(resolved.length ? "text-muted hover:text-fg" : "font-semibold")} onClick={() => setPath([])}>
            All
          </button>
          {resolved.map((n, i) => (
            <span key={n.category_id} className="inline-flex items-center gap-1">
              <ChevronRight className="size-3.5 text-faint" />
              <button type="button" className={clsx(i === resolved.length - 1 ? "font-semibold" : "text-muted hover:text-fg")} onClick={() => setPath(resolved.slice(0, i + 1))}>
                {n.name}
              </button>
            </span>
          ))}
          <span className="ml-auto">
            <Money minor={total} currency={ccy} size="sm" className="font-semibold" />
          </span>
        </nav>
        {nodes.length === 0 ? (
          <EmptyState title="Nothing here in this period" />
        ) : (
          <BarList
            rows={[
              ...nodes.map((n) => ({ id: n.category_id, label: n.name, minor: n.total_minor, color: n.color, drill: n.children.some((c) => c.total_minor !== 0) ? () => setPath([...resolved, n]) : undefined })),
              ...(current && current.own_minor !== 0 ? [{ id: "own", label: `${current.name} (direct)`, minor: current.own_minor, color: current.color }] : []),
            ]}
            total={total}
            ccy={ccy}
          />
        )}
      </Card>
    </section>
  );
}

interface BarRow {
  id: string;
  label: string;
  sub?: string;
  minor: number;
  color: string;
  drill?: (() => void) | undefined;
}

/** Ranked horizontal bars that double as the table view (label, value, share). */
function BarList({ rows, ccy, total }: { rows: BarRow[]; ccy: string; total?: number }) {
  const { locale } = useWorkspace();
  const max = Math.max(1, ...rows.map((r) => Math.abs(r.minor)));
  const sum = total ?? rows.reduce((s, r) => s + r.minor, 0);
  const sorted = [...rows].sort((a, b) => b.minor - a.minor);
  return (
    <ul className="space-y-3">
      {sorted.map((r) => {
        const pct = sum ? Math.round((r.minor * 1000) / sum) / 10 : 0;
        const body = (
          <>
            <div className="flex items-baseline justify-between gap-3 text-sm">
              <span className="min-w-0 truncate font-medium">
                {r.label}
                {r.drill && <ChevronRight className="ml-0.5 inline size-3.5 text-faint" />}
              </span>
              <span className="flex shrink-0 items-baseline gap-2">
                <span className="num text-xs text-faint">{percentLabel(pct, locale)}</span>
                <Money minor={r.minor} currency={ccy} size="sm" className="font-medium" />
              </span>
            </div>
            {r.sub && <p className="truncate text-xs text-faint">{r.sub}</p>}
            <div className="mt-1.5 h-2 rounded-full bg-surface">
              <div className="h-2 rounded-full" style={{ width: `${Math.max(1.5, (Math.abs(r.minor) / max) * 100)}%`, backgroundColor: r.color }} />
            </div>
          </>
        );
        return (
          <li key={r.id}>
            {r.drill ? (
              <button type="button" onClick={r.drill} className="block w-full text-left" aria-label={`Drill into ${r.label}`}>
                {body}
              </button>
            ) : (
              body
            )}
          </li>
        );
      })}
    </ul>
  );
}

/** Unit-price inflation for one item name or category. */
function Inflation() {
  const { wid, workspace, locale } = useWorkspace();
  const { categoryById } = useLookups();
  const [mode, setMode] = useState<"item" | "category">("item");
  const [name, setName] = useState("");
  const [categoryId, setCategoryId] = useState<string | null>(null);
  const rawName = useDebounced(name.trim(), 400);
  const q = useItemInflation(wid, mode === "item" ? { rawName, months: 12 } : categoryId ? { categoryId, months: 12 } : {});
  const ccy = workspace.base_currency;
  const data = (q.data?.months ?? []).map((m) => ({ month: m.month, price: m.avg_unit_price_minor, spend: m.spend_minor, count: m.purchase_count, qty: m.quantity }));
  const priced = data.filter((d) => d.price !== null);
  const first = priced[0]?.price ?? null;
  const last = priced.at(-1)?.price ?? null;
  const change = first && last ? Math.round(((last - first) * 1000) / first) / 10 : null;
  return (
    <section aria-label="Item inflation">
      <SectionTitle>Price tracker</SectionTitle>
      <Card className="p-5">
        <div className="flex flex-wrap items-center gap-3">
          <Segmented
            label="Track by"
            size="sm"
            value={mode}
            onChange={setMode}
            options={[
              { value: "item", label: "Item" },
              { value: "category", label: "Category" },
            ]}
          />
          <div className="min-w-56 flex-1">
            {mode === "item" ? (
              <div className="relative">
                <Search className="pointer-events-none absolute top-3 left-3 size-4 text-faint" />
                <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="Item name as printed, e.g. Bio Milch" className="pl-9" aria-label="Item name" />
              </div>
            ) : (
              <CategoryPicker value={categoryId} onChange={setCategoryId} />
            )}
          </div>
        </div>
        {q.isLoading && <Skeleton className="mt-4 h-48" />}
        {q.error && <div className="mt-4"><ErrorNote error={errorMessage(q.error)} /></div>}
        {!q.data && !q.isLoading && <p className="mt-6 text-center text-sm text-muted">Pick an item or category to see its average unit price month by month.</p>}
        {q.data && priced.length === 0 && <EmptyState title="No purchases found" body="Nothing with that name in the last 12 months." />}
        {q.data && priced.length > 0 && (
          <>
            <div className="mt-5 flex flex-wrap items-end gap-6">
              <div>
                <p className="text-[13px] text-muted">Latest unit price {mode === "category" && categoryId ? `· ${categoryById.get(categoryId)?.name ?? ""}` : ""}</p>
                <Money minor={last ?? 0} currency={ccy} size="xl" />
              </div>
              {change !== null && priced.length > 1 && (
                <p className={clsx("num text-sm font-medium", change > 0 ? "text-negative" : change < 0 ? "text-positive" : "text-muted")}>
                  {percentLabel(change, locale, true)} since {monthLabel(priced[0]!.month, locale, "short")}
                </p>
              )}
            </div>
            <div className="mt-4 h-48" role="img" aria-label="Average unit price by month">
              <ResponsiveContainer width="100%" height="100%">
                <LineChart data={data} margin={{ top: 8, right: 12, bottom: 0, left: 0 }}>
                  <CartesianGrid vertical={false} stroke="var(--folio-hairline)" />
                  <XAxis dataKey="month" tickFormatter={(m: string) => monthShort(m, locale)} tickLine={false} axisLine={false} tick={{ fill: "var(--folio-text-tertiary)", fontSize: 12 }} />
                  <YAxis tickFormatter={(v: number) => formatMinor(v, ccy, { locale, symbol: "none" })} tickLine={false} axisLine={false} width={52} domain={["auto", "auto"]} tick={{ fill: "var(--folio-text-tertiary)", fontSize: 12 }} />
                  <Tooltip content={<ChartTooltip ccy={ccy} locale={locale} />} />
                  <Line dataKey="price" name="Avg unit price" stroke="var(--folio-positive)" strokeWidth={2} dot={{ r: 4, strokeWidth: 2, stroke: "var(--folio-card)", fill: "var(--folio-positive)" }} connectNulls isAnimationActive={false} />
                </LineChart>
              </ResponsiveContainer>
            </div>
            <p className="mt-2 text-xs text-faint">
              {data.reduce((s, d) => s + d.count, 0)} purchases · {formatMinor(data.reduce((s, d) => s + d.spend, 0), ccy, { locale })} spent · quantity{" "}
              {formatQuantity(data.reduce((s, d) => s + parseQuantity(d.qty), 0n))} units
            </p>
          </>
        )}
      </Card>
    </section>
  );
}
