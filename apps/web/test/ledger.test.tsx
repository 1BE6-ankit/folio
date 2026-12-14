import { screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { calls, fakeApi, fixture, renderApp, WS } from "./harness";

describe("Monthly ledger", () => {
  it("rolls up umbrellas and expands/collapses to any depth", async () => {
    const { user } = renderApp(`/w/${WS}/ledger`);
    // Umbrellas open by default: their children are visible, grandchildren not.
    expect(await screen.findByRole("button", { name: "Collapse Essentials" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Expand Food" })).toBeInTheDocument();
    expect(screen.queryByText("Wassermelone")).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Expand Food" }));
    await user.click(screen.getByRole("button", { name: "Expand Fruits" }));
    expect(screen.getByText("Wassermelone")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Collapse Essentials" }));
    expect(screen.queryByText("Food")).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /Expand all/ }));
    expect(screen.getByText("Bio Blattspinat")).toBeInTheDocument();
    expect(screen.getAllByText("Laundry").length).toBeGreaterThan(1);
  });

  it("expands a collapsed overview row into its items", async () => {
    const { user } = renderApp(`/w/${WS}/ledger`);
    await user.click(await screen.findByRole("button", { name: "Expand Clothes" }));
    const toggle = screen.getByRole("button", { name: /Show items of TK-Maxx Clothes/ });
    await user.click(toggle);
    const items = await screen.findByRole("list", { name: "Bill items" });
    const bill = fixture<{ items: { raw_name: string; display_name: string | null }[] }>("bill_overview_split");
    for (const it of bill.items) expect(items).toHaveTextContent(it.display_name || it.raw_name);
  });

  it("toggles reconciliation per bill", async () => {
    const api = fakeApi({ "POST {W}/bills/[^/]+/reconcile": () => ({ json: { ...fixture<Record<string, unknown>>("bill_overview_split"), is_reconciled: true } }) });
    const { user } = renderApp(`/w/${WS}/ledger`, api);
    await user.click(await screen.findByRole("button", { name: "Expand Clothes" }));
    await user.click(screen.getByRole("checkbox", { name: /Reconciled: TK-Maxx Clothes/ }));
    await waitFor(() => expect(calls(api, "POST", /\/reconcile$/)).toHaveLength(1));
    expect(calls(api, "POST", /\/reconcile$/)[0]!.body).toEqual({ reconciled: true });
  });

  it("shows accumulator cards and the discounts saved", async () => {
    renderApp(`/w/${WS}/ledger`);
    expect(await screen.findByRole("region", { name: "Accumulators" })).toHaveTextContent("×2");
    expect(screen.getByText(/saved you/)).toHaveTextContent("0,74");
  });
});
