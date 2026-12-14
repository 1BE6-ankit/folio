-- Ledger and analytics aggregation. Only confirmed bills count towards spend.

-- name: LedgerRows :many
-- One row per line item (or one row for an un-itemized bill) of the month's
-- confirmed bills. Attribution (overview roll-up vs. per item) happens in Go.
SELECT b.id AS bill_id, b.bill_number, b.merchant_name, b.normalized_merchant,
       b.overview_display_name, b.overview_category_id, b.note, b.transaction_date,
       b.is_reconciled, b.currency_code, b.exchange_rate, b.total_discount_minor,
       b.effective_base_amount_minor AS bill_base_minor,
       i.id AS item_id, i.raw_name AS item_raw_name, i.display_name AS item_display_name,
       i.category_id AS item_category_id, i.effective_base_amount_minor AS item_base_minor,
       (SELECT count(*) FROM bill_items c WHERE c.workspace_id = b.workspace_id AND c.bill_id = b.id)::int AS item_count
FROM bills b
LEFT JOIN bill_items i ON i.workspace_id = b.workspace_id AND i.bill_id = b.id
WHERE b.workspace_id = @workspace_id
  AND b.accounting_month = @accounting_month::char(7)
  AND b.status = 'confirmed'
ORDER BY b.transaction_date, b.bill_number, i.sort_order, i.id;

-- name: CategoryMonthSpend :many
-- Analytics attribution: items under their own categories; un-itemized
-- bills under their overview category.
SELECT s.month::text AS month, s.category_id::uuid AS category_id,
       sum(s.amount)::bigint AS amount_minor, count(*)::bigint AS line_count
FROM (
    SELECT b.accounting_month AS month, i.category_id AS category_id, i.effective_base_amount_minor AS amount
    FROM bills b
    JOIN bill_items i ON i.workspace_id = b.workspace_id AND i.bill_id = b.id
    WHERE b.workspace_id = @workspace_id AND b.status = 'confirmed'
      AND b.accounting_month BETWEEN @from_month::char(7) AND @to_month::char(7)
    UNION ALL
    SELECT b.accounting_month, b.overview_category_id, b.effective_base_amount_minor
    FROM bills b
    WHERE b.workspace_id = @workspace_id AND b.status = 'confirmed'
      AND b.accounting_month BETWEEN @from_month::char(7) AND @to_month::char(7)
      AND NOT EXISTS (SELECT 1 FROM bill_items x WHERE x.workspace_id = b.workspace_id AND x.bill_id = b.id)
) s
GROUP BY s.month, s.category_id
ORDER BY s.month, s.category_id;

-- name: ModifierSpend :many
-- Spend per (modifier, category). Item-level and bill-level tags are unioned
-- per line, so a line tagged on both levels counts once.
WITH lines AS (
    SELECT 'i'::text AS kind, i.id AS line_id, i.category_id AS category_id,
           i.effective_base_amount_minor AS amount, im.modifier_id AS modifier_id
    FROM bills b
    JOIN bill_items i ON i.workspace_id = b.workspace_id AND i.bill_id = b.id
    JOIN bill_item_modifiers im ON im.workspace_id = i.workspace_id AND im.bill_item_id = i.id
    WHERE b.workspace_id = @workspace_id AND b.status = 'confirmed'
      AND b.accounting_month BETWEEN @from_month::char(7) AND @to_month::char(7)
    UNION
    SELECT 'i'::text, i.id, i.category_id, i.effective_base_amount_minor, bm.modifier_id
    FROM bills b
    JOIN bill_modifiers bm ON bm.workspace_id = b.workspace_id AND bm.bill_id = b.id
    JOIN bill_items i ON i.workspace_id = b.workspace_id AND i.bill_id = b.id
    WHERE b.workspace_id = @workspace_id AND b.status = 'confirmed'
      AND b.accounting_month BETWEEN @from_month::char(7) AND @to_month::char(7)
    UNION
    SELECT 'b'::text, b.id, b.overview_category_id, b.effective_base_amount_minor, bm.modifier_id
    FROM bills b
    JOIN bill_modifiers bm ON bm.workspace_id = b.workspace_id AND bm.bill_id = b.id
    WHERE b.workspace_id = @workspace_id AND b.status = 'confirmed'
      AND b.accounting_month BETWEEN @from_month::char(7) AND @to_month::char(7)
      AND NOT EXISTS (SELECT 1 FROM bill_items x WHERE x.workspace_id = b.workspace_id AND x.bill_id = b.id)
)
SELECT l.modifier_id::uuid AS modifier_id, l.category_id::uuid AS category_id,
       sum(l.amount)::bigint AS amount_minor, count(*)::bigint AS line_count
FROM lines l
GROUP BY l.modifier_id, l.category_id
ORDER BY l.modifier_id, l.category_id;

-- name: ItemSpendRows :many
-- Line items for the inflation tracker, filtered by category subtree and/or
-- normalized raw name. Unit prices are computed in Go (exact FX).
SELECT b.accounting_month::text AS month, b.currency_code, b.exchange_rate,
       i.quantity, i.gross_amount_minor, i.discount_amount_minor, i.effective_base_amount_minor
FROM bills b
JOIN bill_items i ON i.workspace_id = b.workspace_id AND i.bill_id = b.id
WHERE b.workspace_id = @workspace_id AND b.status = 'confirmed'
  AND b.accounting_month BETWEEN @from_month::char(7) AND @to_month::char(7)
  AND (sqlc.narg('category_id')::uuid IS NULL OR i.category_id IN (
       SELECT c.id FROM categories c
       JOIN categories a ON a.workspace_id = c.workspace_id AND a.id = sqlc.narg('category_id')::uuid
       WHERE c.workspace_id = @workspace_id AND c.path <@ a.path))
  AND (sqlc.narg('normalized_raw_name')::text IS NULL OR i.normalized_raw_name = sqlc.narg('normalized_raw_name')::text)
ORDER BY b.accounting_month, b.transaction_date;
