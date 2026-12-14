import { z } from "zod";

import { CurrencyCode, DateString, DecimalString, HexColor, Minor, MonthString, Timestamp, Uuid } from "./primitives";

// ---------------------------------------------------------------------------
// Response DTOs (services/api). Unknown keys are stripped (forward compatible);
// Go nil pointers arrive as null.
// ---------------------------------------------------------------------------

export const UserSchema = z.object({
  id: Uuid,
  email: z.string(),
  email_missing: z.boolean(),
  display_name: z.string().nullable(),
  locale: z.string(),
  created_at: Timestamp,
});

export const WorkspaceRole = z.enum(["owner", "admin", "member"]);

export const WorkspaceSchema = z.object({
  id: Uuid,
  name: z.string(),
  base_currency: CurrencyCode,
  role: WorkspaceRole,
  created_at: Timestamp,
});

export const MeSchema = z.object({ user: UserSchema, workspaces: z.array(WorkspaceSchema) });
export const WorkspacesSchema = z.object({ workspaces: z.array(WorkspaceSchema) });

export const CategorySchema = z.object({
  id: Uuid,
  parent_id: Uuid.nullable(),
  root_umbrella_id: Uuid,
  ancestor_ids: z.array(Uuid),
  depth: z.int().nonnegative(),
  name: z.string(),
  color_hex: HexColor.nullable(),
  effective_color: z.string(),
  icon: z.string().nullable(),
  include_in_baseline: z.boolean(),
  sort_order: z.int(),
  archived: z.boolean(),
});

export const CategoryTreeNodeSchema = CategorySchema.extend({
  get children(): z.ZodArray<typeof CategoryTreeNodeSchema> {
    return z.array(CategoryTreeNodeSchema);
  },
});

export const CategoriesSchema = z.object({ categories: z.array(CategorySchema), tree: z.array(CategoryTreeNodeSchema) });

export const ModifierSchema = z.object({
  id: Uuid,
  name: z.string(),
  short_code: z.string(),
  color_hex: HexColor,
  sort_order: z.int(),
  archived: z.boolean(),
});
export const ModifiersSchema = z.object({ modifiers: z.array(ModifierSchema) });

export const AttachmentSchema = z.object({
  id: Uuid,
  bill_id: Uuid.nullable(),
  content_type: z.enum(["image/webp", "image/jpeg", "application/pdf"]),
  size_bytes: z.int().positive(),
  width: z.int().nullable(),
  height: z.int().nullable(),
  page_order: z.int().nonnegative(),
  original_filename: z.string().nullable(),
  created_at: Timestamp,
});
export const AttachmentsSchema = z.object({ attachments: z.array(AttachmentSchema) });
export const SignedUrlSchema = z.object({ url: z.string(), expires_at: Timestamp });

export const BillItemSchema = z.object({
  id: Uuid,
  sort_order: z.int(),
  raw_name: z.string(),
  normalized_raw_name: z.string(),
  display_name: z.string().nullable(),
  category_id: Uuid,
  quantity: DecimalString,
  gross_amount_minor: Minor,
  discount_amount_minor: Minor,
  split_divisor: DecimalString.nullable(),
  my_share_amount_minor: Minor.nullable(),
  effective_amount_minor: Minor,
  effective_base_amount_minor: Minor,
  modifier_ids: z.array(Uuid),
});

export const BillStatus = z.enum(["draft", "pending_recurring", "confirmed"]);

export const BillSchema = z.object({
  id: Uuid,
  bill_number: z.int().positive(),
  merchant_name: z.string(),
  normalized_merchant: z.string(),
  overview_display_name: z.string().nullable(),
  overview_category_id: Uuid.nullable(),
  note: z.string().nullable(),
  transaction_date: DateString,
  accounting_date: DateString,
  accounting_month: MonthString,
  currency_code: CurrencyCode,
  exchange_rate: DecimalString,
  base_currency: CurrencyCode,
  bill_discount_minor: Minor,
  total_discount_minor: Minor,
  gross_amount_minor: Minor,
  net_amount_minor: Minor,
  split_divisor: DecimalString.nullable(),
  my_share_amount_minor: Minor.nullable(),
  effective_amount_minor: Minor,
  effective_base_amount_minor: Minor,
  status: BillStatus,
  recurring_template_id: Uuid.nullable(),
  is_reconciled: z.boolean(),
  modifier_ids: z.array(Uuid),
  item_count: z.int().nonnegative(),
  items: z.array(BillItemSchema),
  attachments: z.array(AttachmentSchema),
  created_at: Timestamp,
  updated_at: Timestamp,
});

