import { isFolioApiError } from "@folio/shared/api";
import { editorReducer, issueFromApiError, previewEditor, toBillInput, type EditorIssue, type EditorState } from "@folio/shared/features";
import { SUPPORTED_CURRENCIES, accountingMonth, isValidDate, shiftMonth } from "@folio/shared/math";
import { useCreateBill, useDeleteBill, useFxRate, useUpdateBill, useUploadAttachments } from "@folio/shared/query";
import type { Attachment, Bill } from "@folio/shared/schemas";
import clsx from "clsx";
import { AlertTriangle, CalendarClock, CheckCircle2, ImagePlus, Plus, Trash2, X } from "lucide-react";
import { useEffect, useMemo, useReducer, useRef, useState, type ReactNode } from "react";

import { errorMessage } from "../../app/errors";
import { dateLabel, monthLabel } from "../../app/format";
import { useWorkspace } from "../../app/workspace";
import { CategoryPicker } from "../../components/domain/CategoryPicker";
import { AttachmentThumb, Lightbox } from "../../components/domain/Lightbox";
import { ModifierPills } from "../../components/domain/Modifiers";
import { AmountInput, Button, Card, Dialog, Field, Input, Money, Segmented, Select, Switch, Textarea, useToast } from "../../components/ui";
import { ItemEditor } from "./ItemEditor";

export interface BillEditorProps {
  initial: EditorState;
  attachments: Attachment[];
  bill?: Bill | undefined;
  onSaved: (bill: Bill) => void;
  onDeleted?: () => void;
  onCancel?: () => void;
}

