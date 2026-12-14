import { computeBill } from "@folio/shared/math";
import { screen, userEvent, waitFor, within } from "@testing-library/react-native";

import Analytics from "../src/features/analytics/Analytics";
import Dashboard from "../src/features/dashboard/Dashboard";
import { BillEditor } from "../src/features/editor/BillEditor";
import Ledger from "../src/features/ledger/Ledger";
import Settings from "../src/features/settings/Settings";
import { editorFromBill } from "@folio/shared/features";
import { calls, fakeApi, fixture, renderScreen, WS } from "./harness";
import { mockRouter } from "./router-mock";

const user = () => userEvent.setup();
type Bill = Parameters<typeof editorFromBill>[0];
const bill = fixture<Bill>("bill_items_split");

describe("Pulse dashboard", () => {
  it("shows Total with the month-over-month delta", async () => {
    await renderScreen(<Dashboard />);
    await waitFor(() => expect(screen.getByTestId("total").props.accessibilityLabel).toBe("33,12 €"));
    expect(screen.getAllByText(/vs last month/).length).toBeGreaterThan(0);
  });

  it("confirms a pending recurring bill with one tap", async () => {
    const tid = fixture<{ bills: { recurring_template_id: string }[] }>("recurring_pending").bills[0]!.recurring_template_id;
    const api = fakeApi({ [`POST {W}/recurring/${tid}/confirm`]: () => ({ json: fixture("recurring_confirmed") }) });
    await renderScreen(<Dashboard />, { api });
    await user().press(await screen.findByLabelText("Confirm Vonovia"));
    await screen.findByText(/Vonovia confirmed/);
    expect(calls(api, "POST", /\/confirm$/)[0]!.body).toMatchObject({ month: expect.stringMatching(/^\d{4}-\d{2}$/) });
  });

  it("repeats an accumulator with one tap", async () => {
    const api = fakeApi({ "POST {W}/bills": () => ({ status: 201, json: fixture("bill_overview_split") }) });
    await renderScreen(<Dashboard />, { api });
    await user().press(await screen.findByLabelText(/^Add Laundry/));
    await waitFor(() => expect(calls(api, "POST", /\/bills$/)[0]?.body).toMatchObject({ merchant_name: "Laundry", gross_amount_minor: 300 }));
  });
});

describe("Monthly ledger", () => {
  it("expands the tree to any depth and reconciles a bill", async () => {
    const api = fakeApi({ "POST {W}/bills/[^/]+/reconcile": () => ({ json: { ...fixture<Record<string, unknown>>("bill_overview_split"), is_reconciled: true } }) });
    await renderScreen(<Ledger />, { api });
    expect(await screen.findByLabelText("Collapse Essentials")).toBeTruthy();
    expect(screen.queryByText("Wassermelone")).toBeNull();
    await user().press(screen.getByLabelText("Expand all"));
    expect(screen.getByText("Wassermelone")).toBeTruthy();
    await user().press(screen.getByLabelText("Reconciled: TK-Maxx Clothes"));
    await waitFor(() => expect(calls(api, "POST", /\/reconcile$/)[0]?.body).toEqual({ reconciled: true }));
  });

  it("expands an overview row into its items", async () => {
    await renderScreen(<Ledger />);
    await user().press(await screen.findByLabelText("Expand Clothes"));
    await user().press(screen.getByLabelText("Show items of TK-Maxx Clothes"));
    const items = await screen.findByLabelText("Bill items");
    for (const it of fixture<{ items: { raw_name: string; display_name: string | null }[] }>("bill_overview_split").items) expect(within(items).getByText(new RegExp(it.display_name || it.raw_name))).toBeTruthy();
  });
});

