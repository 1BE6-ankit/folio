import { errorMessage, quickAccumulators, quickBillInput, dateLabel, monthLabel } from "@folio/shared/features";
import { currentMonth, formatMinor, formatMinorForInput, parseUserAmount, todayLocal } from "@folio/shared/math";
import { useBills, useConfirmRecurring, useCreateBill, useDeleteBill, useLedger, usePendingRecurring, useSeedStarter } from "@folio/shared/query";
import type { Bill } from "@folio/shared/schemas";
import { useRouter } from "expo-router";
import { Camera, Check, FileUp, Keyboard, Plus, Receipt, Repeat, Settings as Cog, Sparkles } from "lucide-react-native";
import { useState } from "react";
import { Pressable, ScrollView, Text, View } from "react-native";

import { haptic } from "../../lib/haptics";
import { useTheme } from "../../lib/theme";
import { useLookups, useWorkspace } from "../../lib/workspace";
import { BillRow } from "../../domain/BillRow";
import { UmbrellaFilter } from "../../domain/UmbrellaFilter";
import { Delta, MonthSwitcher } from "../../ui/bits";
import { Button, Card, EmptyState, ErrorNote, IconButton, SectionTitle, Skeleton } from "../../ui/core";
import { AmountInput, Field } from "../../ui/fields";
import { Money } from "../../ui/Money";
import { Screen } from "../../ui/Screen";
import { Sheet } from "../../ui/Sheet";
import { SwipeRow } from "../../ui/SwipeRow";
import { useToast } from "../../ui/Toast";
import { pickDocuments, pickFromLibrary } from "../capture/pickers";

export default function Dashboard() {
  const { wid, workspace, user, locale } = useWorkspace();
  const { categories, isLoading: lookupsLoading } = useLookups();
  const { colors } = useTheme();
  const router = useRouter();
  const [month, setMonth] = useState(currentMonth);
  const [umbrellas, setUmbrellas] = useState<string[]>([]);
  const ledger = useLedger(wid, month, umbrellas);
  const bills = useBills(wid, { limit: 10 });
  const recent = (bills.data?.bills ?? []).filter((b) => b.status !== "pending_recurring").slice(0, 8);
  const ccy = workspace.base_currency;
  const first = (user.display_name ?? "").split(" ")[0];
  const d = ledger.data;

  return (
    <Screen>
      <View className="mb-5 flex-row items-center justify-between">
        <View>
          <Text className="text-[14px] text-muted">
            {greeting()}
            {first ? `, ${first}` : ""}
          </Text>
          <Text accessibilityRole="header" className="text-[28px] font-semibold tracking-tight text-fg">
            Pulse
          </Text>
        </View>
        <IconButton label="Settings" onPress={() => router.push(`/w/${wid}/settings`)} icon={<Cog size={20} color={colors.textSecondary} />} className="bg-surface" />
      </View>
      <View className="mb-4 flex-row">
        <MonthSwitcher month={month} onChange={setMonth} locale={locale} />
      </View>
      {!lookupsLoading && categories.length === 0 ? <StarterCard /> : null}
      <View className="mb-4">
        <UmbrellaFilter selected={umbrellas} onChange={setUmbrellas} />
      </View>
      {ledger.error ? (
        <ErrorNote error={errorMessage(ledger.error)} onRetry={() => void ledger.refetch()} />
      ) : (
        <>
          <Card className="p-5">
            <Text className="text-[13px] font-medium text-muted">Total spent · {monthLabel(month, locale)}</Text>
            <View className="mt-2">{d ? <Money minor={d.totals.total_minor} currency={ccy} size="hero" testID="total" /> : <Skeleton className="h-12 w-48" />}</View>
            <View className="mt-3 min-h-5">{d ? <Delta deltaMinor={d.delta.total_minor} previousMinor={d.previous.total_minor} currency={ccy} /> : null}</View>
          </Card>
          <Card className="mt-3 p-5">
            <Text className="text-[13px] font-medium text-muted">Baseline · fixed + essentials</Text>
            <View className="mt-2">{d ? <Money minor={d.totals.baseline_minor} currency={ccy} size="xl" /> : <Skeleton className="h-9 w-40" />}</View>
            <View className="mt-2 min-h-5">{d ? <Delta deltaMinor={d.delta.baseline_minor} previousMinor={d.previous.baseline_minor} currency={ccy} /> : null}</View>
            {d ? (
              <View className="mt-4 flex-row line-t pt-4">
                <Stat label="Bills" value={String(d.totals.bill_count)} />
                <Stat label="Reconciled" value={`${d.totals.reconciled_count}/${d.totals.bill_count}`} />
                <View className="flex-1">
                  <Text className="text-[13px] text-faint">Saved</Text>
                  <Money minor={d.totals.discounts_saved_minor} currency={ccy} size="sm" tone="positive" />
                </View>
              </View>
            ) : null}
          </Card>
        </>
      )}

      <PendingStrip month={month} />
      <QuickCapture month={month} />

      <View className="mt-8">
        <SectionTitle
          action={
            <Pressable accessibilityRole="link" accessibilityLabel="Open ledger" onPress={() => router.push(`/w/${wid}/ledger`)}>
              <Text className="text-[13px] font-medium text-muted">Open ledger →</Text>
            </Pressable>
          }
        >
          Recent bills
        </SectionTitle>
        <Card className="overflow-hidden">
          {bills.isLoading ? <Skeleton className="m-4 h-10" /> : null}
          {bills.error ? (
            <View className="p-4">
              <ErrorNote error={errorMessage(bills.error)} onRetry={() => void bills.refetch()} />
            </View>
          ) : null}
          {bills.data && recent.length === 0 ? (
            <EmptyState icon={<Receipt size={20} color={colors.textSecondary} />} title="No bills yet" body="Scan a receipt or add a bill to see it here." action={<Button variant="primary" title="Add your first bill" icon={<Plus size={16} color={colors.background} />} onPress={() => router.push(`/w/${wid}/capture`)} />} />
          ) : null}
          {recent.map((b, i) => (
            <View key={b.id} className={i > 0 ? "line-t" : ""}>
              <BillRow bill={b} />
            </View>
          ))}
        </Card>
      </View>
    </Screen>
  );
}

