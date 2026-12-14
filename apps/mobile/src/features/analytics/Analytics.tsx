import { compactLabel, errorMessage, monthLabel, monthShort, percentLabel } from "@folio/shared/features";
import { currentMonth, formatMinor, formatQuantity, minorExponent, monthRange, parseQuantity, shiftMonth } from "@folio/shared/math";
import { useAnalyticsModifiers, useAnalyticsOverview, useItemInflation } from "@folio/shared/query";
import type { AnalyticsNode } from "@folio/shared/schemas";
import { ChevronRight, Search } from "lucide-react-native";
import { useMemo, useState } from "react";
import { Pressable, Text, TextInput, View } from "react-native";
import Svg, { Circle, Line, Polyline, Rect, Text as SvgText } from "react-native-svg";

import { useDebounced } from "../../lib/useDebounced";
import { useTheme } from "../../lib/theme";
import { useWorkspace } from "../../lib/workspace";
import { CategoryPicker } from "../../domain/CategoryPicker";
import { UmbrellaFilter } from "../../domain/UmbrellaFilter";
import { Card, EmptyState, ErrorNote, PageHeader, SectionTitle, Skeleton } from "../../ui/core";
import { Segmented } from "../../ui/fields";
import { Money } from "../../ui/Money";
import { Screen } from "../../ui/Screen";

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
    <Screen>
      <PageHeader title="Insights" subtitle={`${monthLabel(from, locale, "short")} – ${monthLabel(to, locale, "short")}`} />
      <View className="mb-4">
        <Segmented label="Range" value={range} onChange={setRange} options={[{ value: "3", label: "3M" }, { value: "6", label: "6M" }, { value: "12", label: "12M" }]} />
      </View>
      <View className="mb-4">
        <UmbrellaFilter selected={umbrellas} onChange={setUmbrellas} />
      </View>
      {overview.error ? <ErrorNote error={errorMessage(overview.error)} onRetry={() => void overview.refetch()} /> : null}
      {overview.isLoading ? <Skeleton className="h-80" /> : null}
      {d ? (
        <>
          <View className="flex-row flex-wrap gap-3">
            <Kpi label="Total spent" minor={d.total_minor} ccy={ccy} />
            <Kpi label="Per month" minor={d.total_average_minor} ccy={ccy} />
            <Kpi label="Baseline total" minor={d.baseline_minor} ccy={ccy} />
            <Kpi label="Baseline per month" minor={d.baseline_average_minor} ccy={ccy} />
          </View>
          <Trend months={d.months} from={from} to={to} avg={d.total_average_minor} ccy={ccy} />
          <DrillDown tree={d.tree} ccy={ccy} />
        </>
      ) : null}
      <View className="mt-8" accessibilityLabel="Modifiers">
        <SectionTitle>Modifiers</SectionTitle>
        <Card className="p-4">
          {modifiers.isLoading ? <Skeleton className="h-24" /> : null}
          {modifiers.error ? <ErrorNote error={errorMessage(modifiers.error)} /> : null}
          {modifiers.data && modifiers.data.modifiers.length === 0 ? <EmptyState title="No modifiers used yet" body="Tag items as Healthy, Lazy or Treat to see where those habits add up." /> : null}
          {modifiers.data && modifiers.data.modifiers.length > 0 ? (
            <BarList ccy={ccy} rows={modifiers.data.modifiers.map((m) => ({ id: m.modifier_id, label: m.name, sub: `${m.short_code} · ${m.line_count} line${m.line_count === 1 ? "" : "s"}${m.by_umbrella.length ? " · " + m.by_umbrella.map((u) => `${u.name} ${formatMinor(u.amount_minor, ccy, { locale })}`).join(", ") : ""}`, minor: m.total_minor, color: m.color_hex }))} />
          ) : null}
        </Card>
      </View>
      <Inflation />
    </Screen>
  );
}

function Kpi({ label, minor, ccy }: { label: string; minor: number; ccy: string }) {
  return (
    <Card className="p-4" style={{ width: "48%" }}>
      <Text className="text-[12px] text-muted" numberOfLines={1}>{label}</Text>
      <Money minor={minor} currency={ccy} size="lg" />
    </Card>
  );
}

