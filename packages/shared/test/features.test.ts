import { describe, expect, it } from "vitest";

import {
  allNodeIds,
  categoryOptions,
  defaultExpanded,
  editorFromBill,
  editorFromScan,
  editorReducer,
  emptyEditor,
  flattenLedger,
  foldText,
  issueFromApiError,
  previewEditor,
  quickAccumulators,
  quickBillInput,
  searchCategories,
  toBillInput,
  toggleExpanded,
  type EditorState,
} from "../src/features";
import { FolioApiError } from "../src/api";
import { BillInputSchema, BillSchema, CategoriesSchema, LedgerSchema, ScanJobSchema } from "../src/schemas";
import { fixture } from "./helpers";

const bill = BillSchema.parse(fixture("bill_items_split"));
const overviewBill = BillSchema.parse(fixture("bill_overview_split"));
const scan = ScanJobSchema.parse(fixture("scan_completed")).result!;
const cats = CategoriesSchema.parse(fixture("categories"));
const ledger = LedgerSchema.parse(fixture("ledger"));

describe("bill editor", () => {
  it("round-trips a saved bill: the preview reproduces the server's stored totals", () => {
    for (const b of [bill, overviewBill]) {
      for (const locale of ["de-DE", "en-US", "en-DE"]) {
        const s = editorFromBill(b, locale);
        const p = previewEditor(s);
        if (!p.ok) throw new Error(JSON.stringify(p.issue));
        expect(p.totals.effectiveMinor).toBe(b.effective_amount_minor);
        expect(p.totals.effectiveBaseMinor).toBe(b.effective_base_amount_minor);
        expect(p.totals.totalDiscountMinor).toBe(b.total_discount_minor);
        p.totals.items.forEach((it, i) => expect(it.effectiveBaseMinor).toBe(b.items[i]!.effective_base_amount_minor));
        const saved = toBillInput(s);
        if (!saved.ok) throw new Error(JSON.stringify(saved.issues));
        expect(BillInputSchema.safeParse(saved.body).success).toBe(true);
        expect(saved.body.exchange_rate).toBe(b.exchange_rate);
        expect(saved.body.items?.map((i) => [i.gross_amount_minor, i.discount_amount_minor, i.split_divisor, i.my_share_amount_minor])).toEqual(
          b.items.map((i) => [i.gross_amount_minor, i.discount_amount_minor, i.split_divisor, i.my_share_amount_minor]),
        );
      }
    }
  });

  it("prefills from a scan draft with mapping chips and the printed-total check", () => {
    const s = editorFromScan(scan, { baseCurrency: "EUR", locale: "de-DE", today: "2026-12-01" });
    expect(s.items).toHaveLength(scan.items.length);
    expect(s.items[1]!.gross).toBe("4,49");
    expect(s.items[1]!.discount).toBe("0,50");
    expect(s.items[2]!.quantity).toBe("0,455");
    expect(s.items[0]!.suggestions?.alternatives).toBeDefined();
    expect(s.scan?.totalMatches).toBe(scan.total_matches);
    const p = previewEditor(s);
    expect(p.ok && p.totals.netMinor).toBe(scan.computed_total_minor);
  });

  it("applies a mapping chip: category, modifiers and display name switch together", () => {
    let s = editorFromScan(scan, { baseCurrency: "EUR", locale: "de-DE", today: "2026-12-01" });
    const key = s.items[0]!.key;
    const mapping = { id: "m", category_id: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", modifier_ids: ["bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"], display_name: "Spinach", normalized_merchant: "penny", merchant_match: true, use_count: 2, last_used_at: "2026-11-01T10:00:00Z" };
    s = editorReducer(s, { type: "applyMapping", key, mapping });
    expect(s.items[0]).toMatchObject({ categoryId: mapping.category_id, modifierIds: mapping.modifier_ids, displayName: "Spinach", categorySource: "mapping" });
    s = editorReducer(s, { type: "renameItem", key, rawName: "Spinat TK" });
    expect(s.items[0]).toMatchObject({ nameEdited: true, suggestions: undefined });
  });

  it("reports issues on the right field or line", () => {
    const base = emptyEditor({ baseCurrency: "EUR", locale: "de-DE", today: "2026-12-01" });
    let s: EditorState = editorReducer(base, { type: "addItem", item: { rawName: "Milch", gross: "1,19", categoryId: "c1" } });
    s = editorReducer(s, { type: "addItem", item: { rawName: "Melone", gross: "4,49", discount: "5,00", categoryId: "c1" } });
    let r = toBillInput(s);
    expect(r.ok).toBe(false);
    if (!r.ok) {
      expect(r.issues.find((i) => i.field === "merchant")).toBeDefined();
      expect(r.issues.find((i) => i.itemIndex === 1 && i.itemField === "discount")?.code).toBe("discount_exceeds_base");
    }
    s = editorReducer(s, { type: "set", patch: { merchant: "Penny" } });
    s = editorReducer(s, { type: "updateItem", key: s.items[1]!.key, patch: { discount: "0,5" } });
    r = toBillInput(s);
    expect(r.ok && r.body.items?.map((i) => i.discount_amount_minor)).toEqual([0, 50]);
    // German typo protection: "1,999" is not silently 1.999,00 €.
    s = editorReducer(s, { type: "updateItem", key: s.items[0]!.key, patch: { gross: "1,999" } });
    const p = previewEditor(s);
    expect(!p.ok && p.issue).toMatchObject({ itemIndex: 0, itemField: "gross" });
  });

  it("un-itemized bills need a category; foreign currency needs a rate; splits validate", () => {
    let s = editorReducer(emptyEditor({ baseCurrency: "EUR", locale: "en-GB", today: "2026-12-01" }), { type: "set", patch: { merchant: "Rent", gross: "1,050.00" } });
    let r = toBillInput(s);
    expect(!r.ok && r.issues.map((i) => i.field)).toEqual(["overviewCategory"]);
    s = editorReducer(s, { type: "set", patch: { overviewCategoryId: "c1", billSplitMode: "divisor", billSplit: "2" } });
    r = toBillInput(s);
    expect(r.ok && [r.body.gross_amount_minor, r.body.split_divisor, r.body.exchange_rate]).toEqual([105000, "2", "1"]);
    s = editorReducer(s, { type: "set", patch: { currency: "USD", exchangeRate: "" } });
    expect(previewEditor(s)).toMatchObject({ ok: false, issue: { field: "exchangeRate" } });
    s = editorReducer(s, { type: "set", patch: { exchangeRate: "0.92345678" } });
    const p = previewEditor(s);
    expect(p.ok && p.totals.effectiveBaseMinor).toBe(48481); // 525.00 USD * 0.92345678
    s = editorReducer(s, { type: "set", patch: { currency: "EUR" } });
    expect(s.exchangeRate).toBe("1");
  });

  it("maps a 422 item_index from the server onto the line", () => {
    const body = fixture("error_validation") as { error: { code: string; message: string; details: Record<string, unknown> } };
    const e = new FolioApiError(422, body.error.code, body.error.message, body.error.details);
    expect(issueFromApiError(e)).toEqual({ itemIndex: 0, code: "validation_failed", message: "Discount exceeds the amount it applies to" });
  });
});

describe("ledger tree", () => {
  it("flattens with collapse state and capped indent", () => {
    const collapsed = flattenLedger(ledger.umbrellas, new Set());
    expect(collapsed.every((r) => r.kind === "node" && r.depth === 0)).toBe(true);
    const all = flattenLedger(ledger.umbrellas, allNodeIds(ledger.umbrellas), 2);
    expect(all.some((r) => r.kind === "entry")).toBe(true);
    expect(Math.max(...all.map((r) => r.indent))).toBeLessThanOrEqual(2);
    const total = all.filter((r) => r.kind === "node" && r.depth === 0).reduce((s, r) => s + (r.kind === "node" ? r.node.total_minor : 0), 0);
    expect(total).toBe(ledger.totals.total_minor);
    const first = ledger.umbrellas[0]!.category_id;
    expect(toggleExpanded(defaultExpanded(ledger.umbrellas), first).has(first)).toBe(false);
  });
});

describe("category search", () => {
  const opts = categoryOptions(cats.categories);
  it("builds full paths in tree order", () => {
    const fruits = opts.find((o) => o.name === "Fruits")!;
    expect(fruits.label).toBe("Essentials › Food › Fruits");
    expect(opts.indexOf(opts.find((o) => o.name === "Essentials")!)).toBeLessThan(opts.indexOf(fruits));
  });
  it("ranks name matches, matches paths and folds umlauts", () => {
    expect(searchCategories(opts, "frui")[0]!.name).toBe("Fruits");
    expect(searchCategories(opts, "ess food").map((o) => o.name)).toContain("Food");
    expect(searchCategories(opts, "phone").map((o) => o.name)).toContain("Phone & Internet");
    expect(foldText("Müller Straße")).toBe("muller strasse");
    expect(searchCategories(opts, "zzzz")).toEqual([]);
  });
});

describe("quick accumulators", () => {
  it("offers a one-tap repeat of the last amount", () => {
    const q = quickAccumulators(ledger);
    expect(q[0]).toMatchObject({ merchantName: "Laundry", lastAmountMinor: 300, count: 2 });
    expect(quickBillInput(q[0]!, "2026-12-14")).toEqual({ merchant_name: "Laundry", transaction_date: "2026-12-14", overview_category_id: q[0]!.categoryId, gross_amount_minor: 300 });
  });
});

describe("bill editor never throws", () => {
  it("reports an invalid quantity as a line issue instead of throwing", () => {
    let s = editorReducer(emptyEditor({ baseCurrency: "EUR", locale: "de-DE", today: "2026-12-01" }), { type: "set", patch: { merchant: "Penny" } });
    s = editorReducer(s, { type: "addItem", item: { rawName: "Melone", gross: "4,49", categoryId: "c1", quantity: "abc" } });
    s = editorReducer(s, { type: "addItem", item: { rawName: "Milch", gross: "1,19", categoryId: "c1", quantity: "0," } });
    let r: ReturnType<typeof toBillInput> | undefined;
    expect(() => (r = toBillInput(s))).not.toThrow();
    expect(r!.ok).toBe(false);
    if (!r!.ok) expect(r!.issues.filter((i) => i.itemField === "quantity").map((i) => i.itemIndex)).toEqual([0, 1]);
  });

  it("shows decimals in the locale's own separator (de-CH uses '.')", () => {
    const ch = editorFromBill(bill, "de-CH");
    const de = editorFromBill(bill, "de-DE");
    expect(ch.items[1]!.quantity).toBe("1.5");
    expect(de.items[1]!.quantity).toBe("1,5");
  });
});