export const BillPageSchema = z.object({
  bills: z.array(BillSchema),
  limit: z.int(),
  offset: z.int(),
  has_more: z.boolean(),
});

export const MappingSchema = z.object({
  id: Uuid,
  category_id: Uuid,
  modifier_ids: z.array(Uuid),
  display_name: z.string().nullable(),
  normalized_merchant: z.string(),
  merchant_match: z.boolean(),
  use_count: z.int().positive(),
  last_used_at: Timestamp,
});

export const SuggestionsSchema = z.object({
  normalized_merchant: z.string(),
  normalized_raw_name: z.string(),
  default_mapping: MappingSchema.nullable(),
  alternative_mappings: z.array(MappingSchema),
});

export const RecurringTemplateSchema = z.object({
  id: Uuid,
  name: z.string(),
  merchant_name: z.string(),
  overview_display_name: z.string().nullable(),
  category_id: Uuid,
  default_amount_minor: Minor,
  currency_code: CurrencyCode,
  day_of_month: z.int().min(1).max(31),
  note: z.string().nullable(),
  is_active: z.boolean(),
  created_at: Timestamp,
});
export const RecurringTemplatesSchema = z.object({ templates: z.array(RecurringTemplateSchema) });

export const PendingRecurringSchema = z.object({
  month: MonthString,
  bills: z.array(BillSchema),
  skipped: z.array(z.object({ template_id: Uuid, reason: z.string() })),
});

// ---- Monthly Ledger ----

export const LedgerEntrySchema = z.object({
  kind: z.enum(["overview", "bill", "item"]),
  bill_id: Uuid,
  bill_number: z.int(),
  item_id: Uuid.nullable(),
  label: z.string(),
  merchant_name: z.string(),
  transaction_date: DateString,
  amount_minor: Minor,
  item_count: z.int().nonnegative(),
  is_reconciled: z.boolean(),
  note: z.string().nullable(),
});

export const LedgerNodeSchema = z.object({
  category_id: Uuid,
  name: z.string(),
  color: z.string(),
  depth: z.int().nonnegative(),
  include_in_baseline: z.boolean(),
  total_minor: Minor,
  own_minor: Minor,
  entries: z.array(LedgerEntrySchema),
  get children(): z.ZodArray<typeof LedgerNodeSchema> {
    return z.array(LedgerNodeSchema);
  },
});

export const AccumulatorSchema = z.object({
  normalized_merchant: z.string(),
  merchant_name: z.string(),
  category_id: Uuid,
  count: z.int().positive(),
  total_minor: Minor,
  entries: z.array(LedgerEntrySchema),
});

export const PeriodTotalsSchema = z.object({ month: MonthString, total_minor: Minor, baseline_minor: Minor });

export const LedgerSchema = z.object({
  month: MonthString,
  base_currency: CurrencyCode,
  umbrella_ids: z.array(Uuid),
  totals: z.object({
    total_minor: Minor,
    baseline_minor: Minor,
    discounts_saved_minor: Minor,
    bill_count: z.int().nonnegative(),
    reconciled_count: z.int().nonnegative(),
  }),
  previous: PeriodTotalsSchema,
  delta: PeriodTotalsSchema,
  umbrellas: z.array(LedgerNodeSchema),
  accumulators: z.array(AccumulatorSchema),
  pending_recurring: z.array(BillSchema),
});

// ---- Analytics ----

export const AnalyticsNodeSchema = z.object({
  category_id: Uuid,
  name: z.string(),
  color: z.string(),
  total_minor: Minor,
  own_minor: Minor,
  get children(): z.ZodArray<typeof AnalyticsNodeSchema> {
    return z.array(AnalyticsNodeSchema);
  },
});

export const AnalyticsOverviewSchema = z.object({
  from: MonthString,
  to: MonthString,
  base_currency: CurrencyCode,
  umbrella_ids: z.array(Uuid),
  months: z.array(PeriodTotalsSchema),
  total_minor: Minor,
  baseline_minor: Minor,
  total_average_minor: Minor,
  baseline_average_minor: Minor,
  tree: z.array(AnalyticsNodeSchema),
});

export const CategoryAmountSchema = z.object({ category_id: Uuid, name: z.string(), color: z.string(), amount_minor: Minor });

