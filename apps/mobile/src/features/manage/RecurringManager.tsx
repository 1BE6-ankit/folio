import { errorMessage } from "@folio/shared/features";
import { SUPPORTED_CURRENCIES, formatMinorForInput, parseUserAmount } from "@folio/shared/math";
import { useDeleteRecurring, useRecurringTemplates, useSaveRecurring } from "@folio/shared/query";
import type { RecurringTemplate } from "@folio/shared/schemas";
import { Plus, Repeat } from "lucide-react-native";
import { useState } from "react";
import { Pressable, ScrollView, Text, View } from "react-native";

import { haptic } from "../../lib/haptics";
import { useTheme } from "../../lib/theme";
import { useLookups, useWorkspace } from "../../lib/workspace";
import { CategoryPicker } from "../../domain/CategoryPicker";
import { Button, Card, EmptyState, ErrorNote, Skeleton, Tag } from "../../ui/core";
import { AmountInput, Field, Input, Toggle } from "../../ui/fields";
import { Money } from "../../ui/Money";
import { Sheet } from "../../ui/Sheet";
import { useToast } from "../../ui/Toast";

export function RecurringManager() {
  const { wid } = useWorkspace();
  const { categoryById } = useLookups();
  const { colors } = useTheme();
  const list = useRecurringTemplates(wid, { includeInactive: true });
  const [editing, setEditing] = useState<RecurringTemplate | "new" | null>(null);
  return (
    <View className="gap-3">
      <View className="flex-row items-center justify-between">
        <Text className="flex-1 pr-3 text-[13px] text-muted">Each month Folio drafts these for one-tap confirmation on Home.</Text>
        <Button variant="primary" size="sm" title="New" icon={<Plus size={14} color={colors.background} />} onPress={() => setEditing("new")} />
      </View>
      {list.isLoading ? <Skeleton className="h-40" /> : null}
      {list.error ? <ErrorNote error={errorMessage(list.error)} onRetry={() => void list.refetch()} /> : null}
      {list.data ? (
        <Card className="overflow-hidden">
          {list.data.templates.length === 0 ? <EmptyState icon={<Repeat size={20} color={colors.textSecondary} />} title="No recurring bills" body="Rent, subscriptions and insurance belong here." /> : null}
          {list.data.templates.map((t, i) => {
            const c = categoryById.get(t.category_id);
            return (
              <Pressable key={t.id} accessibilityRole="button" accessibilityLabel={`Edit ${t.name}`} onPress={() => setEditing(t)} className={`flex-row items-center px-4 py-3.5 ${i > 0 ? "line-t" : ""}`}>
                <View className="mr-3 h-2.5 w-2.5 rounded-full" style={{ backgroundColor: c?.effective_color }} />
                <View className="flex-1">
                  <Text className="text-[15px] font-medium text-fg">{t.name}</Text>
                  <Text className="text-[12px] text-faint" numberOfLines={1}>
                    Day {t.day_of_month} · {c?.name ?? "—"}
                    {t.merchant_name && t.merchant_name !== t.name ? ` · ${t.merchant_name}` : ""}
                  </Text>
                </View>
                {!t.is_active ? <View className="mr-2"><Tag label="Paused" /></View> : null}
                <Money minor={t.default_amount_minor} currency={t.currency_code} />
              </Pressable>
            );
          })}
        </Card>
      ) : null}
      {editing ? <RecurringSheet template={editing === "new" ? null : editing} onClose={() => setEditing(null)} /> : null}
    </View>
  );
}

