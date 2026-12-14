import { isFolioApiError } from "@folio/shared/api";
import { dateLabel, editorReducer, errorMessage, issueFromApiError, monthLabel, previewEditor, toBillInput, type EditorAction, type EditorIssue, type EditorState } from "@folio/shared/features";
import { SUPPORTED_CURRENCIES, accountingMonth, isValidDate, shiftMonth, type BillTotals } from "@folio/shared/math";
import { useCreateBill, useDeleteBill, useFxRate, useUpdateBill, useUploadAttachments } from "@folio/shared/query";
import type { Attachment, Bill } from "@folio/shared/schemas";
import clsx from "clsx";
import { AlertTriangle, CalendarClock, CheckCircle2, ImagePlus, Plus, Trash2, X } from "lucide-react-native";
import { useEffect, useMemo, useReducer, useState, type Dispatch } from "react";
import { Pressable, ScrollView, Text, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";

import { asUploadFile, toUploadable } from "../../lib/files";
import { haptic } from "../../lib/haptics";
import { useTheme } from "../../lib/theme";
import { useWorkspace } from "../../lib/workspace";
import { CategoryPicker } from "../../domain/CategoryPicker";
import { AttachmentThumb, Lightbox } from "../../domain/Lightbox";
import { ModifierPills } from "../../domain/Modifiers";
import { Button, Card, Row } from "../../ui/core";
import { DateField } from "../../ui/DateField";
import { AmountInput, Field, Input, Segmented, Toggle } from "../../ui/fields";
import { Money } from "../../ui/Money";
import { Sheet } from "../../ui/Sheet";
import { useToast } from "../../ui/Toast";
import { captureHandoff } from "../capture/handoff";
import { pickFromLibrary } from "../capture/pickers";
import { ItemEditor } from "./ItemEditor";

export interface BillEditorProps {
  initial: EditorState;
  attachments: Attachment[];
  bill?: Bill | undefined;
  onSaved: (bill: Bill) => void;
  onDeleted?: () => void;
}

/** Mobile bill editor on the shared reducer / preview / validation (@folio/shared/features). */
export function BillEditor({ initial, attachments: initialAttachments, bill, onSaved, onDeleted }: BillEditorProps) {
  const { wid, workspace, locale } = useWorkspace();
  const { colors } = useTheme();
  const insets = useSafeAreaInsets();
  const [s, dispatch] = useReducer(editorReducer, initial);
  const [attempted, setAttempted] = useState(false);
  const [serverIssue, setServerIssue] = useState<EditorIssue | null>(null);
  const [attachments, setAttachments] = useState<Attachment[]>(initialAttachments);
  const [lightbox, setLightbox] = useState<number | null>(null);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [currencyOpen, setCurrencyOpen] = useState(false);
  const [overview, setOverview] = useState(initial.overviewName !== "" || (initial.items.length > 0 && initial.overviewCategoryId !== null));
  const [showMonth, setShowMonth] = useState(initial.accountingMonth !== null);
  const create = useCreateBill(wid);
  const update = useUpdateBill(wid);
  const remove = useDeleteBill(wid);
  const upload = useUploadAttachments(wid);
  const toast = useToast();
  const ccy = s.currency;
  const foreign = ccy !== s.baseCurrency;
  const itemized = s.items.length > 0;
  const pendingRecurring = s.billStatus === "pending_recurring";

  const fx = useFxRate(ccy, s.baseCurrency, isValidDate(s.transactionDate) ? s.transactionDate : undefined);
  useEffect(() => {
    if (foreign && s.exchangeRate.trim() === "" && fx.data && fx.data.from === ccy) dispatch({ type: "set", patch: { exchangeRate: fx.data.rate } });
  }, [foreign, s.exchangeRate, fx.data, ccy]);

  const preview = useMemo(() => previewEditor(s), [s]);
  const validation = useMemo(() => (attempted ? toBillInput(s) : null), [attempted, s]);
  const issues: EditorIssue[] = [...(validation && !validation.ok ? validation.issues : !preview.ok ? [preview.issue] : []), ...(serverIssue ? [serverIssue] : [])];
  const fieldIssue = (f: EditorIssue["field"]) => issues.find((i) => i.field === f && i.itemIndex === undefined)?.message;
  const generalIssues = issues.filter((i) => i.itemIndex === undefined && (!i.field || i.field === "items"));
  const totals = preview.ok ? preview.totals : null;
  const busy = create.isPending || update.isPending;

  async function save(asDraft: boolean) {
    setAttempted(true);
    setServerIssue(null);
    const r = toBillInput({ ...s, saveAsDraft: asDraft, attachmentIds: attachments.map((a) => a.id) });
    if (!r.ok) {
      haptic.warning();
      return;
    }
    try {
      const saved = s.billId ? await update.mutateAsync({ id: s.billId, body: r.body }) : await create.mutateAsync(r.body);
      haptic.success();
      toast.show(s.billId ? "Bill updated" : asDraft ? "Saved as draft" : "Bill saved");
      onSaved(saved);
    } catch (e) {
      haptic.warning();
      if (isFolioApiError(e) && e.status === 422) setServerIssue(issueFromApiError(e));
      else if (isFolioApiError(e) && e.code === "pending_recurring") setServerIssue({ code: e.code, message: "This recurring bill is still pending — confirm it from Home first." });
      else toast.show(errorMessage(e), { tone: "error" });
    }
  }

  async function addPages() {
    const picked = await pickFromLibrary();
    captureHandoff.takeShots();
    if (picked.length === 0) return;
    try {
      const prepared = await Promise.all(picked.map(toUploadable));
      const r = await upload.mutateAsync({ files: prepared.map(asUploadFile), ...(s.billId ? { billId: s.billId } : {}) });
      setAttachments((xs) => [...xs, ...r.attachments]);
    } catch (e) {
      toast.show(errorMessage(e), { tone: "error" });
    }
  }

  const accMonthBase = accountingMonth(isValidDate(s.transactionDate) ? s.transactionDate : `${s.accountingMonth ?? "2000-01"}-01`);

  return (
    <View className="flex-1">
      <ScrollView keyboardShouldPersistTaps="handled" contentContainerStyle={{ padding: 16, paddingBottom: insets.bottom + 120 }}>
        {pendingRecurring ? (
          <View className="mb-4 flex-row rounded-2xl border border-warning/40 bg-warning/10 p-4">
            <CalendarClock size={16} color={colors.warning} />
            <Text className="ml-3 flex-1 text-[13px] text-fg">This recurring bill is waiting for confirmation. Confirm it from Home; it becomes editable afterwards.</Text>
          </View>
        ) : null}

        <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={{ gap: 8 }} className="mb-4" accessibilityLabel="Receipt">
          {attachments.map((a, i) => (
            <View key={a.id}>
              <AttachmentThumb attachment={a} onOpen={() => setLightbox(i)} />
              <Pressable accessibilityRole="button" accessibilityLabel="Remove page from bill" onPress={() => setAttachments((xs) => xs.filter((x) => x.id !== a.id))} className="absolute -right-1 -top-1 h-5 w-5 items-center justify-center rounded-full border border-hairline bg-card">
                <X size={11} color={colors.textSecondary} />
              </Pressable>
            </View>
          ))}
          <Pressable accessibilityRole="button" accessibilityLabel="Add receipt pages" onPress={() => void addPages()} className="h-[72px] w-[72px] items-center justify-center rounded-xl border border-dashed border-hairline">
            <ImagePlus size={20} color={colors.textSecondary} />
          </Pressable>
        </ScrollView>
        <Lightbox attachments={attachments} index={lightbox} onClose={() => setLightbox(null)} />

        <Card className="gap-4 p-4">
          <Field label="Shop / merchant" error={fieldIssue("merchant")}>
            <Input value={s.merchant} onChangeText={(t) => dispatch({ type: "set", patch: { merchant: t } })} placeholder="e.g. Penny" accessibilityLabel="Shop / merchant" invalid={!!fieldIssue("merchant")} maxLength={200} />
          </Field>
          <View className="flex-row gap-3">
            <View className="flex-1">
              <Field label="Purchase date" error={fieldIssue("transactionDate")}>
                <DateField label="Purchase date" value={s.transactionDate} onChange={(v) => dispatch({ type: "set", patch: { transactionDate: v } })} locale={locale} />
              </Field>
            </View>
            <View className="w-28">
              <Field label="Currency">
                <Pressable accessibilityRole="button" accessibilityLabel={`Currency ${ccy}`} onPress={() => setCurrencyOpen(true)} className="h-11 justify-center rounded-xl border border-hairline bg-surface px-3">
                  <Text className="text-[15px] text-fg">{ccy}</Text>
                </Pressable>
              </Field>
            </View>
          </View>
          {foreign ? (
            <Field label={`Rate 1 ${ccy} = ? ${s.baseCurrency}`} error={fieldIssue("exchangeRate")} hint={fx.data && fx.data.rate === s.exchangeRate ? `ECB reference rate of ${dateLabel(fx.data.date, locale)}` : fx.isLoading ? "Fetching rate…" : "Your rate (e.g. from the card statement)"}>
              <View className="flex-row gap-2">
                <Input className="flex-1" value={s.exchangeRate} onChangeText={(t) => dispatch({ type: "set", patch: { exchangeRate: t } })} keyboardType="decimal-pad" accessibilityLabel="Exchange rate" invalid={!!fieldIssue("exchangeRate")} style={{ fontVariant: ["tabular-nums"] }} />
                {fx.data && fx.data.rate !== s.exchangeRate ? <Button title="Use ECB" onPress={() => dispatch({ type: "set", patch: { exchangeRate: fx.data!.rate } })} /> : null}
              </View>
            </Field>
          ) : null}
          <View>
            <View className="flex-row items-center justify-between">
              <View className="flex-1 pr-3">
                <Text className="text-[13px] font-medium text-muted">Count in a different month</Text>
                <Text className="text-[12px] text-faint">{s.accountingMonth ? `Booked in ${monthLabel(s.accountingMonth, locale)}` : isValidDate(s.transactionDate) ? `Booked in ${monthLabel(accountingMonth(s.transactionDate), locale)} (purchase month)` : ""}</Text>
              </View>
              <Toggle
                label="Count in a different month"
                value={showMonth}
                onChange={(v) => {
                  setShowMonth(v);
                  dispatch({ type: "set", patch: { accountingMonth: v && isValidDate(s.transactionDate) ? shiftMonth(accountingMonth(s.transactionDate), -1) : null } });
                }}
              />
            </View>
            {showMonth && s.accountingMonth ? (
              <View accessibilityRole="radiogroup" accessibilityLabel="Accounting month" className="mt-3 flex-row flex-wrap gap-2">
                {[-2, -1, 1, 2].map((d) => {
                  const m = shiftMonth(accMonthBase, d);
                  const on = s.accountingMonth === m;
                  return (
                    <Pressable key={d} accessibilityRole="radio" accessibilityLabel={monthLabel(m, locale)} accessibilityState={{ checked: on }} onPress={() => dispatch({ type: "set", patch: { accountingMonth: m } })} className={clsx("h-8 justify-center rounded-full border px-3", on ? "border-fg bg-fg" : "border-hairline")}>
                      <Text style={{ color: on ? colors.background : colors.textSecondary, fontSize: 13 }}>{monthLabel(m, locale, "short")}</Text>
                    </Pressable>
                  );
                })}
              </View>
            ) : null}
          </View>
        </Card>

        <View className="mb-3 mt-6 flex-row items-center justify-between">
          <Text className="text-[12px] font-semibold uppercase tracking-widest text-muted">{itemized ? `Items · ${s.items.length}` : "Amount"}</Text>
          <Button size="sm" title="Add item" icon={<Plus size={14} color={colors.textPrimary} />} onPress={() => dispatch({ type: "addItem" })} />
        </View>
        {!itemized ? (
          <Card className="gap-4 p-4">
            <Field label="Category" error={fieldIssue("overviewCategory")}>
              <CategoryPicker value={s.overviewCategoryId} onChange={(id) => dispatch({ type: "set", patch: { overviewCategoryId: id } })} invalid={!!fieldIssue("overviewCategory")} />
            </Field>
            <Field label={`Amount (${ccy})`} error={fieldIssue("gross")}>
              <AmountInput value={s.gross} onChangeText={(t) => dispatch({ type: "set", patch: { gross: t } })} invalid={!!fieldIssue("gross")} accessibilityLabel="Amount" />
            </Field>
            <Text className="text-[12px] text-faint">Add items to split a receipt across categories — each line gets its own category, discount and modifiers.</Text>
          </Card>
        ) : null}
        <View className="gap-3">
          {s.items.map((it, i) => (
            <ItemEditorRow key={it.key} s={s} index={i} totals={totals} issues={issues} dispatch={dispatch} />
          ))}
        </View>

        <Card className="mt-6 gap-5 p-4">
          {itemized ? (
            <View>
              <View className="flex-row items-center justify-between">
                <View className="flex-1 pr-3">
                  <Text className="text-[15px] font-medium text-fg">One line in the ledger</Text>
                  <Text className="text-[12px] text-faint">Show the whole bill as one row (e.g. “TK Maxx haul”) that expands to its items.</Text>
                </View>
                <Toggle
                  label="One line in the ledger"
                  value={overview}
                  onChange={(v) => {
                    setOverview(v);
                    dispatch({ type: "set", patch: v ? { overviewName: s.overviewName || s.merchant } : { overviewName: "", overviewCategoryId: null } });
                  }}
                />
              </View>
              {overview ? (
                <View className="mt-3 gap-3">
                  <Field label="Line name">
                    <Input value={s.overviewName} onChangeText={(t) => dispatch({ type: "set", patch: { overviewName: t } })} accessibilityLabel="Line name" maxLength={200} />
                  </Field>
                  <Field label="Line category" error={fieldIssue("overviewCategory")}>
                    <CategoryPicker value={s.overviewCategoryId} onChange={(id) => dispatch({ type: "set", patch: { overviewCategoryId: id } })} invalid={!!fieldIssue("overviewCategory")} label="Line category" />
                  </Field>
                </View>
              ) : null}
            </View>
          ) : null}
          <Field label="Coupon / bill discount" error={fieldIssue("billDiscount")} hint={itemized ? "Spread across items in proportion" : undefined}>
            <AmountInput value={s.billDiscount} onChangeText={(t) => dispatch({ type: "set", patch: { billDiscount: t } })} invalid={!!fieldIssue("billDiscount")} suffix={ccy} accessibilityLabel="Coupon / bill discount" />
          </Field>
          <Field label="Split the whole bill" error={fieldIssue("billSplit")}>
            <View className="gap-2">
              <Segmented
                small
                label="Split the whole bill"
                value={s.billSplitMode}
                onChange={(v) => dispatch({ type: "set", patch: { billSplitMode: v, billSplit: v === "divisor" ? "2" : "" } })}
                options={[
                  { value: "none", label: "All mine" },
                  { value: "divisor", label: "Split ÷" },
                  { value: "share", label: "My share" },
                ]}
              />
              {s.billSplitMode !== "none" ? <AmountInput className="w-32" value={s.billSplit} onChangeText={(t) => dispatch({ type: "set", patch: { billSplit: t } })} invalid={!!fieldIssue("billSplit")} accessibilityLabel={s.billSplitMode === "divisor" ? "Split between" : "My share"} suffix={s.billSplitMode === "divisor" ? "ppl" : undefined} /> : null}
            </View>
          </Field>
          <View>
            <Text className="mb-2 text-[13px] font-medium text-muted">Bill modifiers</Text>
            <ModifierPills selected={s.modifierIds} onToggle={(id) => dispatch({ type: "toggleBillModifier", modifierId: id })} label="Bill modifiers" />
          </View>
          <Field label="Note">
            <Input className="h-20 py-2.5" multiline value={s.note} onChangeText={(t) => dispatch({ type: "set", patch: { note: t } })} placeholder="Anything worth remembering about this bill" accessibilityLabel="Note" maxLength={2000} textAlignVertical="top" />
          </Field>
        </Card>

        <Card className="mt-6 p-4" accessibilityLabel="Totals">
          {totals ? (
            <>
              <Row label="Gross"><Money minor={totals.grossMinor} currency={ccy} size="sm" /></Row>
              {totals.totalDiscountMinor > 0 ? <Row label="Discounts"><Money minor={-totals.totalDiscountMinor} currency={ccy} size="sm" tone="positive" /></Row> : null}
              <Row label="Net"><Money minor={totals.netMinor} currency={ccy} size="sm" /></Row>
              {totals.effectiveMinor !== totals.netMinor ? <Row label="Your share"><Money minor={totals.effectiveMinor} currency={ccy} size="sm" /></Row> : null}
              {foreign ? <Row label={`In ${workspace.base_currency}`}><Money minor={totals.effectiveBaseMinor} currency={s.baseCurrency} size="sm" /></Row> : null}
            </>
          ) : (
            <Text className="text-[13px] text-faint">Totals appear once the amounts are valid.</Text>
          )}
          {s.scan ? <ScanCheck scan={s.scan} netMinor={totals?.netMinor} currency={ccy} /> : null}
          {generalIssues.map((i, n) => (
            <View key={n} accessibilityRole="alert" className="mt-3 flex-row">
              <AlertTriangle size={14} color={colors.negative} />
              <Text className="ml-2 flex-1 text-[13px] text-negative">{i.message}</Text>
            </View>
          ))}
          {attempted && issues.some((i) => i.itemIndex !== undefined) ? <Text className="mt-3 text-[13px] text-negative">Some items need attention (highlighted).</Text> : null}
          {!s.billId || s.billStatus === "draft" ? <Button className="mt-4" variant="ghost" title="Save as draft" disabled={busy || pendingRecurring} onPress={() => void save(true)} /> : null}
          {bill && onDeleted ? <Button className="mt-2" variant="danger" title="Delete bill" icon={<Trash2 size={15} color={colors.negative} />} onPress={() => setConfirmDelete(true)} /> : null}
        </Card>
      </ScrollView>

      <View className="absolute inset-x-0 bottom-0 flex-row items-center justify-between line-t bg-bg px-4 pt-3" style={{ paddingBottom: insets.bottom + 10 }}>
        <View>
          <Text className="text-[11px] text-muted">You pay</Text>
          {totals ? <Money minor={totals.effectiveMinor} currency={ccy} size="lg" testID="you-pay" /> : <Text className="text-[20px] font-semibold text-faint">—</Text>}
        </View>
        <Button variant="primary" size="lg" title={s.billId ? "Save changes" : "Save bill"} loading={busy} disabled={pendingRecurring} onPress={() => void save(false)} />
      </View>

      <Sheet open={currencyOpen} onClose={() => setCurrencyOpen(false)} title="Currency">
        <View className="flex-row flex-wrap gap-2">
          {SUPPORTED_CURRENCIES.map((c) => (
            <Pressable key={c} accessibilityRole="button" accessibilityLabel={c} onPress={() => (dispatch({ type: "set", patch: { currency: c, exchangeRate: c === s.baseCurrency ? "1" : "" } }), setCurrencyOpen(false))} className={clsx("h-9 w-16 items-center justify-center rounded-lg", c === ccy ? "bg-fg" : "bg-surface")}>
              <Text style={{ color: c === ccy ? colors.background : colors.textPrimary, fontSize: 13, fontWeight: "500" }}>{c}</Text>
            </Pressable>
          ))}
        </View>
      </Sheet>

      {bill && onDeleted ? (
        <Sheet
          open={confirmDelete}
          onClose={() => setConfirmDelete(false)}
          title="Delete this bill?"
          footer={
            <>
              <Button variant="ghost" title="Keep" onPress={() => setConfirmDelete(false)} />
              <Button
                variant="danger"
                title="Delete"
                loading={remove.isPending}
                onPress={() =>
                  remove.mutate(bill.id, {
                    onSuccess: () => {
                      haptic.success();
                      toast.show("Bill deleted");
                      onDeleted();
                    },
                    onError: (e) => toast.show(errorMessage(e), { tone: "error" }),
                  })
                }
              />
            </>
          }
        >
          <Text className="text-[14px] text-muted">
            “{bill.overview_display_name || bill.merchant_name}” and its {bill.attachments.length} receipt page(s) will be removed. This cannot be undone.
          </Text>
        </Sheet>
      ) : null}
    </View>
  );
}

function ItemEditorRow({ s, index, totals, issues, dispatch }: { s: EditorState; index: number; totals: BillTotals | null; issues: EditorIssue[]; dispatch: Dispatch<EditorAction> }) {
  const it = s.items[index]!;
  return <ItemEditor item={it} index={index} count={s.items.length} merchant={s.merchant} currency={s.currency} totals={totals?.items[index]} issues={issues.filter((x) => x.itemIndex === index)} dispatch={dispatch} />;
}

function ScanCheck({ scan, netMinor, currency }: { scan: NonNullable<EditorState["scan"]>; netMinor: number | undefined; currency: string }) {
  const { colors } = useTheme();
  const matches = netMinor !== undefined && netMinor === scan.rawTotalMinor;
  return (
    <View testID="scan-check" className={clsx("mt-4 rounded-xl p-3", matches ? "bg-positive/10" : "bg-warning/10")}>
      <View className="flex-row items-center">
        {matches ? <CheckCircle2 size={15} color={colors.positive} /> : <AlertTriangle size={15} color={colors.warning} />}
        <Text className="ml-2 text-[13px] font-medium text-fg">{matches ? "Matches the printed total" : "Differs from the printed total"}</Text>
      </View>
      <Row label="Printed on receipt"><Money minor={scan.rawTotalMinor} currency={currency} size="xs" /></Row>
      {!matches && netMinor !== undefined ? <Row label="Difference"><Money minor={netMinor - scan.rawTotalMinor} currency={currency} size="xs" signed /></Row> : null}
      {scan.warnings.map((w, i) => (
        <Text key={i} className="mt-1 text-[12px] text-muted">• {w}</Text>
      ))}
    </View>
  );
}
