import type { z } from "zod";

import type * as D from "./dto";
import type * as I from "./inputs";

export * from "./dto";
export * from "./inputs";
export * from "./primitives";

// Types derived from the schemas (single source of truth).
export type User = z.infer<typeof D.UserSchema>;
export type Workspace = z.infer<typeof D.WorkspaceSchema>;
export type Me = z.infer<typeof D.MeSchema>;
export type Category = z.infer<typeof D.CategorySchema>;
export type CategoryTreeNode = z.infer<typeof D.CategoryTreeNodeSchema>;
export type Categories = z.infer<typeof D.CategoriesSchema>;
export type Modifier = z.infer<typeof D.ModifierSchema>;
export type Attachment = z.infer<typeof D.AttachmentSchema>;
export type SignedUrl = z.infer<typeof D.SignedUrlSchema>;
export type BillItem = z.infer<typeof D.BillItemSchema>;
export type BillStatus = z.infer<typeof D.BillStatus>;
export type Bill = z.infer<typeof D.BillSchema>;
export type BillPage = z.infer<typeof D.BillPageSchema>;
export type Mapping = z.infer<typeof D.MappingSchema>;
export type Suggestions = z.infer<typeof D.SuggestionsSchema>;
export type RecurringTemplate = z.infer<typeof D.RecurringTemplateSchema>;
export type PendingRecurring = z.infer<typeof D.PendingRecurringSchema>;
export type LedgerEntry = z.infer<typeof D.LedgerEntrySchema>;
export type LedgerNode = z.infer<typeof D.LedgerNodeSchema>;
export type Accumulator = z.infer<typeof D.AccumulatorSchema>;
export type Ledger = z.infer<typeof D.LedgerSchema>;
export type AnalyticsNode = z.infer<typeof D.AnalyticsNodeSchema>;
export type AnalyticsOverview = z.infer<typeof D.AnalyticsOverviewSchema>;
export type AnalyticsModifiers = z.infer<typeof D.AnalyticsModifiersSchema>;
export type ItemInflation = z.infer<typeof D.ItemInflationSchema>;
export type FxRate = z.infer<typeof D.FxRateSchema>;
export type ExportJob = z.infer<typeof D.ExportJobSchema>;
export type ErasureReport = z.infer<typeof D.ErasureReportSchema>;
export type SeedReport = z.infer<typeof D.SeedReportSchema>;
export type BillDraft = z.infer<typeof D.BillDraftSchema>;
export type ScanItem = z.infer<typeof D.ScanItemSchema>;
export type ScanResult = z.infer<typeof D.ScanResultSchema>;
export type ScanStatus = z.infer<typeof D.ScanStatus>;
export type ScanJob = z.infer<typeof D.ScanJobSchema>;
export type ApiErrorBody = z.infer<typeof D.ApiErrorBodySchema>;

export type BillItemInput = z.input<typeof I.BillItemInputSchema>;
export type BillInput = z.input<typeof I.BillInputSchema>;
export type CategoryInput = z.input<typeof I.CategoryInputSchema>;
export type CategoryPatch = z.input<typeof I.CategoryPatchSchema>;
export type MoveCategoryInput = z.input<typeof I.MoveCategoryInputSchema>;
export type ModifierInput = z.input<typeof I.ModifierInputSchema>;
export type RecurringInput = z.input<typeof I.RecurringInputSchema>;
export type ConfirmRecurringInput = z.input<typeof I.ConfirmRecurringInputSchema>;
export type WorkspaceInput = z.input<typeof I.WorkspaceInputSchema>;
export type UpdateMeInput = z.input<typeof I.UpdateMeInputSchema>;
export type ScanInput = z.input<typeof I.ScanInputSchema>;
