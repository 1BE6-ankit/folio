import { computeBill } from "@folio/shared/math";
import { screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { calls, fakeApi, fixture, renderApp, WS } from "./harness";

type Bill = { id: string; exchange_rate: string; bill_discount_minor: number; items: { gross_amount_minor: number; discount_amount_minor: number; split_divisor: string | null; my_share_amount_minor: number | null; category_id: string }[] };
const bill = fixture<Bill>("bill_items_split");
const totals = () => screen.getByRole("complementary", { name: "Totals" });

describe("Bill editor", () => {
  it("previews exactly what the server stored, then recomputes live with the shared math", async () => {
    const { user } = renderApp(`/w/${WS}/bills/${bill.id}`);
    const amount = await screen.findByRole("textbox", { name: "Item 2 amount" });
    expect(amount).toHaveValue("4,49");
    expect(within(totals()).getAllByTestId("money")[0]!.textContent).toBe("2,30\u00a0$");
    expect(totals()).toHaveTextContent("≈ 2,12 € in EUR");

    await user.clear(amount);
    await user.type(amount, "5,49");
    const expected = computeBill({
      currencyCode: "USD",
      baseCurrency: "EUR",
      exchangeRate: bill.exchange_rate,
      billDiscountMinor: bill.bill_discount_minor,
      items: bill.items.map((it, i) => ({ grossMinor: i === 1 ? 549 : it.gross_amount_minor, discountMinor: it.discount_amount_minor, splitDivisor: it.split_divisor, myShareMinor: it.my_share_amount_minor })),
    });
    const eff = within(totals()).getAllByTestId("money")[0]!;
    expect(eff.textContent).toBe(`${String(expected.effectiveMinor).replace(/(\d{2})$/, ",$1")}\u00a0$`);
  });

  it("saves with an explicit exchange rate so the stored total equals the preview", async () => {
    const api = fakeApi({ [`PATCH {W}/bills/${bill.id}`]: () => ({ json: bill }) });
    const { user } = renderApp(`/w/${WS}/bills/${bill.id}`, api);
    await user.click(await screen.findByRole("button", { name: "Save changes" }));
    await waitFor(() => expect(calls(api, "PATCH", /\/bills\//)).toHaveLength(1));
    const body = calls(api, "PATCH", /\/bills\//)[0]!.body as Record<string, unknown>;
    expect(body).toMatchObject({ exchange_rate: "0.92345678", currency_code: "USD", bill_discount_minor: 30 });
    expect((body.items as unknown[]).length).toBe(2);
  });

  it("highlights the line a 422 item_index points at", async () => {
    const api = fakeApi({ [`PATCH {W}/bills/${bill.id}`]: () => ({ status: 422, json: fixture("error_validation") }) });
    const { user } = renderApp(`/w/${WS}/bills/${bill.id}`, api);
    await user.click(await screen.findByRole("button", { name: "Save changes" }));
    const item1 = await screen.findByRole("group", { name: "Item 1" });
    await waitFor(() => expect(within(item1).getByRole("alert")).toHaveTextContent("Discount exceeds the amount it applies to"));
    expect(within(screen.getByRole("group", { name: "Item 2" })).queryByRole("alert")).not.toBeInTheDocument();
  });

  it("flags a German typo instead of saving a 1000× amount", async () => {
    const { user } = renderApp(`/w/${WS}/bills/${bill.id}`);
    const amount = await screen.findByRole("textbox", { name: "Item 1 amount" });
    await user.clear(amount);
    await user.type(amount, "1,999");
    expect(amount).toHaveAttribute("aria-invalid", "true");
    expect(within(screen.getByRole("group", { name: "Item 1" })).getByRole("alert")).toHaveTextContent("not a valid amount");
  });

  it("creates a sub-category inline from the picker and selects it", async () => {
    const created = fixture<{ id: string; name: string; parent_id: string }>("category_created");
    let createdYet = false;
    const api = fakeApi({
      "POST {W}/categories": () => {
        createdYet = true;
        return { status: 201, json: created };
      },
      "GET {W}/categories": () => {
        const c = fixture<{ categories: unknown[]; tree: unknown[] }>("categories");
        return { json: createdYet ? { ...c, categories: [...c.categories, created] } : c };
      },
    });
    const { user } = renderApp(`/w/${WS}/bills/${bill.id}`, api);
    await user.click(await screen.findByRole("button", { name: /^Item 2 category/ }));
    const list = screen.getByRole("listbox", { name: "Item 2 category" });
    await user.click(within(list).getByRole("button", { name: "New sub-category in Fruits" }));
    await user.type(screen.getByRole("textbox", { name: "New category name in Fruits" }), "W-Melon");
    await user.click(screen.getByRole("button", { name: "Add" }));
    await waitFor(() => expect(calls(api, "POST", /\/categories$/)[0]?.body).toEqual({ parent_id: created.parent_id, name: "W-Melon" }));
    await waitFor(() => expect(screen.getByRole("button", { name: /^Item 2 category/ })).toHaveAccessibleName(/W-Melon/));
  });

  it("searches the tree by any part of the path", async () => {
    const { user } = renderApp(`/w/${WS}/bills/${bill.id}`);
    await user.click(await screen.findByRole("button", { name: /^Item 1 category/ }));
    await user.type(screen.getByRole("combobox", { name: "Search categories" }), "ess veg");
    const options = within(screen.getByRole("listbox")).getAllByRole("option");
    expect(options[0]).toHaveTextContent("Vegetables");
    await user.keyboard("{Enter}");
    expect(screen.getByRole("button", { name: /^Item 1 category/ })).toHaveAccessibleName(/Vegetables/);
  });
});

describe("Bill editor robustness", () => {
  it("an invalid quantity is flagged on its line; saving never crashes the editor", async () => {
    const api = fakeApi();
    const { user } = renderApp(`/w/${WS}/bills/${bill.id}`, api);
    const qty = await screen.findByRole("textbox", { name: "Item 2 quantity" });
    await user.clear(qty);
    await user.type(qty, "abc");
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    expect(qty).toHaveAttribute("aria-invalid", "true");
    expect(within(screen.getByRole("group", { name: "Item 2" })).getByRole("alert")).toHaveTextContent("not a valid quantity");
    // Keep typing after a failed save: still no crash.
    await user.clear(qty);
    await user.type(qty, "0,");
    expect(screen.getByRole("heading", { name: "Penny" })).toBeInTheDocument();
    expect(calls(api, "PATCH", /\/bills\//)).toHaveLength(0);
  });
});