function greeting(now = new Date()) {
  const h = now.getHours();
  return h < 5 ? "Good night" : h < 12 ? "Good morning" : h < 18 ? "Good afternoon" : "Good evening";
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <View className="flex-1">
      <Text className="text-[13px] text-faint">{label}</Text>
      <Text className="text-[15px] font-medium text-fg" style={{ fontVariant: ["tabular-nums"] }}>
        {value}
      </Text>
    </View>
  );
}

function StarterCard() {
  const { wid } = useWorkspace();
  const { colors } = useTheme();
  const seed = useSeedStarter(wid);
  const toast = useToast();
  return (
    <Card className="mb-4 p-5">
      <View className="flex-row">
        <View className="mr-3 h-10 w-10 items-center justify-center rounded-full bg-positive/15">
          <Sparkles size={20} color={colors.positive} />
        </View>
        <View className="flex-1">
          <Text className="text-[15px] font-medium text-fg">Start with a ready-made category tree</Text>
          <Text className="mt-1 text-[13px] text-muted">Essentials, Fixed, Misc and Investments with sensible sub-categories and modifiers.</Text>
        </View>
      </View>
      <Button
        className="mt-4"
        variant="primary"
        title="Use starter set"
        loading={seed.isPending}
        onPress={() =>
          seed.mutate(undefined, {
            onSuccess: (r) => (haptic.success(), toast.show(`Added ${r.categories_created} categories and ${r.modifiers_created} modifiers`)),
            onError: (e) => toast.show(errorMessage(e), { tone: "error" }),
          })
        }
      />
    </Card>
  );
}

/** Pending recurring bills: tap Confirm or swipe the card left. */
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
          haptic.success();
          toast.show(`${bill.merchant_name} confirmed · ${formatMinor(bill.effective_amount_minor, bill.currency_code)}`);
          setAdjust(null);
        },
        onError: (e) => toast.show(errorMessage(e), { tone: "error" }),
      },
    );
  return (
    <View className="mt-8">
      <SectionTitle>Due this month</SectionTitle>
      <View className="gap-3">
        {bills.map((b) => (
          <PendingCard key={b.id} bill={b} busy={confirm.isPending && confirm.variables?.templateId === b.recurring_template_id} onConfirm={() => run(b)} onAdjust={() => setAdjust(b)} />
        ))}
      </View>
      {adjust ? <AdjustSheet bill={adjust} onClose={() => setAdjust(null)} onConfirm={(a) => run(adjust, a)} busy={confirm.isPending} /> : null}
    </View>
  );
}

function PendingCard({ bill, busy, onConfirm, onAdjust }: { bill: Bill; busy: boolean; onConfirm: () => void; onAdjust: () => void }) {
  const { locale } = useWorkspace();
  const { categoryById } = useLookups();
  const { colors } = useTheme();
  const cat = categoryById.get(bill.overview_category_id ?? "");
  return (
    <Card className="overflow-hidden">
      <SwipeRow onSwipe={onConfirm} label="Confirm" color={colors.positive} icon={<Check size={18} color="#000" />}>
        <View className="flex-row items-center bg-card p-4">
          <View className="flex-1">
            <View className="flex-row items-center">
              <Repeat size={13} color={colors.textSecondary} />
              <Text className="ml-1.5 text-[13px] text-muted">Due {dateLabel(bill.transaction_date, locale)}</Text>
              {cat ? <View className="ml-2 h-2 w-2 rounded-full" style={{ backgroundColor: cat.effective_color }} /> : null}
            </View>
            <Text className="mt-1 text-[16px] font-medium text-fg" numberOfLines={1}>
              {bill.overview_display_name || bill.merchant_name}
            </Text>
            <Money minor={bill.effective_amount_minor} currency={bill.currency_code} size="lg" />
          </View>
          <View className="gap-2">
            <Button size="sm" variant="positive" title="Confirm" accessibilityLabel={`Confirm ${bill.merchant_name}`} loading={busy} onPress={onConfirm} />
            <Button size="sm" title="Adjust" onPress={onAdjust} />
          </View>
        </View>
      </SwipeRow>
    </Card>
  );
}

