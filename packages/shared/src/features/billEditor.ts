import type { FolioApiError } from "../api/errors";
import { computeBill, type BillCalcInput, type BillTotals } from "../math/accounting";
import { isSupportedCurrency } from "../math/currency";
import { FolioMathError, isFolioMathError } from "../math/errors";
import { DIVISOR_SCALE, QUANTITY_SCALE, formatDivisor, formatQuantity, parseDivisor, parseFixed, parseQuantity, parseRate } from "../math/fixed";
import { formatMinorForInput, localeFormat, parseUserAmount } from "../math/format";
import { isValidDate, isValidMonth } from "../math/period";
import type { Bill, BillInput, BillItemInput, Mapping, ScanResult } from "../schemas";

/**
 * Bill editor state machine shared by web and mobile. Every amount the user
 * types is kept as raw text (so "12," while typing is fine) and parsed in the
 * user's number locale only for the live preview and on save.
 */

export type SplitMode = "none" | "divisor" | "share";
export type CategorySource = "mapping" | "model_suggestion" | "user" | "none";

export interface EditorItem {
  key: string;
  rawName: string;
  displayName: string;
  categoryId: string | null;
  categorySource: CategorySource;
  quantity: string;
  gross: string;
  discount: string;
  splitMode: SplitMode;
  split: string; // divisor ("2", "2,5") or share amount ("4,99")
  modifierIds: string[];
  /** Mapping history from a scan (default + chips); undefined = look up on demand. */
  suggestions?: { defaultMapping: Mapping | null; alternatives: Mapping[] } | undefined;
  /** True once the user edited the name (suggestions must be refetched). */
  nameEdited: boolean;
  confidence?: number | undefined;
}

export interface ScanCheck {
  rawTotalMinor: number;
  computedTotalMinor: number;
  totalMatches: boolean;
  warnings: string[];
}

export interface EditorState {
  billId: string | null;
  billStatus: "draft" | "confirmed" | "pending_recurring";
  saveAsDraft: boolean;
  locale: string;
  baseCurrency: string;
  merchant: string;
  overviewName: string;
  overviewCategoryId: string | null;
  note: string;
  transactionDate: string;
  accountingMonth: string | null;
  currency: string;
  exchangeRate: string; // wire decimal; "1" for the base currency
  billDiscount: string;
  gross: string; // un-itemized bills only
  billSplitMode: SplitMode;
  billSplit: string;
  modifierIds: string[];
  attachmentIds: string[];
  items: EditorItem[];
  scan: ScanCheck | null;
}

let seq = 0;
const newKey = () => `item-${++seq}`;

export function emptyItem(patch: Partial<EditorItem> = {}): EditorItem {
  return {
    key: newKey(), rawName: "", displayName: "", categoryId: null, categorySource: "none", quantity: "1", gross: "", discount: "",
    splitMode: "none", split: "", modifierIds: [], nameEdited: false, ...patch,
  };
}

export function emptyEditor(o: { baseCurrency: string; locale: string; today: string }): EditorState {
  return {
    billId: null, billStatus: "confirmed", saveAsDraft: false, locale: o.locale, baseCurrency: o.baseCurrency, merchant: "",
    overviewName: "", overviewCategoryId: null, note: "", transactionDate: o.today, accountingMonth: null, currency: o.baseCurrency,
    exchangeRate: "1", billDiscount: "", gross: "", billSplitMode: "none", billSplit: "", modifierIds: [], attachmentIds: [],
    items: [], scan: null,
  };
}

const money = (minor: number | null | undefined, ccy: string, locale: string) =>
  minor == null || minor === 0 ? "" : formatMinorForInput(minor, ccy, locale);

/** A wire decimal ("1.5") as the user types it in their locale ("1,5" / "1.5"). */
const userDecimal = (wire: string | null | undefined, locale: string) => {
  if (!wire) return "";
  return localeFormat(locale).decimal === "," ? wire.replace(".", ",") : wire;
};