export function BillEditor({ initial, attachments: initialAttachments, bill, onSaved, onDeleted, onCancel }: BillEditorProps) {
  const { wid, workspace, locale } = useWorkspace();
  const [s, dispatch] = useReducer(editorReducer, initial);
  const [attempted, setAttempted] = useState(false);
  const [serverIssue, setServerIssue] = useState<EditorIssue | null>(null);
  const [attachments, setAttachments] = useState<Attachment[]>(initialAttachments);
  const [lightbox, setLightbox] = useState<number | null>(null);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [overview, setOverview] = useState(initial.overviewName !== "" || (initial.items.length > 0 && initial.overviewCategoryId !== null));
  const [showMonth, setShowMonth] = useState(initial.accountingMonth !== null);
  const create = useCreateBill(wid);
  const update = useUpdateBill(wid);
  const remove = useDeleteBill(wid);
  const upload = useUploadAttachments(wid);
  const toast = useToast();
  const moreFiles = useRef<HTMLInputElement>(null);
  const ccy = s.currency;
  const foreign = ccy !== s.baseCurrency;
  const itemized = s.items.length > 0;
  const pendingRecurring = s.billStatus === "pending_recurring";

  // Foreign currency: prefill the ECB rate for the purchase date; the user may override.
  const fx = useFxRate(ccy, s.baseCurrency, isValidDate(s.transactionDate) ? s.transactionDate : undefined);
  useEffect(() => {
    if (foreign && s.exchangeRate.trim() === "" && fx.data && fx.data.from === ccy) dispatch({ type: "set", patch: { exchangeRate: fx.data.rate } });
  }, [foreign, s.exchangeRate, fx.data, ccy]);

  const preview = useMemo(() => previewEditor(s), [s]);
  const validation = useMemo(() => (attempted ? toBillInput(s) : null), [attempted, s]);
  const issues: EditorIssue[] = [
    ...(validation && !validation.ok ? validation.issues : !preview.ok ? [preview.issue] : []),
    ...(serverIssue ? [serverIssue] : []),
  ];
  const fieldIssue = (f: EditorIssue["field"]) => issues.find((i) => i.field === f && i.itemIndex === undefined)?.message;
  const generalIssues = issues.filter((i) => i.itemIndex === undefined && (!i.field || i.field === "items"));

  const busy = create.isPending || update.isPending;

  async function save(asDraft: boolean) {
    setAttempted(true);
    setServerIssue(null);
    const r = toBillInput({ ...s, saveAsDraft: asDraft, attachmentIds: attachments.map((a) => a.id) });
    if (!r.ok) {
      document.querySelector('[aria-invalid="true"]')?.scrollIntoView({ block: "center", behavior: "smooth" });
      return;
    }
    try {
      const saved = s.billId ? await update.mutateAsync({ id: s.billId, body: r.body }) : await create.mutateAsync(r.body);
      toast.show(s.billId ? "Bill updated" : asDraft ? "Saved as draft" : "Bill saved");
      onSaved(saved);
    } catch (e) {
      if (isFolioApiError(e) && e.status === 422) setServerIssue(issueFromApiError(e));
      else if (isFolioApiError(e) && e.code === "pending_recurring") setServerIssue({ code: e.code, message: "This recurring bill is still pending — confirm it from Home first." });
      else toast.show(errorMessage(e), { tone: "error" });
    }
  }

  async function addPages(files: FileList | null) {
    if (!files || files.length === 0) return;
    try {
      const r = await upload.mutateAsync({ files: Array.from(files), ...(s.billId ? { billId: s.billId } : {}) });
      setAttachments((xs) => [...xs, ...r.attachments]);
    } catch (e) {
      toast.show(errorMessage(e), { tone: "error" });
    }
  }

  const totals = preview.ok ? preview.totals : null;

  return (
    <div className="grid gap-6 pb-20 lg:grid-cols-[minmax(0,1fr)_320px] lg:items-start lg:pb-0">
      <div className="min-w-0 space-y-6">
        {pendingRecurring && (
          <div className="flex items-start gap-3 rounded-2xl border border-warning/40 bg-warning/10 p-4 text-sm">
            <CalendarClock className="mt-0.5 size-4 shrink-0 text-warning" />
            <p>This recurring bill is waiting for confirmation. Confirm it from Home (you can adjust the amount there); it becomes editable afterwards.</p>
          </div>
        )}

        {/* Receipt pages */}
        <section aria-label="Receipt">
          <div className="scrollbar-none flex gap-2 overflow-x-auto pb-1">
            {attachments.map((a, i) => (
              <div key={a.id} className="relative">
                <AttachmentThumb attachment={a} onOpen={() => setLightbox(i)} />
                <button
                  type="button"
                  aria-label="Remove page from bill"
                  onClick={() => setAttachments((xs) => xs.filter((x) => x.id !== a.id))}
                  className="absolute -top-1.5 -right-1.5 grid size-5 place-items-center rounded-full border border-hairline bg-card text-muted hover:text-fg"
                >
                  <X className="size-3" />
                </button>
              </div>
            ))}
            <button
              type="button"
              onClick={() => moreFiles.current?.click()}
              className="grid size-20 shrink-0 place-items-center rounded-xl border border-dashed border-hairline text-muted hover:text-fg"
              aria-label="Add receipt pages"
            >
              {upload.isPending ? <span className="size-4 animate-spin rounded-full border-2 border-current border-t-transparent" /> : <ImagePlus className="size-5" />}
            </button>
            <input ref={moreFiles} type="file" accept="image/jpeg,image/png,image/webp,application/pdf" multiple hidden onChange={(e) => void addPages(e.target.files)} />
          </div>
          <Lightbox attachments={attachments} index={lightbox} onClose={() => setLightbox(null)} />
        </section>

        {/* Header */}
        <Card className="grid gap-4 p-4 sm:grid-cols-2 sm:p-5">
          <Field label="Shop / merchant" error={fieldIssue("merchant")} className="sm:col-span-2">
            {(id, d) => (
              <Input id={id} aria-describedby={d} value={s.merchant} onChange={(e) => dispatch({ type: "set", patch: { merchant: e.target.value } })} placeholder="e.g. Penny" aria-invalid={!!fieldIssue("merchant") || undefined} maxLength={200} />
            )}
          </Field>
          <Field label="Purchase date" error={fieldIssue("transactionDate")}>
            {(id, d) => <Input id={id} aria-describedby={d} type="date" value={s.transactionDate} onChange={(e) => dispatch({ type: "set", patch: { transactionDate: e.target.value } })} />}
          </Field>
          <Field label="Currency" error={fieldIssue("currency")}>
            {(id, d) => (
              <Select id={id} aria-describedby={d} value={s.currency} onChange={(e) => dispatch({ type: "set", patch: { currency: e.target.value, exchangeRate: e.target.value === s.baseCurrency ? "1" : "" } })}>
                {SUPPORTED_CURRENCIES.map((c) => (
                  <option key={c} value={c}>
                    {c}
                  </option>
                ))}
              </Select>
            )}
          </Field>
          {foreign && (
            <Field
              label={`Rate 1 ${ccy} = ? ${s.baseCurrency}`}
              error={fieldIssue("exchangeRate")}
              hint={fx.data && fx.data.rate === s.exchangeRate ? `ECB reference rate of ${dateLabel(fx.data.date, locale)}` : fx.isLoading ? "Fetching rate…" : "Your rate (e.g. from the card statement)"}
              className="sm:col-span-2"
            >
              {(id, d) => (
                <div className="flex gap-2">
                  <Input id={id} aria-describedby={d} inputMode="decimal" className="num" value={s.exchangeRate} onChange={(e) => dispatch({ type: "set", patch: { exchangeRate: e.target.value } })} aria-invalid={!!fieldIssue("exchangeRate") || undefined} />
                  {fx.data && fx.data.rate !== s.exchangeRate && (
                    <Button size="md" onClick={() => dispatch({ type: "set", patch: { exchangeRate: fx.data!.rate } })}>
                      Use ECB
                    </Button>
                  )}
                </div>
              )}
            </Field>
          )}
          <div className="sm:col-span-2">
            <div className="flex items-center justify-between gap-3">
              <div>
                <p className="text-[13px] font-medium text-muted">Count in a different month</p>
                <p className="text-xs text-faint">
                  {s.accountingMonth ? `Booked in ${monthLabel(s.accountingMonth, locale)}` : isValidDate(s.transactionDate) ? `Booked in ${monthLabel(accountingMonth(s.transactionDate), locale)} (purchase month)` : ""}
                </p>
              </div>
              <Switch
                label="Count in a different month"
                checked={showMonth}
                onChange={(v) => {
                  setShowMonth(v);
                  dispatch({ type: "set", patch: { accountingMonth: v && isValidDate(s.transactionDate) ? shiftMonth(accountingMonth(s.transactionDate), -1) : null } });
                }}
              />
            </div>
            {showMonth && s.accountingMonth && (
              <div className="mt-3 flex flex-wrap gap-2" role="radiogroup" aria-label="Accounting month">
                {[-2, -1, 1, 2].map((d) => {
                  const m = shiftMonth(accountingMonth(isValidDate(s.transactionDate) ? s.transactionDate : `${s.accountingMonth}-01`), d);
                  return (
                    <button
                      key={d}
                      type="button"
                      role="radio"
                      aria-checked={s.accountingMonth === m}
                      onClick={() => dispatch({ type: "set", patch: { accountingMonth: m } })}
                      className={clsx("h-8 rounded-full border px-3 text-[13px]", s.accountingMonth === m ? "border-fg bg-fg text-bg" : "border-hairline text-muted hover:text-fg")}
                    >
                      {monthLabel(m, locale, "short")}
                    </button>
                  );
                })}
              </div>
            )}
          </div>
        </Card>

        {/* Items */}
        <section aria-label="Items" className="space-y-3">
          <div className="flex items-center justify-between">
            <h2 className="text-[13px] font-semibold uppercase tracking-[0.08em] text-muted">{itemized ? `Items · ${s.items.length}` : "Amount"}</h2>
            <Button size="sm" icon={<Plus className="size-4" />} onClick={() => dispatch({ type: "addItem" })}>
              Add item
            </Button>
          </div>
          {!itemized && (
            <Card className="grid gap-4 p-4 sm:grid-cols-[1fr_180px] sm:p-5">
              <Field label="Category" error={fieldIssue("overviewCategory")}>
                {() => <CategoryPicker value={s.overviewCategoryId} onChange={(id) => dispatch({ type: "set", patch: { overviewCategoryId: id } })} invalid={!!fieldIssue("overviewCategory")} />}
              </Field>
              <Field label={`Amount (${ccy})`} error={fieldIssue("gross")}>
                {(id, d) => <AmountInput id={id} aria-describedby={d} value={s.gross} onChange={(e) => dispatch({ type: "set", patch: { gross: e.target.value } })} placeholder="0,00" invalid={!!fieldIssue("gross")} className="text-lg font-semibold" />}
              </Field>
              <p className="text-xs text-faint sm:col-span-2">Add items to split a receipt across categories — each line gets its own category, discount and modifiers.</p>
            </Card>
          )}
          {s.items.map((it, i) => (
            <ItemEditor
              key={it.key}
              item={it}
              index={i}
              count={s.items.length}
              merchant={s.merchant}
              currency={ccy}
              totals={totals?.items[i]}
              issues={issues.filter((x) => x.itemIndex === i)}
              dispatch={dispatch}
            />
          ))}
          {itemized && (
            <button type="button" onClick={() => dispatch({ type: "addItem" })} className="flex h-11 w-full items-center justify-center gap-2 rounded-2xl border border-dashed border-hairline text-sm text-muted hover:text-fg">
              <Plus className="size-4" /> Add another item
            </button>
          )}
        </section>

        {/* Bill-level */}
        <Card className="space-y-5 p-4 sm:p-5">
          {itemized && (
            <div>
              <div className="flex items-center justify-between gap-3">
                <div>
                  <p className="text-sm font-medium">One line in the ledger</p>
                  <p className="text-xs text-faint">Show the whole bill as a single row (e.g. “TK Maxx haul”) that expands to its items.</p>
                </div>
                <Switch
                  label="One line in the ledger"
                  checked={overview}
                  onChange={(v) => {
                    setOverview(v);
                    if (!v) dispatch({ type: "set", patch: { overviewName: "", overviewCategoryId: null } });
                    else dispatch({ type: "set", patch: { overviewName: s.overviewName || s.merchant } });
                  }}
                />
              </div>
              {overview && (
                <div className="mt-3 grid gap-3 sm:grid-cols-2">
                  <Field label="Line name">{(id) => <Input id={id} value={s.overviewName} onChange={(e) => dispatch({ type: "set", patch: { overviewName: e.target.value } })} maxLength={200} />}</Field>
                  <Field label="Line category" error={fieldIssue("overviewCategory")}>
                    {() => <CategoryPicker value={s.overviewCategoryId} onChange={(id) => dispatch({ type: "set", patch: { overviewCategoryId: id } })} invalid={!!fieldIssue("overviewCategory")} />}
                  </Field>
                </div>
              )}
            </div>
          )}
          <div className="grid gap-4 sm:grid-cols-2">
            <Field label="Coupon / bill discount" error={fieldIssue("billDiscount")} hint={itemized ? "Spread across items in proportion" : undefined}>
              {(id, d) => <AmountInput id={id} aria-describedby={d} value={s.billDiscount} onChange={(e) => dispatch({ type: "set", patch: { billDiscount: e.target.value } })} placeholder="0,00" invalid={!!fieldIssue("billDiscount")} suffix={ccy} />}
            </Field>
            <Field label="Split the whole bill" error={fieldIssue("billSplit")}>
              {() => (
                <div className="flex flex-wrap items-center gap-2">
                  <Segmented
                    label="Split the whole bill"
                    size="sm"
                    value={s.billSplitMode}
                    onChange={(v) => dispatch({ type: "set", patch: { billSplitMode: v, billSplit: v === "divisor" ? "2" : "" } })}
                    options={[
                      { value: "none", label: "All mine" },
                      { value: "divisor", label: "Split ÷" },
                      { value: "share", label: "My share" },
                    ]}
                  />
                  {s.billSplitMode !== "none" && (
                    <AmountInput
                      value={s.billSplit}
                      onChange={(e) => dispatch({ type: "set", patch: { billSplit: e.target.value } })}
                      aria-label={s.billSplitMode === "divisor" ? "Split between" : "My share"}
                      invalid={!!fieldIssue("billSplit")}
                      className="h-9 w-24"
                      suffix={s.billSplitMode === "divisor" ? "ppl" : undefined}
                    />
                  )}
                </div>
              )}
            </Field>
          </div>
          <div>
            <p className="mb-2 text-[13px] font-medium text-muted">Bill modifiers</p>
            <ModifierPills selected={s.modifierIds} onToggle={(id) => dispatch({ type: "toggleBillModifier", modifierId: id })} label="Bill modifiers" />
          </div>
          <Field label="Note">
            {(id) => <Textarea id={id} value={s.note} onChange={(e) => dispatch({ type: "set", patch: { note: e.target.value } })} placeholder="Anything worth remembering about this bill" maxLength={2000} rows={2} />}
          </Field>
        </Card>
      </div>

      {/* Totals */}
      <aside className="lg:sticky lg:top-8" aria-label="Totals">
        <Card className="p-5">
          <p className="text-[13px] font-medium text-muted">You pay</p>
          <div className="mt-1">{totals ? <Money minor={totals.effectiveMinor} currency={ccy} size="xl" /> : <span className="text-3xl font-semibold text-faint">—</span>}</div>
          {foreign && totals && (
            <p className="mt-1 text-sm text-muted">
              ≈ <Money minor={totals.effectiveBaseMinor} currency={s.baseCurrency} size="sm" /> in {workspace.base_currency}
            </p>
          )}
          {totals && (
            <dl className="mt-4 space-y-2 border-t border-hairline pt-4 text-sm">
              <Row label="Gross">
                <Money minor={totals.grossMinor} currency={ccy} size="sm" />
              </Row>
              {totals.totalDiscountMinor > 0 && (
                <Row label="Discounts">
                  <Money minor={-totals.totalDiscountMinor} currency={ccy} size="sm" tone="positive" />
                </Row>
              )}
              <Row label="Net">
                <Money minor={totals.netMinor} currency={ccy} size="sm" />
              </Row>
              {totals.effectiveMinor !== totals.netMinor && (
                <Row label="Your share">
                  <Money minor={totals.effectiveMinor} currency={ccy} size="sm" className="font-semibold" />
                </Row>
              )}
            </dl>
          )}
          {s.scan && <ScanCheck scan={s.scan} netMinor={totals?.netMinor} currency={ccy} />}
          {generalIssues.length > 0 && (
            <ul className="mt-4 space-y-1 text-[13px] text-negative" role="alert">
              {generalIssues.map((i, n) => (
                <li key={n} className="flex gap-2">
                  <AlertTriangle className="mt-0.5 size-3.5 shrink-0" />
                  {i.message}
                </li>
              ))}
            </ul>
          )}
          {attempted && issues.some((i) => i.itemIndex !== undefined) && <p className="mt-3 text-[13px] text-negative">Some items need attention (highlighted).</p>}
          <div className="mt-5 flex flex-col gap-2">
            <Button variant="primary" size="lg" className="justify-center" loading={busy} disabled={pendingRecurring} onClick={() => void save(false)}>
              {s.billId ? "Save changes" : "Save bill"}
            </Button>
            {(!s.billId || s.billStatus === "draft") && (
              <Button variant="ghost" className="justify-center" disabled={busy || pendingRecurring} onClick={() => void save(true)}>
                Save as draft
              </Button>
            )}
            {onCancel && (
              <Button variant="ghost" className="justify-center" onClick={onCancel}>
                Cancel
              </Button>
            )}
          </div>
          {bill && onDeleted && (
            <div className="mt-4 border-t border-hairline pt-4">
              <Button variant="danger" size="sm" icon={<Trash2 className="size-4" />} onClick={() => setConfirmDelete(true)}>
                Delete bill
              </Button>
            </div>
          )}
        </Card>
      </aside>

      {/* Phones: total + save always in reach above the tab bar (long receipts). */}
      <div className="fixed inset-x-0 bottom-[calc(4rem+env(safe-area-inset-bottom))] z-20 border-t border-hairline bg-bg/90 px-4 py-2.5 backdrop-blur-xl lg:hidden">
        <div className="mx-auto flex max-w-6xl items-center justify-between gap-3">
          <div className="min-w-0">
            <p className="text-[11px] text-muted">You pay</p>
            {totals ? <Money minor={totals.effectiveMinor} currency={ccy} size="lg" /> : <span className="text-lg font-semibold text-faint">—</span>}
          </div>
          <Button variant="primary" loading={busy} disabled={pendingRecurring} onClick={() => void save(false)}>
            Save
          </Button>
        </div>
      </div>

      {bill && onDeleted && (
        <Dialog
          open={confirmDelete}
          onClose={() => setConfirmDelete(false)}
          title="Delete this bill?"
          footer={
            <>
              <Button variant="ghost" onClick={() => setConfirmDelete(false)}>
                Keep
              </Button>
              <Button
                variant="danger"
                loading={remove.isPending}
                onClick={() =>
                  remove.mutate(bill.id, {
                    onSuccess: () => {
                      toast.show("Bill deleted");
                      onDeleted();
                    },
                    onError: (e) => toast.show(errorMessage(e), { tone: "error" }),
                  })
                }
              >
                Delete
              </Button>
            </>
          }
        >
          <p className="text-sm text-muted">
            “{bill.overview_display_name || bill.merchant_name}” and its {bill.attachments.length} receipt page(s) will be removed. This cannot be undone.
          </p>
        </Dialog>
      )}
    </div>
  );
}

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex items-center justify-between">
      <dt className="text-muted">{label}</dt>
      <dd>{children}</dd>
    </div>
  );
}

