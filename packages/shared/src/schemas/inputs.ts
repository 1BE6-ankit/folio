import { z } from "zod";

import { CurrencyCode, DateString, DecimalString, HexColor, Minor, MonthString, Uuid } from "./primitives";

// ---------------------------------------------------------------------------
// Request bodies (strict: unknown keys are rejected by the server too).
// Optional pointer fields accept null or omission, like Go.
// ---------------------------------------------------------------------------

export const BillItemInputSchema = z.strictObject({
  raw_name: z.string().trim().min(1).max(300),
  display_name: z.string().max(200).nullish(),
  category_id: Uuid,
  quantity: DecimalString.nullish(),
  gross_amount_minor: Minor,
  discount_amount_minor: Minor.nonnegative().optional(),
  split_divisor: DecimalString.nullish(),
  my_share_amount_minor: Minor.nullish(),
  modifier_ids: z.array(Uuid).optional(),
});

export const BillInputSchema = z.strictObject({
  merchant_name: z.string().trim().min(1).max(200),
  overview_display_name: z.string().max(200).nullish(),
  overview_category_id: Uuid.nullish(),
  note: z.string().max(2000).nullish(),
  transaction_date: DateString,
  accounting_month: MonthString.nullish(),
  currency_code: CurrencyCode.nullish(),
  exchange_rate: DecimalString.nullish(),
  bill_discount_minor: Minor.nonnegative().optional(),
  gross_amount_minor: Minor.nullish(),
  split_divisor: DecimalString.nullish(),
  my_share_amount_minor: Minor.nullish(),
  status: z.enum(["draft", "confirmed"]).nullish(),
  modifier_ids: z.array(Uuid).optional(),
  attachment_ids: z.array(Uuid).max(20).optional(),
  items: z.array(BillItemInputSchema).max(2000).optional(),
});

export const CategoryInputSchema = z.strictObject({
  parent_id: Uuid.nullish(),
  name: z.string().trim().min(1).max(80),
  color_hex: HexColor.nullish(),
  icon: z.string().max(64).nullish(),
  include_in_baseline: z.boolean().nullish(),
  sort_order: z.int().nullish(),
});

export const CategoryPatchSchema = z.strictObject({
  name: z.string().trim().min(1).max(80).nullish(),
  color_hex: HexColor.nullish(),
  clear_color: z.boolean().optional(),
  icon: z.string().max(64).nullish(),
  include_in_baseline: z.boolean().nullish(),
  sort_order: z.int().nullish(),
  archived: z.boolean().nullish(),
});

export const MoveCategoryInputSchema = z.strictObject({
  parent_id: Uuid.nullable(),
  color_hex: HexColor.nullish(),
});

export const ModifierInputSchema = z.strictObject({
  name: z.string().trim().min(1).max(60).nullish(),
  short_code: z.string().regex(/^\S{1,8}$/).nullish(),
  color_hex: HexColor.nullish(),
  sort_order: z.int().nullish(),
  archived: z.boolean().nullish(),
});

export const RecurringInputSchema = z.strictObject({
  name: z.string().trim().min(1).max(120),
  merchant_name: z.string().max(200).optional(),
  overview_display_name: z.string().max(200).nullish(),
  category_id: Uuid,
  default_amount_minor: Minor,
  currency_code: CurrencyCode.nullish(),
  day_of_month: z.int().min(1).max(31),
  note: z.string().max(2000).nullish(),
  is_active: z.boolean().nullish(),
});

export const ConfirmRecurringInputSchema = z.strictObject({
  month: MonthString.nullish(),
  amount_minor: Minor.nullish(),
  note: z.string().max(2000).nullish(),
  transaction_date: DateString.nullish(),
  exchange_rate: DecimalString.nullish(),
});

export const WorkspaceInputSchema = z.strictObject({
  name: z.string().trim().min(1).max(120).nullish(),
  base_currency: CurrencyCode.nullish(),
});

export const UpdateMeInputSchema = z.strictObject({
  display_name: z.string().trim().min(1).max(120).nullish(),
  locale: z.string().regex(/^[a-z]{2,3}(-[A-Z]{2})?$/).nullish(),
});

export const ScanInputSchema = z.strictObject({ attachment_ids: z.array(Uuid).min(1).max(20) });