/** Edit an existing bill. */
export function editorFromBill(b: Bill, locale: string): EditorState {
  const share = b.my_share_amount_minor;
  return {
    ...emptyEditor({ baseCurrency: b.base_currency, locale, today: b.transaction_date }),
    billId: b.id,
    billStatus: b.status,
    saveAsDraft: b.status === "draft",
    merchant: b.merchant_name,
    overviewName: b.overview_display_name ?? "",
    overviewCategoryId: b.overview_category_id,
    note: b.note ?? "",
    transactionDate: b.transaction_date,
    accountingMonth: b.accounting_month !== b.transaction_date.slice(0, 7) ? b.accounting_month : null,
    currency: b.currency_code,
    exchangeRate: b.exchange_rate,
    billDiscount: money(b.bill_discount_minor, b.currency_code, locale),
    gross: b.items.length === 0 ? money(b.gross_amount_minor, b.currency_code, locale) || "0" : "",
    billSplitMode: b.split_divisor ? "divisor" : share != null ? "share" : "none",
    billSplit: b.split_divisor ? userDecimal(b.split_divisor, locale) : share != null ? money(share, b.currency_code, locale) || "0" : "",
    modifierIds: [...b.modifier_ids],
    attachmentIds: b.attachments.map((a) => a.id),
    items: b.items.map((it) =>
      emptyItem({
        rawName: it.raw_name,
        displayName: it.display_name ?? "",
        categoryId: it.category_id,
        categorySource: "user",
        quantity: userDecimal(it.quantity, locale),
        gross: money(it.gross_amount_minor, b.currency_code, locale) || "0",
        discount: money(it.discount_amount_minor, b.currency_code, locale),
        splitMode: it.split_divisor ? "divisor" : it.my_share_amount_minor != null ? "share" : "none",
        split: it.split_divisor ? userDecimal(it.split_divisor, locale) : it.my_share_amount_minor != null ? money(it.my_share_amount_minor, b.currency_code, locale) || "0" : "",
        modifierIds: [...it.modifier_ids],
      }),
    ),
  };
}

/** Prefill from an OCR scan result (the server's enriched bill_draft). */
export function editorFromScan(r: ScanResult, o: { baseCurrency: string; locale: string; today: string }): EditorState {
  const s = emptyEditor(o);
  const ccy = r.bill_draft.currency_code;
  return {
    ...s,
    merchant: r.bill_draft.merchant_name,
    transactionDate: r.bill_draft.transaction_date ?? o.today,
    currency: ccy,
    exchangeRate: ccy === o.baseCurrency ? "1" : "",
    billDiscount: money(r.bill_draft.bill_discount_minor, ccy, o.locale),
    attachmentIds: [...r.bill_draft.attachment_ids],
    scan: { rawTotalMinor: r.raw_total_minor, computedTotalMinor: r.computed_total_minor, totalMatches: r.total_matches, warnings: [...r.warnings] },
    items: r.items.map((it) =>
      emptyItem({
        rawName: it.raw_name,
        displayName: it.display_name ?? "",
        categoryId: it.category_id,
        categorySource: it.category_source,
        quantity: userDecimal(it.quantity, o.locale),
        gross: money(it.gross_amount_minor, ccy, o.locale) || "0",
        discount: money(it.discount_amount_minor, ccy, o.locale),
        modifierIds: [...it.modifier_ids],
        suggestions: { defaultMapping: it.default_mapping, alternatives: it.alternative_mappings },
        confidence: it.confidence,
      }),
    ),
  };
}

export type EditorAction =
  | { type: "load"; state: EditorState }
  | { type: "set"; patch: Partial<Omit<EditorState, "items">> }
  | { type: "addItem"; item?: Partial<EditorItem> }
  | { type: "removeItem"; key: string }
  | { type: "moveItem"; key: string; delta: -1 | 1 }
  | { type: "updateItem"; key: string; patch: Partial<EditorItem> }
  | { type: "renameItem"; key: string; rawName: string }
  | { type: "applyMapping"; key: string; mapping: Mapping }
  | { type: "setItemCategory"; key: string; categoryId: string | null }
  | { type: "toggleItemModifier"; key: string; modifierId: string }
  | { type: "toggleBillModifier"; modifierId: string };