function RecurringSheet({ template, onClose }: { template: RecurringTemplate | null; onClose: () => void }) {
  const { wid, workspace, locale } = useWorkspace();
  const { colors } = useTheme();
  const save = useSaveRecurring(wid);
  const remove = useDeleteRecurring(wid);
  const toast = useToast();
  const [name, setName] = useState(template?.name ?? "");
  const [merchant, setMerchant] = useState(template?.merchant_name ?? "");
  const [categoryId, setCategoryId] = useState<string | null>(template?.category_id ?? null);
  const [currency, setCurrency] = useState(template?.currency_code ?? workspace.base_currency);
  const [amount, setAmount] = useState(template ? formatMinorForInput(template.default_amount_minor, template.currency_code, locale) : "");
  const [day, setDay] = useState(String(template?.day_of_month ?? 1));
  const [note, setNote] = useState(template?.note ?? "");
  const [active, setActive] = useState(template?.is_active ?? true);
  const [tried, setTried] = useState(false);
  let minor: number | null = null;
  try {
    minor = parseUserAmount(amount, currency, locale);
  } catch {
    minor = null;
  }
  const dayN = Number(day);
  const dayOk = Number.isInteger(dayN) && dayN >= 1 && dayN <= 31;
  const ok = !!name.trim() && !!categoryId && minor !== null && dayOk;
  const fail = (e: unknown) => toast.show(errorMessage(e), { tone: "error" });
  const submit = () => {
    setTried(true);
    if (!ok) return;
    save.mutate(
      { ...(template ? { id: template.id } : {}), body: { name: name.trim(), merchant_name: merchant.trim() || name.trim(), category_id: categoryId!, default_amount_minor: minor!, currency_code: currency, day_of_month: dayN, note: note.trim() || null, is_active: active } },
      { onSuccess: () => (haptic.success(), toast.show("Saved"), onClose()), onError: fail },
    );
  };
  return (
    <Sheet
      open
      onClose={onClose}
      title={template ? `Edit ${template.name}` : "New recurring bill"}
      footer={
        <>
          {template ? <Button variant="danger" title="Delete" loading={remove.isPending} onPress={() => remove.mutate(template.id, { onSuccess: () => (toast.show("Deleted"), onClose()), onError: fail })} /> : null}
          <Button variant="primary" title="Save" loading={save.isPending} onPress={submit} />
        </>
      }
    >
      <View className="gap-4">
        <Field label="Name" error={tried && !name.trim() ? "Required" : undefined}>
          <Input value={name} onChangeText={setName} accessibilityLabel="Name" placeholder="Rent" maxLength={120} />
        </Field>
        <Field label="Merchant / payee">
          <Input value={merchant} onChangeText={setMerchant} accessibilityLabel="Merchant / payee" placeholder="Landlord GmbH" maxLength={200} />
        </Field>
        <Field label="Category" error={tried && !categoryId ? "Choose a category" : undefined}>
          <CategoryPicker value={categoryId} onChange={setCategoryId} invalid={tried && !categoryId} />
        </Field>
        <View className="flex-row gap-3">
          <View className="flex-1">
            <Field label="Amount" error={tried && minor === null ? "Enter a valid amount" : undefined}>
              <AmountInput value={amount} onChangeText={setAmount} invalid={tried && minor === null} accessibilityLabel="Amount" suffix={currency} />
            </Field>
          </View>
          <View className="w-20">
            <Field label="Day" error={!dayOk ? "1–31" : undefined}>
              <Input value={day} onChangeText={setDay} keyboardType="number-pad" accessibilityLabel="Day of month" className="text-right" />
            </Field>
          </View>
        </View>
        {dayOk && dayN > 28 ? <Text className="-mt-2 text-[12px] text-faint">Shorter months use their last day.</Text> : null}
        <Field label="Currency">
          <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={{ gap: 6 }}>
            {[workspace.base_currency, ...SUPPORTED_CURRENCIES.filter((c) => c !== workspace.base_currency)].slice(0, 40).map((c) => (
              <Pressable key={c} accessibilityRole="button" accessibilityLabel={c} accessibilityState={{ selected: c === currency }} onPress={() => setCurrency(c)} className={`h-9 w-14 items-center justify-center rounded-lg ${c === currency ? "bg-fg" : "bg-surface"}`}>
                <Text style={{ color: c === currency ? colors.background : colors.textPrimary, fontSize: 13 }}>{c}</Text>
              </Pressable>
            ))}
          </ScrollView>
        </Field>
        <Field label="Note">
          <Input value={note} onChangeText={setNote} accessibilityLabel="Note" multiline className="h-16 py-2" maxLength={2000} textAlignVertical="top" />
        </Field>
        <View className="flex-row items-center justify-between">
          <Text className="text-[15px] text-fg">Active</Text>
          <Toggle value={active} onChange={setActive} label="Active" />
        </View>
      </View>
    </Sheet>
  );
}