/** Monthly totals stacked as baseline + everything else, one axis, dashed average line. */
function Trend({ months, from, to, avg, ccy }: { months: { month: string; total_minor: number; baseline_minor: number }[]; from: string; to: string; avg: number; ccy: string }) {
  const { colors } = useTheme();
  const { locale } = useWorkspace();
  const [table, setTable] = useState(false);
  const [sel, setSel] = useState<string | null>(null);
  const byMonth = new Map(months.map((m) => [m.month, m]));
  const data = monthRange(from, to).map((m) => ({ month: m, total: byMonth.get(m)?.total_minor ?? 0, baseline: byMonth.get(m)?.baseline_minor ?? 0 }));
  const unit = 10 ** minorExponent(ccy);
  // Round the scale up to a "nice" value (1, 2, 2.5, 5 × 10^n major units) for readable ticks.
  const max = niceCeil(Math.max(1, ...data.map((x) => x.total), avg) / unit) * unit;
  const W = 320, H = 180, padL = 40, padB = 22, plotH = H - padB - 8;
  const slot = (W - padL) / data.length;
  const bw = Math.min(24, slot * 0.6);
  const y = (v: number) => 8 + plotH - (Math.max(0, v) / max) * plotH;
  const ticks = [0, max / 2, max];
  const selected = data.find((x) => x.month === sel);
  return (
    <View className="mt-8">
      <SectionTitle action={<Pressable accessibilityRole="button" accessibilityLabel={table ? "Show chart" : "Show as table"} onPress={() => setTable(!table)}><Text className="text-[13px] text-muted">{table ? "Chart" : "Table"}</Text></Pressable>}>Baseline vs total</SectionTitle>
      <Card className="p-4">
        <View className="mb-3 flex-row flex-wrap gap-x-4 gap-y-1">
          <Legend color={colors.textPrimary} label="Baseline" />
          <Legend color={colors.textTertiary} label="Everything else" />
          <Text className="text-[12px] text-muted">- - Average {formatMinor(avg, ccy, { locale })}</Text>
        </View>
        {table ? (
          data.map((r) => (
            <View key={r.month} className="flex-row line-t py-1.5">
              <Text className="flex-1 text-[13px] text-fg">{monthLabel(r.month, locale)}</Text>
              <Text className="w-28 text-right text-[13px] text-muted" style={{ fontVariant: ["tabular-nums"] }}>{formatMinor(r.baseline, ccy, { locale })}</Text>
              <Text className="w-28 text-right text-[13px] text-fg" style={{ fontVariant: ["tabular-nums"] }}>{formatMinor(r.total, ccy, { locale })}</Text>
            </View>
          ))
        ) : (
          <>
            <Svg width="100%" height={H} viewBox={`0 0 ${W} ${H}`} accessibilityLabel="Monthly spending, baseline and other">
              {ticks.map((t, i) => (
                <Line key={i} x1={padL} x2={W} y1={y(t)} y2={y(t)} stroke={colors.hairline} strokeWidth={1} />
              ))}
              {ticks.map((t, i) => (
                <SvgText key={`l${i}`} x={padL - 6} y={y(t) + 4} fontSize={10} fill={colors.textTertiary} textAnchor="end">
                  {compactLabel(Math.round(t / unit), locale)}
                </SvgText>
              ))}
              {data.map((r, i) => {
                const x = padL + i * slot + (slot - bw) / 2;
                const other = Math.max(0, r.total - r.baseline);
                return <SvgGroupBar key={r.month} x={x} bw={bw} yBase={y(r.baseline)} yTop={y(r.total)} yZero={y(0)} hasOther={other > 0} colors={colors} selected={sel === r.month} onPress={() => setSel(sel === r.month ? null : r.month)} />;
              })}
              <Line x1={padL} x2={W} y1={y(avg)} y2={y(avg)} stroke={colors.textSecondary} strokeWidth={1.5} strokeDasharray="6 4" />
              {data.map((r, i) => (
                <SvgText key={`m${r.month}`} x={padL + i * slot + slot / 2} y={H - 6} fontSize={10} fill={colors.textTertiary} textAnchor="middle">
                  {monthShort(r.month, locale)}
                </SvgText>
              ))}
            </Svg>
            <Text className="mt-2 text-[12px] text-muted">
              {selected ? `${monthLabel(selected.month, locale)}: ${formatMinor(selected.total, ccy, { locale })} total · ${formatMinor(selected.baseline, ccy, { locale })} baseline` : "Tap a bar for its figures."}
            </Text>
          </>
        )}
      </Card>
    </View>
  );
}

function niceCeil(v: number): number {
  const p = 10 ** Math.floor(Math.log10(v));
  for (const m of [1, 2, 2.5, 5, 10]) if (m * p >= v) return m * p;
  return 10 * p;
}

