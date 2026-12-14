import { allNodeIds, dateLabel, defaultExpanded, errorMessage, flattenLedger, toggleExpanded, type LedgerRow } from "@folio/shared/features";
import { currentMonth, formatMinor, isValidMonth } from "@folio/shared/math";
import { useBill, useLedger, useReconcileBill } from "@folio/shared/query";
import type { Accumulator, LedgerEntry } from "@folio/shared/schemas";
import { tint } from "@folio/shared/tokens";
import clsx from "clsx";
import { useLocalSearchParams, useRouter } from "expo-router";
import { Check, ChevronRight, ChevronsDownUp, ChevronsUpDown, ScrollText } from "lucide-react-native";
import { useMemo, useState } from "react";
import { Pressable, ScrollView, Text, View } from "react-native";

import { haptic } from "../../lib/haptics";
import { useTheme } from "../../lib/theme";
import { useLookups, useWorkspace } from "../../lib/workspace";
import { AttachmentThumb, Lightbox } from "../../domain/Lightbox";
import { ModifierTags } from "../../domain/Modifiers";
import { UmbrellaFilter } from "../../domain/UmbrellaFilter";
import { MonthSwitcher } from "../../ui/bits";
import { Button, Card, EmptyState, ErrorNote, PageHeader, SectionTitle, Skeleton, Spinner, Tag } from "../../ui/core";
import { Money } from "../../ui/Money";
import { Screen } from "../../ui/Screen";
import { SwipeRow } from "../../ui/SwipeRow";
import { useToast } from "../../ui/Toast";

const INDENT = 14;

export default function Ledger() {
  const { wid, workspace, locale } = useWorkspace();
  const { colors } = useTheme();
  const params = useLocalSearchParams<{ month?: string }>();
  const [month, setMonth] = useState(params.month && isValidMonth(params.month) ? params.month : currentMonth());
  const [umbrellas, setUmbrellas] = useState<string[]>([]);
  const ledger = useLedger(wid, month, umbrellas);
  const [expanded, setExpanded] = useState<Set<string> | null>(null);
  const [openBills, setOpenBills] = useState<Set<string>>(new Set());
  const d = ledger.data;
  const ccy = workspace.base_currency;
  const exp = useMemo(() => expanded ?? (d ? defaultExpanded(d.umbrellas) : new Set<string>()), [expanded, d]);
  const rows = useMemo(() => (d ? flattenLedger(d.umbrellas, exp, 5) : []), [d, exp]);

  return (
    <Screen>
      <PageHeader title="Ledger" subtitle="Every euro of the month, rolled up." />
      <View className="mb-4 flex-row">
        <MonthSwitcher
          month={month}
          onChange={(m) => {
            setMonth(m);
            setOpenBills(new Set());
          }}
          locale={locale}
        />
      </View>
      <View className="mb-4">
        <UmbrellaFilter selected={umbrellas} onChange={setUmbrellas} />
      </View>
      {ledger.error ? <ErrorNote error={errorMessage(ledger.error)} onRetry={() => void ledger.refetch()} /> : null}
      {ledger.isLoading ? <Skeleton className="h-96" /> : null}
      {d ? (
        <>
          <Card className="p-4">
            <Text className="text-[13px] text-muted">Total</Text>
            <Money minor={d.totals.total_minor} currency={ccy} size="xl" testID="ledger-total" />
          </Card>
          <View className="mt-3 flex-row gap-3">
            <Card className="flex-1 p-4">
              <Text className="text-[13px] text-muted">Baseline</Text>
              <Money minor={d.totals.baseline_minor} currency={ccy} size="lg" />
            </Card>
            <Card className="flex-1 p-4">
              <Text className="text-[13px] text-muted">Reconciled</Text>
              <Text className="text-[20px] font-semibold text-fg" style={{ fontVariant: ["tabular-nums"] }}>
                {d.totals.reconciled_count}
                <Text className="text-[15px] text-faint">/{d.totals.bill_count}</Text>
              </Text>
            </Card>
          </View>

          {d.accumulators.length > 0 ? (
            <View className="mt-6" accessibilityLabel="Accumulators">
              <SectionTitle>Accumulators</SectionTitle>
              <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={{ gap: 12 }}>
                {d.accumulators.map((a) => (
                  <AccumulatorCard key={`${a.normalized_merchant}-${a.category_id}`} acc={a} ccy={ccy} />
                ))}
              </ScrollView>
            </View>
          ) : null}

          <View className="mt-6">
            <SectionTitle
              action={
                rows.length > 0 ? (
                  <View className="flex-row">
                    <Button size="sm" variant="ghost" title="Expand all" icon={<ChevronsUpDown size={14} color={colors.textSecondary} />} onPress={() => setExpanded(allNodeIds(d.umbrellas))} />
                    <Button size="sm" variant="ghost" title="Collapse" icon={<ChevronsDownUp size={14} color={colors.textSecondary} />} onPress={() => setExpanded(new Set())} />
                  </View>
                ) : undefined
              }
            >
              Sheet
            </SectionTitle>
            <Card className="overflow-hidden">
              {rows.length === 0 ? (
                <EmptyState icon={<ScrollText size={20} color={colors.textSecondary} />} title="Nothing booked this month" body="Bills you add show up here, rolled up by umbrella and category." />
              ) : (
                rows.map((r, i) => (
                  <View key={r.id} className={i > 0 ? "line-t" : ""}>
                    {r.kind === "node" ? (
                      <NodeRow row={r} ccy={ccy} onToggle={() => setExpanded(toggleExpanded(exp, r.node.category_id))} />
                    ) : (
                      <EntryRow row={r} ccy={ccy} open={openBills.has(r.entry.bill_id)} onToggle={() => setOpenBills(toggleExpanded(openBills, r.entry.bill_id))} />
                    )}
                  </View>
                ))
              )}
              {rows.length > 0 ? (
                <View className="flex-row items-center justify-between line-t bg-surface/40 px-4 py-3">
                  <Text className="text-[15px] font-semibold text-fg">Month total</Text>
                  <Money minor={d.totals.total_minor} currency={ccy} size="lg" />
                </View>
              ) : null}
            </Card>
            {d.totals.discounts_saved_minor > 0 ? (
              <Card className="mt-3 flex-row items-center justify-between p-4">
                <Text className="text-[14px] text-muted">Discounts saved</Text>
                <Money minor={d.totals.discounts_saved_minor} currency={ccy} tone="positive" size="lg" />
              </Card>
            ) : null}
            {d.pending_recurring.length > 0 ? (
              <Text className="mt-3 text-[13px] text-warning">
                {d.pending_recurring.length} recurring bill{d.pending_recurring.length === 1 ? " is" : "s are"} waiting for confirmation on Home and not counted yet.
              </Text>
            ) : null}
            <Text className="mt-3 text-[12px] text-faint">Tip: swipe a line to the right to mark it reconciled.</Text>
          </View>
        </>
      ) : null}
    </Screen>
  );
}