const toggle = (list: readonly string[], id: string) => (list.includes(id) ? list.filter((x) => x !== id) : [...list, id]);

export function editorReducer(state: EditorState, a: EditorAction): EditorState {
  const items = (fn: (it: EditorItem) => EditorItem) => ({ ...state, items: state.items.map((it) => (it.key === ("key" in a ? a.key : "") ? fn(it) : it)) });
  switch (a.type) {
    case "load":
      return a.state;
    case "set": {
      const next = { ...state, ...a.patch };
      if (a.patch.currency !== undefined && a.patch.currency === state.baseCurrency) next.exchangeRate = "1";
      return next;
    }
    case "addItem":
      return { ...state, items: [...state.items, emptyItem(a.item)] };
    case "removeItem":
      return { ...state, items: state.items.filter((it) => it.key !== a.key) };
    case "moveItem": {
      const i = state.items.findIndex((it) => it.key === a.key);
      const j = i + a.delta;
      if (i < 0 || j < 0 || j >= state.items.length) return state;
      const next = [...state.items];
      [next[i], next[j]] = [next[j]!, next[i]!];
      return { ...state, items: next };
    }
    case "updateItem":
      return items((it) => ({ ...it, ...a.patch }));
    case "renameItem":
      return items((it) => ({ ...it, rawName: a.rawName, nameEdited: true, suggestions: undefined }));
    case "applyMapping":
      // A chip switches category, modifiers and display name together.
      return items((it) => ({ ...it, categoryId: a.mapping.category_id, modifierIds: [...a.mapping.modifier_ids], displayName: a.mapping.display_name ?? it.displayName, categorySource: "mapping" }));
    case "setItemCategory":
      return items((it) => ({ ...it, categoryId: a.categoryId, categorySource: a.categoryId ? "user" : "none" }));
    case "toggleItemModifier":
      return items((it) => ({ ...it, modifierIds: toggle(it.modifierIds, a.modifierId) }));
    case "toggleBillModifier":
      return { ...state, modifierIds: toggle(state.modifierIds, a.modifierId) };
  }
}

/** A problem attributable to a field or a line. */
export interface EditorIssue {
  field?: "merchant" | "transactionDate" | "accountingMonth" | "currency" | "exchangeRate" | "billDiscount" | "gross" | "billSplit" | "overviewCategory" | "items";
  itemIndex?: number;
  itemField?: "rawName" | "category" | "quantity" | "gross" | "discount" | "split";
  code: string;
  message: string;
}

class IssueError extends Error {
  constructor(readonly issue: EditorIssue) {
    super(issue.message);
  }
}

function parseAmount(text: string, s: EditorState, issue: Omit<EditorIssue, "code" | "message">, required: boolean): number {
  const t = text.trim();
  if (t === "") {
    if (required) throw new IssueError({ ...issue, code: "required", message: "Enter an amount" });
    return 0;
  }
  try {
    return parseUserAmount(t, s.currency, s.locale);
  } catch (e) {
    throw new IssueError({ ...issue, code: isFolioMathError(e) ? e.code : "invalid", message: `"${t}" is not a valid amount` });
  }
}

function parseDecimalField(text: string, scale: number, issue: Omit<EditorIssue, "code" | "message">): string {
  try {
    const v = parseFixed(text.trim().replace(",", "."), scale);
    return scale === DIVISOR_SCALE ? formatDivisor(v) : formatQuantity(v);
  } catch {
    throw new IssueError({ ...issue, code: "invalid_decimal", message: `"${text.trim()}" is not a valid number` });
  }
}

function effectiveRate(s: EditorState): string {
  if (s.currency === s.baseCurrency) return "1";
  try {
    parseRate(s.exchangeRate.trim().replace(",", "."));
  } catch {
    throw new IssueError({ field: "exchangeRate", code: "invalid_rate", message: "Enter the exchange rate" });
  }
  return s.exchangeRate.trim().replace(",", ".");
}

