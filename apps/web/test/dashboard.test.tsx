import { screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { calls, fakeApi, fixture, renderApp, WS } from "./harness";

describe("Pulse dashboard", () => {
  it("shows Total and Baseline with the month-over-month delta", async () => {
    renderApp(`/w/${WS}`);
    const total = await screen.findByText(/Total spent/);
    const card = total.closest("div")!;
    await waitFor(() => expect(within(card).getAllByTestId("money")[0]!.textContent).toBe("33,12 €"));
    expect(screen.getByText(/Baseline · fixed \+ essentials/)).toBeInTheDocument();
    expect(screen.getAllByText(/vs last month/).length).toBeGreaterThan(0);
  });

  it("confirms a pending recurring bill with one tap and refreshes the ledger", async () => {
    const pending = fixture<{ bills: { recurring_template_id: string }[] }>("recurring_pending");
    const tid = pending.bills[0]!.recurring_template_id;
    const api = fakeApi({ [`POST {W}/recurring/${tid}/confirm`]: () => ({ json: fixture("recurring_confirmed") }) });
    const { user } = renderApp(`/w/${WS}`, api);
    const button = await screen.findByRole("button", { name: /Confirm Vonovia/ });
    const ledgerBefore = calls(api, "GET", /\/ledger$/).length;
    await user.click(button);
    await screen.findByText(/Vonovia confirmed/);
    const post = calls(api, "POST", /\/confirm$/);
    expect(post).toHaveLength(1);
    expect(post[0]!.body).toMatchObject({ month: expect.stringMatching(/^\d{4}-\d{2}$/) });
    await waitFor(() => expect(calls(api, "GET", /\/ledger$/).length).toBeGreaterThan(ledgerBefore));
  });

  it("repeats an accumulator (Laundry) with one tap", async () => {
    const api = fakeApi({ "POST {W}/bills": () => ({ status: 201, json: fixture("bill_overview_split") }) });
    const { user } = renderApp(`/w/${WS}`, api);
    const quick = await screen.findByRole("button", { name: /Laundry/ });
    await user.click(quick);
    await screen.findByText(/Added Laundry/);
    expect(calls(api, "POST", /\/bills$/)[0]!.body).toMatchObject({ merchant_name: "Laundry", gross_amount_minor: 300 });
  });

  it("lists recent bills with links to the editor", async () => {
    renderApp(`/w/${WS}`);
    const link = await screen.findByRole("link", { name: /TK Maxx/ });
    expect(link.getAttribute("href")).toMatch(new RegExp(`/w/${WS}/bills/`));
  });
});