function NodeRow({ row, ccy, onToggle }: { row: Extract<LedgerRow, { kind: "node" }>; ccy: string; onToggle: () => void }) {
  const { colors } = useTheme();
  const n = row.node;
  const root = row.depth === 0;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={`${row.expanded ? "Collapse" : "Expand"} ${n.name}`}
      accessibilityState={{ expanded: row.hasChildren ? row.expanded : undefined }}
      disabled={!row.hasChildren}
      onPress={() => (haptic.tap(), onToggle())}
      className={clsx("min-h-[48px] flex-row items-center pr-4", root && "bg-surface/30")}
      style={{ paddingLeft: 10 + row.indent * INDENT }}
    >
      {root ? <View className="absolute bottom-0 left-0 top-0 w-[3px]" style={{ backgroundColor: n.color }} /> : null}
      <View style={{ transform: [{ rotate: row.expanded ? "90deg" : "0deg" }], opacity: row.hasChildren ? 1 : 0 }}>
        <ChevronRight size={16} color={colors.textTertiary} />
      </View>
      {!root ? <View className="ml-1 h-2 w-2 rounded-full" style={{ backgroundColor: tint(row.rootColor, 0.7) }} /> : null}
      <Text className={clsx("ml-1.5 flex-1 text-[15px] text-fg", root ? "font-semibold" : "font-medium")} numberOfLines={1}>
        {n.name}
      </Text>
      {root && n.include_in_baseline ? (
        <View className="mr-2">
          <Tag label="Baseline" />
        </View>
      ) : null}
      <Money minor={n.total_minor} currency={ccy} size={root ? "md" : "sm"} />
    </Pressable>
  );
}

