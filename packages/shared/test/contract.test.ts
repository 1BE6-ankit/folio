import { readdirSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import type { z } from "zod";

import * as S from "../src/schemas";

/**
 * API contract: contract/api/*.json are real responses recorded by
 * services/api (TestAPIContractFixtures). Each must parse with its schema,
 * and the schema must not silently drop any field (every key path of the
 * fixture survives parsing).
 */
const dir = resolve(__dirname, "../../../contract/api");

const schemas: Record<string, z.ZodType> = {
  me: S.MeSchema,
  workspaces: S.WorkspacesSchema,
  seed_report: S.SeedReportSchema,
  categories: S.CategoriesSchema,
  category_created: S.CategorySchema,
  modifiers: S.ModifiersSchema,
  attachments: S.AttachmentsSchema,
  signed_url: S.SignedUrlSchema,
  bill_overview_split: S.BillSchema,
  bill_items_split: S.BillSchema,
  bill_page: S.BillPageSchema,
  suggestions: S.SuggestionsSchema,
  recurring_template: S.RecurringTemplateSchema,
  recurring_templates: S.RecurringTemplatesSchema,
  recurring_pending: S.PendingRecurringSchema,
  recurring_confirmed: S.BillSchema,
  ledger: S.LedgerSchema,
  analytics_overview: S.AnalyticsOverviewSchema,
  analytics_modifiers: S.AnalyticsModifiersSchema,
  analytics_inflation: S.ItemInflationSchema,
  fx_rate: S.FxRateSchema,
  scan_created: S.ScanJobSchema,
  scan_completed: S.ScanJobSchema,
  scan_failed: S.ScanJobSchema,
  export_created: S.ExportJobSchema,
  export_completed: S.ExportJobSchema,
  error_validation: S.ApiErrorBodySchema,
  erasure_report: S.ErasureReportSchema,
};

function keyPaths(v: unknown, path = "", out = new Set<string>()): Set<string> {
  if (Array.isArray(v)) v.forEach((x) => keyPaths(x, `${path}[]`, out));
  else if (v && typeof v === "object") {
    for (const [k, child] of Object.entries(v)) {
      const p = path ? `${path}.${k}` : k;
      out.add(p);
      keyPaths(child, p, out);
    }
  }
  return out;
}

const files = readdirSync(dir).filter((f) => f.endsWith(".json")).map((f) => f.replace(/\.json$/, ""));

describe("API contract fixtures", () => {
  it("every fixture has a schema and vice versa", () => {
    expect(files.sort()).toEqual(Object.keys(schemas).sort());
  });

  it.each(files)("%s parses without losing fields", (name) => {
    const raw = JSON.parse(readFileSync(resolve(dir, `${name}.json`), "utf8"));
    const res = schemas[name]!.safeParse(raw);
    if (!res.success) throw new Error(`${name}: ${JSON.stringify(res.error.issues.slice(0, 5), null, 2)}`);
    const missing = [...keyPaths(raw)].filter((p) => !keyPaths(res.data).has(p));
    expect(missing, `schema for ${name} drops fields`).toEqual([]);
  });

  it("the completed scan carries a POST-able bill draft", () => {
    const job = S.ScanJobSchema.parse(JSON.parse(readFileSync(resolve(dir, "scan_completed.json"), "utf8")));
    const draft = job.result!.bill_draft;
    const items = draft.items.map((i) => ({ ...i, category_id: i.category_id ?? "00000000-0000-4000-8000-000000000000" }));
    const body = { ...draft, transaction_date: draft.transaction_date ?? "2026-11-03", items };
    expect(S.BillInputSchema.safeParse(body).success).toBe(true);
  });
});