/** Builds the calculator input (throws IssueError on unparseable fields). */
function calcInput(s: EditorState): BillCalcInput {
  if (!isSupportedCurrency(s.currency)) throw new IssueError({ field: "currency", code: "unknown_currency", message: "Choose a currency" });
  const input: BillCalcInput = {
    currencyCode: s.currency,
    baseCurrency: s.baseCurrency,
    exchangeRate: effectiveRate(s),
    billDiscountMinor: parseAmount(s.billDiscount, s, { field: "billDiscount" }, false),
    items: s.items.map((it, i) => ({
      grossMinor: parseAmount(it.gross, s, { itemIndex: i, itemField: "gross" }, true),
      discountMinor: parseAmount(it.discount, s, { itemIndex: i, itemField: "discount" }, false),
      splitDivisor: it.splitMode === "divisor" ? parseDecimalField(it.split, DIVISOR_SCALE, { itemIndex: i, itemField: "split" }) : null,
      myShareMinor: it.splitMode === "share" ? parseAmount(it.split, s, { itemIndex: i, itemField: "split" }, true) : null,
    })),
  };
  if (s.items.length === 0) input.grossMinor = parseAmount(s.gross, s, { field: "gross" }, true);
  if (s.billSplitMode === "divisor") input.splitDivisor = parseDecimalField(s.billSplit, DIVISOR_SCALE, { field: "billSplit" });
  if (s.billSplitMode === "share") input.myShareMinor = parseAmount(s.billSplit, s, { field: "billSplit" }, true);
  return input;
}

const mathIssue = (e: FolioMathError): EditorIssue => {
  const itemIndex = e.itemIndex;
  const itemField: EditorIssue["itemField"] = e.code === "discount_exceeds_base" || e.code === "negative_discount" ? "discount" : e.code === "invalid_divisor" || e.code === "share_out_of_range" || e.code === "split_and_share" ? "split" : "gross";
  if (itemIndex !== undefined) return { itemIndex, itemField, code: e.code, message: friendly(e) };
  const field: EditorIssue["field"] = e.code === "discount_exceeds_base" || e.code === "negative_discount" ? "billDiscount" : e.code === "mixed_split_levels" || e.code === "invalid_divisor" || e.code === "share_out_of_range" ? "billSplit" : e.code === "invalid_rate" ? "exchangeRate" : "items";
  return { field, code: e.code, message: friendly(e) };
};

function friendly(e: FolioMathError): string {
  switch (e.code) {
    case "discount_exceeds_base":
      return "The discount is larger than the amount it applies to";
    case "negative_discount":
      return "Discounts cannot be negative";
    case "invalid_divisor":
      return "Split by at least 1";
    case "share_out_of_range":
      return "Your share must be between 0 and the line amount";
    case "mixed_split_levels":
      return "Split either the whole bill or single lines, not both";
    case "split_and_share":
      return "Choose either a split divisor or an exact share";
    case "amount_out_of_range":
      return "This amount is too large";
    default:
      return e.message;
  }
}

export type PreviewResult = { ok: true; totals: BillTotals } | { ok: false; issue: EditorIssue };

/** Live preview: exactly the totals the server will store (Go-parity math). */
export function previewEditor(s: EditorState): PreviewResult {
  try {
    return { ok: true, totals: computeBill(calcInput(s)) };
  } catch (e) {
    if (e instanceof IssueError) return { ok: false, issue: e.issue };
    if (e instanceof FolioMathError) return { ok: false, issue: mathIssue(e) };
    throw e;
  }
}

export type SaveResult = { ok: true; body: BillInput } | { ok: false; issues: EditorIssue[] };