describe("Bill editor", () => {
  const initial = () => editorFromBill(bill, "en-DE");

  it("previews exactly what the server stored and recomputes live (keypad '.' maps to ',')", async () => {
    await renderScreen(<BillEditor initial={initial()} attachments={[]} bill={bill} onSaved={jest.fn()} />);
    expect(screen.getByTestId("you-pay").props.accessibilityLabel).toBe("2,30 $");
    const amount = screen.getByLabelText("Item 2 amount");
    await user().clear(amount);
    await user().type(amount, "5.49"); // a US-region keypad types "."
    expect(amount.props.value).toBe("5,49");
    const t = computeBill({ currencyCode: "USD", baseCurrency: "EUR", exchangeRate: bill.exchange_rate, billDiscountMinor: bill.bill_discount_minor, items: bill.items.map((it, i) => ({ grossMinor: i === 1 ? 549 : it.gross_amount_minor, discountMinor: it.discount_amount_minor, splitDivisor: it.split_divisor, myShareMinor: it.my_share_amount_minor })) });
    expect(screen.getByTestId("you-pay").props.accessibilityLabel).toBe(`${String(t.effectiveMinor).replace(/(\d{2})$/, ",$1")} $`);
  });

  it("highlights the line a 422 item_index points at", async () => {
    const api = fakeApi({ [`PATCH {W}/bills/${bill.id}`]: () => ({ status: 422, json: fixture("error_validation") }) });
    await renderScreen(<BillEditor initial={initial()} attachments={[]} bill={bill} onSaved={jest.fn()} />, { api });
    await user().press(screen.getByLabelText("Save changes"));
    await waitFor(() => expect(within(screen.getByLabelText("Item 1")).getByText("Discount exceeds the amount it applies to")).toBeTruthy());
  });

  it("an invalid quantity is flagged on its line and never crashes", async () => {
    const api = fakeApi();
    await renderScreen(<BillEditor initial={initial()} attachments={[]} bill={bill} onSaved={jest.fn()} />, { api });
    const qty = screen.getByLabelText("Item 2 quantity");
    await user().clear(qty);
    await user().type(qty, "abc");
    await user().press(screen.getByLabelText("Save changes"));
    expect(within(screen.getByLabelText("Item 2")).getByText(/not a valid quantity/)).toBeTruthy();
    expect(calls(api, "PATCH", /\/bills\//)).toHaveLength(0);
  });

  it("saves with an explicit exchange rate", async () => {
    const onSaved = jest.fn();
    const api = fakeApi({ [`PATCH {W}/bills/${bill.id}`]: () => ({ json: bill }) });
    await renderScreen(<BillEditor initial={initial()} attachments={[]} bill={bill} onSaved={onSaved} />, { api });
    await user().press(screen.getByLabelText("Save changes"));
    await waitFor(() => expect(onSaved).toHaveBeenCalled());
    expect(calls(api, "PATCH", /\/bills\//)[0]!.body).toMatchObject({ exchange_rate: "0.92345678", currency_code: "USD" });
  });

  it("creates a sub-category inline from the picker", async () => {
    const created = fixture<{ parent_id: string; name: string }>("category_created");
    const api = fakeApi({ "POST {W}/categories": () => ({ status: 201, json: created }) });
    await renderScreen(<BillEditor initial={initial()} attachments={[]} bill={bill} onSaved={jest.fn()} />, { api });
    await user().press(screen.getByLabelText(/^Item 2 category/));
    await user().press(screen.getByLabelText("New sub-category in Fruits"));
    await user().type(screen.getByLabelText("New category name in Fruits"), "W-Melon");
    await user().press(screen.getByLabelText("Add"));
    await waitFor(() => expect(calls(api, "POST", /\/categories$/)[0]?.body).toEqual({ parent_id: created.parent_id, name: "W-Melon" }));
  });
});

describe("Insights", () => {
  it("drills down the hierarchy with a breadcrumb", async () => {
    await renderScreen(<Analytics />);
    await user().press(await screen.findByLabelText("Drill into Misc"));
    const crumbs = screen.getByLabelText("Breadcrumb");
    expect(within(crumbs).getByText("Misc")).toBeTruthy();
    expect(screen.getByLabelText("Clothes")).toBeTruthy();
  });
});

describe("Settings & GDPR", () => {
  it("erases the account only after typing DELETE", async () => {
    const api = fakeApi({ "DELETE /api/v1/me": () => ({ json: fixture("erasure_report") }) });
    const { auth } = await renderScreen(<Settings />, { api });
    await user().press(screen.getByLabelText("Delete account…"));
    const go = screen.getByLabelText("Delete forever");
    expect(go.props.accessibilityState?.disabled).toBe(true);
    await user().type(screen.getByLabelText("Type DELETE to confirm"), "DELETE");
    await user().press(screen.getByLabelText("Delete forever"));
    await waitFor(() => expect(auth.forget).toHaveBeenCalled());
    expect(calls(api, "DELETE", /\/me$/)).toHaveLength(1);
    expect(mockRouter.replace).toHaveBeenCalledWith("/sign-in");
  });
});

void WS;
