import { screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { calls, fakeApi, fixture, renderApp, WS } from "./harness";

vi.mock("recharts", async (importOriginal) => {
  const mod = await importOriginal<typeof import("recharts")>();
  const { cloneElement, isValidElement } = await import("react");
  // happy-dom has no layout: give charts a fixed size instead of 0×0 (which warns).
  return {
    ...mod,
    ResponsiveContainer: ({ children }: { children: unknown }) => (
      <div style={{ width: 800, height: 300 }}>{isValidElement(children) ? cloneElement(children as React.ReactElement<{ width: number; height: number }>, { width: 800, height: 300 }) : null}</div>
    ),
  };
});

const bill = fixture<{ id: string }>("bill_items_split");
const mods = fixture<{ modifiers: { id: string; name: string }[] }>("modifiers").modifiers;

describe("Mapping history chips", () => {
  it("one tap switches category, modifiers and display name together", async () => {
    const sugg = fixture<{ default_mapping: Record<string, unknown> }>("suggestions");
    const healthy = mods.find((m) => m.name === "Healthy")!;
    const api = fakeApi({
      "GET {W}/mappings/suggest": () => ({ json: { ...sugg, default_mapping: { ...sugg.default_mapping, modifier_ids: [healthy.id], display_name: "Spinach" } } }),
    });
    const { user } = renderApp(`/w/${WS}/bills/${bill.id}`, api);
    const name = await screen.findByRole("textbox", { name: "Item 2 name" });
    await user.type(name, " XL");
    const chip = await screen.findByRole("button", { name: /Spinach · Vegetables/ }, { timeout: 3000 });
    expect(chip).toHaveAttribute("aria-pressed", "false");
    await user.click(chip);
    expect(chip).toHaveAttribute("aria-pressed", "true");
    const item = screen.getByRole("group", { name: "Item 2" });
    expect(within(item).getByRole("button", { name: /^Item 2 category/ })).toHaveAccessibleName(/Vegetables/);
    expect(within(item).getByRole("button", { name: "Healthy" })).toHaveAttribute("aria-pressed", "true");
    expect(within(item).getByText(/Shown as “Spinach”/)).toBeInTheDocument();
    await waitFor(() => expect(calls(api, "GET", /\/mappings\/suggest$/).some((c) => c.query.get("raw_name") === "Wassermelone XL")).toBe(true));
  });
});

describe("Insights", () => {
  it("drills down the hierarchy with a breadcrumb", async () => {
    const { user } = renderApp(`/w/${WS}/analytics`);
    const region = await screen.findByRole("region", { name: "Where it went" });
    await user.click(within(region).getByRole("button", { name: "Drill into Misc" }));
    const crumbs = within(region).getByRole("navigation", { name: "Breadcrumb" });
    expect(crumbs).toHaveTextContent("Misc");
    expect(region).toHaveTextContent("Clothes");
    expect(region).toHaveTextContent("Laundry");
    await user.click(within(crumbs).getByRole("button", { name: "All" }));
    expect(within(region).getByRole("button", { name: "Drill into Essentials" })).toBeInTheDocument();
  });

  it("re-queries every chart when an umbrella is toggled", async () => {
    const api = fakeApi();
    const { user } = renderApp(`/w/${WS}/analytics`, api);
    await screen.findByRole("region", { name: "Where it went" });
    const essentials = fixture<{ categories: { id: string; name: string }[] }>("categories").categories.find((c) => c.name === "Essentials")!;
    await user.click(within(screen.getByRole("group", { name: "Filter by umbrella" })).getByRole("button", { name: "Essentials" }));
    await waitFor(() => expect(calls(api, "GET", /analytics\/overview$/).some((c) => c.query.get("umbrella_ids") === essentials.id)).toBe(true));
    expect(calls(api, "GET", /analytics\/modifiers$/).some((c) => c.query.get("umbrella_ids") === essentials.id)).toBe(true);
  });

  it("renders the modifier breakdown and the trend table", async () => {
    renderApp(`/w/${WS}/analytics`);
    const m = await screen.findByRole("region", { name: "Modifiers" });
    await waitFor(() => expect(m).toHaveTextContent("Treat / Extra"));
    expect(screen.getByRole("img", { name: /Monthly spending/ })).toBeInTheDocument();
  });
});

describe("Manager", () => {
  it("shows usage counts when deleting a category that is in use", async () => {
    const api = fakeApi({
      "DELETE {W}/categories/[^/]+": () => ({ status: 409, json: { error: { code: "category_in_use", message: "in use", details: { item_count: 3, bill_count: 1, template_count: 0 } } } }),
    });
    const { user } = renderApp(`/w/${WS}/manage`, api);
    await user.click(await screen.findByRole("button", { name: "Edit Fruits" }));
    const dialog = screen.getByRole("dialog");
    await user.click(within(dialog).getByRole("button", { name: "Delete" }));
    expect(await within(dialog).findByRole("alert")).toHaveTextContent("3 item(s), 1 bill(s) and 0 recurring template(s)");
    expect(calls(api, "DELETE", /\/categories\//)[0]!.query.get("mode")).toBe("delete");
  });

  it("reorders siblings with explicit sort orders", async () => {
    const api = fakeApi({ "PATCH {W}/categories/[^/]+": () => ({ json: fixture("category_created") }) });
    const { user } = renderApp(`/w/${WS}/manage`, api);
    await user.click(await screen.findByRole("button", { name: "Move Misc up" }));
    await waitFor(() => expect(calls(api, "PATCH", /\/categories\//).length).toBeGreaterThan(0));
    const orders = calls(api, "PATCH", /\/categories\//).map((c) => (c.body as { sort_order: number }).sort_order);
    expect(orders.every((o) => o % 10 === 0)).toBe(true);
  });

  it("lists recurring templates", async () => {
    renderApp(`/w/${WS}/manage?tab=recurring`);
    expect(await screen.findByText("Rent")).toBeInTheDocument();
  });
});

describe("Settings & GDPR", () => {
  it("switches theme (persisted, applied to <html>)", async () => {
    const { user } = renderApp(`/w/${WS}/settings`);
    await user.click(await screen.findByRole("radio", { name: /Light/ }));
    expect(document.documentElement.getAttribute("data-theme")).toBe("light");
    expect(localStorage.getItem("folio.theme")).toBe("light");
    await user.click(screen.getByRole("radio", { name: /OLED Dark/ }));
    expect(document.documentElement.getAttribute("data-theme")).toBe("dark");
  });

  it("changes the number format through the profile", async () => {
    const me = fixture<{ user: Record<string, unknown> }>("me");
    const api = fakeApi({ "PATCH /api/v1/me": () => ({ json: { ...me, user: { ...me.user, locale: "en-US" } } }) });
    const { user } = renderApp(`/w/${WS}/settings`, api);
    await user.selectOptions(await screen.findByRole("combobox", { name: "Number format" }), "en-US");
    await waitFor(() => expect(calls(api, "PATCH", /\/me$/)[0]?.body).toEqual({ locale: "en-US" }));
  });

  it("exports a ZIP and shows the download link", async () => {
    const api = fakeApi({
      "POST {W}/exports": () => ({ status: 202, json: fixture("export_created") }),
      "GET {W}/exports/[^/]+": () => ({ json: fixture("export_completed") }),
    });
    const { user } = renderApp(`/w/${WS}/settings`, api);
    await user.click(await screen.findByRole("button", { name: /Request export/ }));
    const assign = vi.fn();
    vi.stubGlobal("location", { ...window.location, assign });
    await user.click(await screen.findByRole("button", { name: /Download ZIP/ }, { timeout: 4000 }));
    const gets = () => calls(api, "GET", /\/exports\//).length;
    await waitFor(() => expect(assign).toHaveBeenCalledWith(fixture<{ download_url: string }>("export_completed").download_url));
    expect(gets()).toBeGreaterThan(1); // re-fetched for a fresh signed URL
  });

  it("erases the account only after typing DELETE", async () => {
    const api = fakeApi({ "DELETE /api/v1/me": () => ({ json: fixture("erasure_report") }) });
    const assign = vi.fn();
    vi.stubGlobal("location", { ...window.location, assign });
    const { user, auth } = renderApp(`/w/${WS}/settings`, api);
    await user.click(await screen.findByRole("button", { name: "Delete account…" }));
    const dialog = screen.getByRole("dialog", { name: "Delete your account?" });
    const go = within(dialog).getByRole("button", { name: "Delete forever" });
    expect(go).toBeDisabled();
    await user.type(within(dialog).getByRole("textbox"), "DELETE");
    await user.click(go);
    await waitFor(() => expect(auth.forget).toHaveBeenCalled());
    expect(calls(api, "DELETE", /\/me$/)).toHaveLength(1);
    expect(assign).toHaveBeenCalledWith("/");
  });
});