/** Validates and converts the editor into a POST/PATCH /bills body. */
export function toBillInput(s: EditorState): SaveResult {
  const issues: EditorIssue[] = [];
  if (!s.merchant.trim()) issues.push({ field: "merchant", code: "required", message: "Enter the shop or merchant" });
  if (!isValidDate(s.transactionDate)) issues.push({ field: "transactionDate", code: "invalid_date", message: "Choose the purchase date" });
  if (s.accountingMonth && !isValidMonth(s.accountingMonth)) issues.push({ field: "accountingMonth", code: "invalid_month", message: "Invalid accounting month" });
  if (s.items.length === 0 && !s.overviewCategoryId) issues.push({ field: "overviewCategory", code: "required", message: "Choose a category" });
  if (s.overviewName.trim() && !s.overviewCategoryId) issues.push({ field: "overviewCategory", code: "required", message: "An overview name needs a category" });
  s.items.forEach((it, i) => {
    if (!it.rawName.trim()) issues.push({ itemIndex: i, itemField: "rawName", code: "required", message: "Name this line" });
    if (!it.categoryId) issues.push({ itemIndex: i, itemField: "category", code: "required", message: "Choose a category" });
    if (it.quantity.trim() && !validQuantity(it.quantity)) issues.push({ itemIndex: i, itemField: "quantity", code: "invalid_decimal", message: `"${it.quantity.trim()}" is not a valid quantity (use a number above 0)` });
  });
  const preview = previewEditor(s);
  if (!preview.ok) issues.push(preview.issue);
  if (issues.length > 0) return { ok: false, issues };
  try {
    return { ok: true, body: buildBody(s) };
  } catch (e) {
    // Defensive: toBillInput is called during render and must never throw.
    if (e instanceof IssueError) return { ok: false, issues: [e.issue] };
    if (e instanceof FolioMathError) return { ok: false, issues: [mathIssue(e)] };
    throw e;
  }
}

function buildBody(s: EditorState): BillInput {
  const calc = calcInput(s);
  const body: BillInput = {
    merchant_name: s.merchant.trim(),
    transaction_date: s.transactionDate,
    accounting_month: s.accountingMonth || null,
    currency_code: s.currency,
    // Always explicit: the saved totals must equal the preview the user saw.
    exchange_rate: calc.exchangeRate,
    overview_display_name: s.overviewName.trim() || null,
    overview_category_id: s.overviewCategoryId,
    note: s.note.trim() || null,
    bill_discount_minor: calc.billDiscountMinor ?? 0,
    split_divisor: calc.splitDivisor ?? null,
    my_share_amount_minor: calc.myShareMinor ?? null,
    modifier_ids: [...s.modifierIds],
    attachment_ids: [...s.attachmentIds],
    status: s.saveAsDraft ? "draft" : "confirmed",
  };
  if (s.items.length === 0) {
    body.gross_amount_minor = calc.grossMinor ?? 0;
  } else {
    body.items = s.items.map((it, i): BillItemInput => {
      const c = calc.items![i]!;
      return {
        raw_name: it.rawName.trim(),
        display_name: it.displayName.trim() || null,
        category_id: it.categoryId!,
        quantity: it.quantity.trim() ? parseDecimalField(it.quantity, QUANTITY_SCALE, { itemIndex: i, itemField: "quantity" }) : "1",
        gross_amount_minor: c.grossMinor,
        discount_amount_minor: c.discountMinor ?? 0,
        split_divisor: c.splitDivisor ?? null,
        my_share_amount_minor: c.myShareMinor ?? null,
        modifier_ids: [...it.modifierIds],
      };
    });
  }
  return body;
}

/** Maps a server error (e.g. 422 with details.item_index) onto the editor. */
export function issueFromApiError(e: FolioApiError): EditorIssue {
  const idx = e.itemIndex;
  const message = e.message.replace(/^item \d+: /, "").replace(/^accounting: /, "");
  const text = message.charAt(0).toUpperCase() + message.slice(1);
  return idx !== undefined ? { itemIndex: idx, code: e.code, message: text } : { code: e.code, message: text };
}

/** Quantity and divisor parsing exposed for inputs that validate on blur. */
export const validQuantity = (text: string) => {
  try {
    return parseQuantity(text.trim().replace(",", ".")) > 0n; // the API requires a positive quantity
  } catch {
    return false;
  }
};
export const validDivisor = (text: string) => {
  try {
    return parseDivisor(text.trim().replace(",", ".")) >= 100n;
  } catch {
    return false;
  }
};