function EntryRow({ row, ccy, open, onToggle }: { row: Extract<LedgerRow, { kind: "entry" }>; ccy: string; open: boolean; onToggle: () => void }) {
  const { wid, locale } = useWorkspace();
  const { colors } = useTheme();
  const router = useRouter();
  const reconcile = useReconcileBill(wid);
  const toast = useToast();
  const e = row.entry;
  const isOverview = e.kind === "overview";
  const toggleReconciled = () => {
    haptic.success();
    reconcile.mutate({ id: e.bill_id, reconciled: !e.is_reconciled }, { onError: (err) => toast.show(errorMessage(err), { tone: "error" }) });
  };
  return (
    <>
      <SwipeRow direction="right" onSwipe={toggleReconciled} label={e.is_reconciled ? "Unreconcile" : "Reconcile"} color={colors.positive} icon={<Check size={18} color="#000" />}>
        <View className="min-h-[52px] flex-row items-center bg-card pr-3" style={{ paddingLeft: 10 + row.indent * INDENT }}>
          {isOverview ? (
            <Pressable accessibilityRole="button" accessibilityLabel={`${open ? "Hide" : "Show"} items of ${e.label}`} onPress={onToggle} hitSlop={10} style={{ transform: [{ rotate: open ? "90deg" : "0deg" }] }}>
              <ChevronRight size={16} color={colors.textTertiary} />
            </Pressable>
          ) : (
            <View style={{ width: 16 }} />
          )}
          <Pressable accessibilityRole="link" accessibilityLabel={e.label} onPress={() => router.push(`/w/${wid}/bills/${e.bill_id}`)} className="ml-1.5 flex-1 py-2 pr-2">
            <Text className="text-[14px] text-fg" numberOfLines={1}>
              {e.label}
            </Text>
            <Text className="text-[12px] text-faint" numberOfLines={1}>
              {dateLabel(e.transaction_date, locale)}
              {e.kind !== "bill" && e.merchant_name !== e.label ? ` · ${e.merchant_name}` : ""}
              {isOverview ? ` · ${e.item_count} items` : ""}
              {e.note ? ` · ${e.note}` : ""}
            </Text>
          </Pressable>
          <Money minor={e.amount_minor} currency={ccy} size="sm" />
          <Pressable
            accessibilityRole="checkbox"
            accessibilityLabel={`Reconciled: ${e.label}`}
            accessibilityState={{ checked: e.is_reconciled }}
            onPress={toggleReconciled}
            hitSlop={8}
            className="ml-3 h-6 w-6 items-center justify-center rounded-full border"
            style={e.is_reconciled ? { backgroundColor: colors.positive, borderColor: colors.positive } : { borderColor: colors.hairline }}
          >
            {e.is_reconciled ? <Check size={13} color="#000" strokeWidth={3} /> : null}
          </Pressable>
        </View>
      </SwipeRow>
      {isOverview && open ? <OverviewItems billId={e.bill_id} indent={10 + (row.indent + 1) * INDENT} /> : null}
    </>
  );
}

function OverviewItems({ billId, indent }: { billId: string; indent: number }) {
  const { wid, locale } = useWorkspace();
  const { categoryById } = useLookups();
  const bill = useBill(wid, billId);
  const [lightbox, setLightbox] = useState<number | null>(null);
  if (bill.isLoading)
    return (
      <View className="py-3" style={{ paddingLeft: indent }}>
        <Spinner />
      </View>
    );
  if (!bill.data) return null;
  const b = bill.data;
  return (
    <View accessibilityLabel="Bill items" className="bg-surface/30 py-2 pr-4" style={{ paddingLeft: indent }}>
      {b.items.map((it) => {
        const c = categoryById.get(it.category_id);
        return (
          <View key={it.id} className="flex-row items-center py-1">
            <View className="mr-2 h-1.5 w-1.5 rounded-full" style={{ backgroundColor: c?.effective_color }} />
            <Text className="flex-1 text-[13px] text-fg" numberOfLines={1}>
              {it.display_name || it.raw_name}
              <Text className="text-faint"> · {c?.name}</Text>
            </Text>
            <ModifierTags ids={it.modifier_ids} />
            {it.discount_amount_minor > 0 ? (
              <View className="ml-1">
                <Tag label={`−${formatMinor(it.discount_amount_minor, b.currency_code, { locale, symbol: "none" })}`} color="#10B981" />
              </View>
            ) : null}
            <View className="ml-2">
              <Money minor={it.effective_base_amount_minor} currency={b.base_currency} size="xs" tone="muted" />
            </View>
          </View>
        );
      })}
      {b.attachments.length > 0 ? (
        <View className="mt-2 flex-row gap-2">
          {b.attachments.map((a, i) => (
            <AttachmentThumb key={a.id} attachment={a} size={52} onOpen={() => setLightbox(i)} />
          ))}
        </View>
      ) : null}
      <Lightbox attachments={b.attachments} index={lightbox} onClose={() => setLightbox(null)} />
    </View>
  );
}

function AccumulatorCard({ acc, ccy }: { acc: Accumulator; ccy: string }) {
  const { locale } = useWorkspace();
  const { categoryById } = useLookups();
  return (
    <Card className="w-56 p-4">
      <View className="flex-row items-center justify-between">
        <View className="flex-1">
          <Text className="text-[15px] font-medium text-fg" numberOfLines={1}>
            {acc.merchant_name}
          </Text>
          <Text className="text-[12px] text-faint" numberOfLines={1}>
            {categoryById.get(acc.category_id)?.name ?? "—"}
          </Text>
        </View>
        <View className="rounded-full bg-surface px-2 py-0.5">
          <Text className="text-[12px] font-semibold text-fg">×{acc.count}</Text>
        </View>
      </View>
      <View className="mt-3">
        <Money minor={acc.total_minor} currency={ccy} size="lg" />
      </View>
      <View className="mt-2 flex-row flex-wrap gap-1">
        {acc.entries.slice(0, 6).map((e: LedgerEntry, i) => (
          <View key={`${e.bill_id}-${i}`} className="rounded-md bg-surface px-1.5 py-0.5">
            <Text className="text-[11px] text-muted">{dateLabel(e.transaction_date, locale)}</Text>
          </View>
        ))}
      </View>
    </Card>
  );
}