function SvgGroupBar({ x, bw, yBase, yTop, yZero, hasOther, colors, selected, onPress }: { x: number; bw: number; yBase: number; yTop: number; yZero: number; hasOther: boolean; colors: { textPrimary: string; textTertiary: string; card: string }; selected: boolean; onPress: () => void }) {
  return (
    <>
      <Rect x={x} y={yBase} width={bw} height={Math.max(0, yZero - yBase)} fill={colors.textPrimary} opacity={selected ? 1 : 0.92} onPress={onPress} />
      {hasOther ? <Rect x={x} y={yTop} width={bw} height={Math.max(0, yBase - yTop - 2)} rx={4} fill={colors.textTertiary} onPress={onPress} /> : null}
    </>
  );
}

function Legend({ color, label }: { color: string; label: string }) {
  return (
    <View className="flex-row items-center">
      <View className="mr-1.5 h-2.5 w-2.5 rounded-sm" style={{ backgroundColor: color }} />
      <Text className="text-[12px] text-muted">{label}</Text>
    </View>
  );
}

function DrillDown({ tree, ccy }: { tree: AnalyticsNode[]; ccy: string }) {
  const { colors } = useTheme();
  const [path, setPath] = useState<AnalyticsNode[]>([]);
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
    <View className="mt-8" accessibilityLabel="Where it went">
      <SectionTitle>Where it went</SectionTitle>
      <Card className="p-4">
        <View accessibilityLabel="Breadcrumb" className="mb-4 flex-row flex-wrap items-center">
          <Pressable accessibilityRole="button" accessibilityLabel="All" onPress={() => setPath([])}>
            <Text className={resolved.length ? "text-[13px] text-muted" : "text-[13px] font-semibold text-fg"}>All</Text>
          </Pressable>
          {resolved.map((n, i) => (
            <View key={n.category_id} className="flex-row items-center">
              <ChevronRight size={13} color={colors.textTertiary} />
              <Pressable accessibilityRole="button" accessibilityLabel={n.name} onPress={() => setPath(resolved.slice(0, i + 1))}>
                <Text className={i === resolved.length - 1 ? "text-[13px] font-semibold text-fg" : "text-[13px] text-muted"}>{n.name}</Text>
              </Pressable>
            </View>
          ))}
          <View className="ml-auto">
            <Money minor={total} currency={ccy} size="sm" />
          </View>
        </View>
        {nodes.length === 0 ? (
          <EmptyState title="Nothing here in this period" />
        ) : (
          <BarList
            ccy={ccy}
            total={total}
            rows={[
              ...nodes.map((n) => ({ id: n.category_id, label: n.name, minor: n.total_minor, color: n.color, drill: n.children.some((c) => c.total_minor !== 0) ? () => setPath([...resolved, n]) : undefined })),
              ...(current && current.own_minor !== 0 ? [{ id: "own", label: `${current.name} (direct)`, minor: current.own_minor, color: current.color }] : []),
            ]}
          />
        )}
      </Card>
    </View>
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

/** Ranked bars that double as the table view (label, value, share). */
function BarList({ rows, ccy, total }: { rows: BarRow[]; ccy: string; total?: number }) {
  const { colors } = useTheme();
  const { locale } = useWorkspace();
  const max = Math.max(1, ...rows.map((r) => Math.abs(r.minor)));
  const sum = total ?? rows.reduce((s, r) => s + r.minor, 0);
  return (
    <View className="gap-3.5">
      {[...rows].sort((a, b) => b.minor - a.minor).map((r) => {
        const pct = sum ? Math.round((r.minor * 1000) / sum) / 10 : 0;
        return (
          <Pressable key={r.id} accessibilityRole={r.drill ? "button" : undefined} accessibilityLabel={r.drill ? `Drill into ${r.label}` : r.label} disabled={!r.drill} onPress={r.drill}>
            <View className="flex-row items-baseline">
              <Text className="flex-1 text-[14px] font-medium text-fg" numberOfLines={1}>
                {r.label}
              </Text>
              {r.drill ? <ChevronRight size={13} color={colors.textTertiary} /> : null}
              <Text className="ml-2 mr-2 text-[11px] text-faint" style={{ fontVariant: ["tabular-nums"] }}>{percentLabel(pct, locale)}</Text>
              <Money minor={r.minor} currency={ccy} size="sm" />
            </View>
            {r.sub ? <Text className="text-[11px] text-faint" numberOfLines={1}>{r.sub}</Text> : null}
            <View className="mt-1.5 h-2 rounded-full bg-surface">
              <View className="h-2 rounded-full" style={{ width: `${Math.max(1.5, (Math.abs(r.minor) / max) * 100)}%`, backgroundColor: r.color }} />
            </View>
          </Pressable>
        );
      })}
    </View>
  );
}

function Inflation() {
  const { wid, workspace, locale } = useWorkspace();
  const { colors } = useTheme();
  const [mode, setMode] = useState<"item" | "category">("item");
  const [name, setName] = useState("");
  const [categoryId, setCategoryId] = useState<string | null>(null);
  const rawName = useDebounced(name.trim(), 400);
  const q = useItemInflation(wid, mode === "item" ? { rawName, months: 12 } : categoryId ? { categoryId, months: 12 } : {});
  const ccy = workspace.base_currency;
  const data = (q.data?.months ?? []).map((m) => ({ month: m.month, price: m.avg_unit_price_minor, spend: m.spend_minor, count: m.purchase_count, qty: m.quantity }));
  const priced = data.filter((x) => x.price !== null) as { month: string; price: number }[];
  const first = priced[0]?.price ?? null;
  const last = priced.at(-1)?.price ?? null;
  const change = first && last ? Math.round(((last - first) * 1000) / first) / 10 : null;
  const W = 320, H = 140;
  const lo = Math.min(...priced.map((p) => p.price)), hi = Math.max(...priced.map((p) => p.price));
  const px = (i: number) => 12 + (i * (W - 24)) / Math.max(1, data.length - 1);
  const py = (v: number) => (hi === lo ? H / 2 : 12 + (1 - (v - lo) / (hi - lo)) * (H - 24));
  const points = data.map((d, i) => (d.price !== null ? `${px(i)},${py(d.price)}` : null)).filter(Boolean).join(" ");
  return (
    <View className="mt-8" accessibilityLabel="Item inflation">
      <SectionTitle>Price tracker</SectionTitle>
      <Card className="gap-3 p-4">
        <Segmented small label="Track by" value={mode} onChange={setMode} options={[{ value: "item", label: "Item" }, { value: "category", label: "Category" }]} />
        {mode === "item" ? (
          <View className="flex-row items-center rounded-xl border border-hairline bg-surface px-3">
            <Search size={16} color={colors.textTertiary} />
            <TextInput value={name} onChangeText={setName} placeholder="Item as printed, e.g. Bio Milch" placeholderTextColor={colors.textTertiary} accessibilityLabel="Item name" className="h-11 flex-1 pl-2 text-[15px] text-fg" />
          </View>
        ) : (
          <CategoryPicker value={categoryId} onChange={setCategoryId} />
        )}
        {q.isLoading ? <Skeleton className="h-36" /> : null}
        {q.error ? <ErrorNote error={errorMessage(q.error)} /> : null}
        {!q.data && !q.isLoading ? <Text className="py-4 text-center text-[13px] text-muted">Pick an item or category to see its average unit price month by month.</Text> : null}
        {q.data && priced.length === 0 ? <EmptyState title="No purchases found" body="Nothing with that name in the last 12 months." /> : null}
        {q.data && priced.length > 0 ? (
          <>
            <View className="flex-row items-end justify-between">
              <View>
                <Text className="text-[12px] text-muted">Latest unit price</Text>
                <Money minor={last ?? 0} currency={ccy} size="xl" />
              </View>
              {change !== null && priced.length > 1 ? <Text style={{ color: change > 0 ? colors.negative : change < 0 ? colors.positive : colors.textSecondary, fontVariant: ["tabular-nums"] }}>{percentLabel(change, locale, true)} since {monthLabel(priced[0]!.month, locale, "short")}</Text> : null}
            </View>
            <Svg width="100%" height={H} viewBox={`0 0 ${W} ${H}`} accessibilityLabel="Average unit price by month">
              <Polyline points={points} fill="none" stroke={colors.positive} strokeWidth={2} strokeLinejoin="round" strokeLinecap="round" />
              {data.map((d, i) => (d.price !== null ? <Circle key={d.month} cx={px(i)} cy={py(d.price)} r={4} fill={colors.positive} stroke={colors.card} strokeWidth={2} /> : null))}
            </Svg>
            <Text className="text-[12px] text-faint">
              {data.reduce((s, d) => s + d.count, 0)} purchases · {formatMinor(data.reduce((s, d) => s + d.spend, 0), ccy, { locale })} spent · {formatQuantity(data.reduce((s, d) => s + parseQuantity(d.qty), 0n))} units
            </Text>
          </>
        ) : null}
      </Card>
    </View>
  );
}
