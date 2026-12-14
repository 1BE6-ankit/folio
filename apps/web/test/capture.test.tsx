import { screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { calls, fakeApi, fixture, renderApp, WS } from "./harness";

const scanDone = fixture<{ id: string; result: { items: unknown[]; raw_total_minor: number } }>("scan_completed");

function scanApi(extra = {}) {
  return fakeApi({
    "POST {W}/attachments": () => ({ status: 201, json: fixture("attachments") }),
    "POST {W}/scans": () => ({ status: 202, json: fixture("scan_created") }),
    "GET {W}/scans/[^/]+/events": () => ({ text: `event: completed\ndata: ${JSON.stringify(scanDone)}\n\n`, contentType: "text/event-stream" }),
    "GET {W}/scans/[^/]+": () => ({ json: fixture("scan_created") }),
    ...extra,
  });
}

describe("Capture", () => {
  it("uploads, streams the OCR job over SSE and fills the editor from the draft", async () => {
    const api = scanApi();
    vi.stubGlobal("fetch", api.fetch); // the SSE transport uses the global fetch
    const { user } = renderApp(`/w/${WS}/capture`, api);
    await user.upload(await screen.findByTestId("capture-files"), new File(["jpeg"], "penny.jpg", { type: "image/jpeg" }));
    await user.click(screen.getByRole("button", { name: /Scan receipt/ }));

    expect(await screen.findByRole("heading", { name: "Check the scan" })).toBeInTheDocument();
    expect(calls(api, "POST", /\/scans$/)[0]!.body).toEqual({ attachment_ids: [fixture<{ attachments: { id: string }[] }>("attachments").attachments[0]!.id] });
    expect(calls(api, "GET", /\/events$/).length).toBeGreaterThan(0);
    expect(screen.getAllByRole("group", { name: /^Item \d+$/ })).toHaveLength(scanDone.result.items.length);
    expect(screen.getByRole("textbox", { name: "Item 7 amount" })).toHaveValue("-0,75");
    expect(screen.getByTestId("scan-check")).toHaveTextContent("Matches the printed total");
    // Mapped lines arrive with their learned category.
    await waitFor(() => expect(screen.getByRole("button", { name: /^Item 1 category/ })).toHaveAccessibleName(/Vegetables/));
  });

  it("shows the HEIC message when the server rejects the file type", async () => {
    const api = scanApi({ "POST {W}/attachments": () => ({ status: 415, json: { error: { code: "unsupported_media_type", message: "HEIC is not supported" } } }) });
    const { user } = renderApp(`/w/${WS}/capture`, api);
    await user.upload(await screen.findByTestId("capture-files"), new File(["x"], "IMG_1.heic", { type: "image/heic" }));
    await user.click(screen.getByRole("button", { name: /Scan receipt/ }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Most Compatible");
  });

  it("manual entry: an un-itemized bill needs a category and an amount", async () => {
    const api = fakeApi({ "POST {W}/bills": () => ({ status: 201, json: fixture("bill_overview_split") }) });
    const { user } = renderApp(`/w/${WS}/capture?mode=manual`, api);
    await user.type(await screen.findByRole("textbox", { name: "Shop / merchant" }), "Bakery");
    await user.click(screen.getByRole("button", { name: "Save bill" }));
    expect(screen.getByRole("button", { name: "Category" })).toHaveAttribute("aria-invalid", "true");
    expect(calls(api, "POST", /\/bills$/)).toHaveLength(0);
    await user.click(screen.getByRole("button", { name: "Category" }));
    await user.type(screen.getByRole("combobox", { name: "Search categories" }), "bakery");
    await user.keyboard("{Enter}");
    await user.type(screen.getByRole("textbox", { name: /Amount/ }), "3,40");
    await user.click(screen.getByRole("button", { name: "Save bill" }));
    await waitFor(() => expect(calls(api, "POST", /\/bills$/)).toHaveLength(1));
    expect(calls(api, "POST", /\/bills$/)[0]!.body).toMatchObject({ merchant_name: "Bakery", gross_amount_minor: 340, exchange_rate: "1", status: "confirmed" });
    expect(within(document.body).queryByText(/Enter an amount/)).not.toBeInTheDocument();
  });
});