export const AnalyticsModifiersSchema = z.object({
  from: MonthString,
  to: MonthString,
  base_currency: CurrencyCode,
  modifiers: z.array(
    z.object({
      modifier_id: Uuid,
      name: z.string(),
      short_code: z.string(),
      color_hex: HexColor,
      total_minor: Minor,
      line_count: z.int().nonnegative(),
      by_umbrella: z.array(CategoryAmountSchema),
      by_category: z.array(CategoryAmountSchema),
    }),
  ),
});

export const ItemInflationSchema = z.object({
  category_id: Uuid.nullable(),
  normalized_raw_name: z.string().nullable(),
  base_currency: CurrencyCode,
  months: z.array(
    z.object({
      month: MonthString,
      spend_minor: Minor,
      purchase_count: z.int().nonnegative(),
      quantity: DecimalString,
      avg_unit_price_minor: Minor.nullable(),
    }),
  ),
});

export const FxRateSchema = z.object({ from: CurrencyCode, to: CurrencyCode, requested_date: DateString, date: DateString, rate: DecimalString });

// ---- GDPR ----

export const ExportJobSchema = z.object({
  id: Uuid,
  status: z.enum(["pending", "processing", "completed", "failed", "expired"]),
  size_bytes: z.int().nullable(),
  error_message: z.string().nullable(),
  created_at: Timestamp,
  completed_at: Timestamp.nullable(),
  expires_at: Timestamp.nullable(),
  download_url: z.string().nullable(),
});

export const ErasureReportSchema = z.object({
  workspaces_deleted: z.int().nonnegative(),
  objects_deleted: z.int().nonnegative(),
  identity_deleted: z.boolean(),
});

export const SeedReportSchema = z.object({ categories_created: z.int().nonnegative(), modifiers_created: z.int().nonnegative() });

// ---- OCR scans ----

export const BillDraftItemSchema = z.object({
  raw_name: z.string(),
  display_name: z.string().nullable(),
  category_id: Uuid.nullable(),
  quantity: DecimalString,
  gross_amount_minor: Minor,
  discount_amount_minor: Minor,
  modifier_ids: z.array(Uuid),
});

/** BillInput shape: POST-able to /bills once every category_id is set. */
export const BillDraftSchema = z.object({
  merchant_name: z.string(),
  transaction_date: DateString.nullable(),
  currency_code: CurrencyCode,
  bill_discount_minor: Minor,
  attachment_ids: z.array(Uuid),
  items: z.array(BillDraftItemSchema),
});

export const ScanItemSchema = z.object({
  raw_name: z.string(),
  normalized_raw_name: z.string(),
  quantity: DecimalString,
  gross_amount_minor: Minor,
  discount_amount_minor: Minor,
  confidence: z.number().min(0).max(1),
  page: z.int().nonnegative(),
  suggested_category: z.string(),
  suggested_category_id: Uuid.nullable(),
  category_id: Uuid.nullable(),
  category_source: z.enum(["mapping", "model_suggestion", "none"]),
  modifier_ids: z.array(Uuid),
  display_name: z.string().nullable(),
  default_mapping: MappingSchema.nullable(),
  alternative_mappings: z.array(MappingSchema),
});

export const ScanResultSchema = z.object({
  provider: z.string(),
  duration_ms: z.int().nonnegative(),
  merchant_name: z.string(),
  normalized_merchant: z.string(),
  transaction_date: DateString.nullable(),
  currency_code: CurrencyCode,
  currency_detected: z.boolean(),
  bill_discount_minor: Minor,
  raw_total_minor: Minor,
  computed_total_minor: Minor,
  total_matches: z.boolean(),
  warnings: z.array(z.string()),
  items: z.array(ScanItemSchema),
  attachment_ids: z.array(Uuid),
  skipped_attachment_ids: z.array(Uuid),
  bill_draft: BillDraftSchema,
});

export const ScanStatus = z.enum(["pending", "processing", "completed", "failed"]);

export const ScanJobSchema = z.object({
  id: Uuid,
  status: ScanStatus,
  attempts: z.int().nonnegative(),
  provider: z.string(),
  error_message: z.string().nullable(),
  attachment_ids: z.array(Uuid),
  created_at: Timestamp,
  started_at: Timestamp.nullable(),
  completed_at: Timestamp.nullable(),
  result: ScanResultSchema.nullable(),
});

// ---- Errors (application/problem+json) ----

export const ApiErrorBodySchema = z.object({
  error: z.object({
    code: z.string(),
    message: z.string(),
    details: z.record(z.string(), z.unknown()).optional(),
  }),
});