/** Printed receipt total vs what the lines add up to. */
function ScanCheck({ scan, netMinor, currency }: { scan: NonNullable<EditorState["scan"]>; netMinor: number | undefined; currency: string }) {
  const matches = netMinor !== undefined && netMinor === scan.rawTotalMinor;
  return (
    <div className={clsx("mt-4 rounded-xl p-3 text-[13px]", matches ? "bg-positive/10" : "bg-warning/10")} data-testid="scan-check">
      <div className="flex items-center gap-2">
        {matches ? <CheckCircle2 className="size-4 text-positive" /> : <AlertTriangle className="size-4 text-warning" />}
        <span className="font-medium">{matches ? "Matches the printed total" : "Differs from the printed total"}</span>
      </div>
      <div className="mt-1.5 flex justify-between text-muted">
        <span>Printed on receipt</span>
        <Money minor={scan.rawTotalMinor} currency={currency} size="xs" />
      </div>
      {!matches && netMinor !== undefined && (
        <div className="flex justify-between text-muted">
          <span>Difference</span>
          <Money minor={netMinor - scan.rawTotalMinor} currency={currency} size="xs" signed />
        </div>
      )}
      {scan.warnings.length > 0 && (
        <ul className="mt-2 list-disc space-y-0.5 pl-4 text-xs text-muted">
          {scan.warnings.map((w, i) => (
            <li key={i}>{w}</li>
          ))}
        </ul>
      )}
    </div>
  );
}