function AdjustSheet({ bill, onClose, onConfirm, busy }: { bill: Bill; onClose: () => void; onConfirm: (amount: number) => void; busy: boolean }) {
  const { locale } = useWorkspace();
  const [text, setText] = useState(formatMinorForInput(bill.gross_amount_minor, bill.currency_code, locale));
  let amount: number | null = null;
  try {
    amount = parseUserAmount(text, bill.currency_code, locale);
  } catch {
    amount = null;
  }
  return (
    <Sheet open onClose={onClose} title={`Confirm ${bill.merchant_name}`} footer={<Button variant="positive" title="Confirm" disabled={amount === null} loading={busy} onPress={() => amount !== null && onConfirm(amount)} />}>
      <Field label="Amount this month" error={amount === null ? "Enter a valid amount" : undefined}>
        <AmountInput value={text} onChangeText={setText} invalid={amount === null} suffix={bill.currency_code} accessibilityLabel="Amount this month" />
      </Field>
    </Sheet>
  );
}

/** Scan (camera) / upload photos / PDF / type it in, plus one-tap accumulator repeats. */
function QuickCapture({ month }: { month: string }) {
  const { wid, workspace } = useWorkspace();
  const { colors } = useTheme();
  const router = useRouter();
  const ledger = useLedger(wid, month);
  const create = useCreateBill(wid);
  const remove = useDeleteBill(wid);
  const toast = useToast();
  const quick = quickAccumulators(ledger.data);
  const toCapture = async (pick: () => Promise<unknown[]>) => {
    const files = await pick();
    if (files.length > 0) router.push(`/w/${wid}/capture?autoscan=1`);
  };
  return (
    <View className="mt-8">
      <SectionTitle>Quick capture</SectionTitle>
      <Card className="p-3">
        <View className="flex-row gap-2">
          <Dock label="Scan receipt" primary icon={<Camera size={22} color="#000" />} onPress={() => router.push(`/w/${wid}/camera`)} />
          <Dock label="Photos" icon={<FileUp size={22} color={colors.textPrimary} />} onPress={() => void toCapture(pickFromLibrary)} />
          <Dock label="PDF" icon={<Receipt size={22} color={colors.textPrimary} />} onPress={() => void toCapture(pickDocuments)} />
          <Dock label="Type it in" icon={<Keyboard size={22} color={colors.textPrimary} />} onPress={() => router.push(`/w/${wid}/bills/new`)} />
        </View>
        {quick.length > 0 ? (
          <ScrollView horizontal showsHorizontalScrollIndicator={false} className="mt-3 line-t pt-3" contentContainerStyle={{ gap: 8 }}>
            {quick.map((q) => (
              <Pressable
                key={`${q.merchantName}-${q.categoryId}`}
                accessibilityRole="button"
                accessibilityLabel={`Add ${q.merchantName} ${formatMinor(q.lastAmountMinor, workspace.base_currency)}`}
                disabled={create.isPending}
                onPress={() =>
                  create.mutate(quickBillInput(q, todayLocal()), {
                    onSuccess: (bill) => {
                      haptic.success();
                      toast.show(`Added ${q.merchantName} · ${formatMinor(q.lastAmountMinor, workspace.base_currency)}`, { action: { label: "Undo", run: () => remove.mutate(bill.id) } });
                    },
                    onError: (e) => toast.show(errorMessage(e), { tone: "error" }),
                  })
                }
                className="h-10 flex-row items-center rounded-full bg-surface px-3.5"
              >
                <Plus size={14} color={colors.positive} />
                <View className="ml-1.5">
                  <Money minor={q.lastAmountMinor} currency={workspace.base_currency} size="sm" />
                </View>
                <Text className="ml-1.5 text-[13px] text-muted">{q.merchantName}</Text>
                <Text className="ml-1 text-[12px] text-faint">×{q.count}</Text>
              </Pressable>
            ))}
          </ScrollView>
        ) : null}
      </Card>
    </View>
  );
}

function Dock({ label, icon, onPress, primary }: { label: string; icon: React.ReactNode; onPress: () => void; primary?: boolean }) {
  return (
    <Pressable accessibilityRole="button" accessibilityLabel={label} onPress={() => (haptic.tap(), onPress())} className={`flex-1 items-center justify-center rounded-2xl py-4 ${primary ? "bg-positive" : "bg-surface"}`}>
      {icon}
      <Text className={`mt-2 text-center text-[12px] font-semibold ${primary ? "text-black" : "text-fg"}`} numberOfLines={1}>
        {label}
      </Text>
    </Pressable>
  );
}
