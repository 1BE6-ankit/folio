-- Bills, line items and modifier links. Totals are computed by
-- domain/accounting and verified by the bills_check_integrity trigger.

-- name: NextBillNumber :one
-- Concurrency-safe per-(workspace, accounting month) ledger numbering (#13).
INSERT INTO bill_number_counters (workspace_id, accounting_month, last_number)
VALUES (@workspace_id, @accounting_month, 1)
ON CONFLICT (workspace_id, accounting_month)
DO UPDATE SET last_number = bill_number_counters.last_number + 1
RETURNING last_number;

-- name: CreateBill :one
INSERT INTO bills (
    id, workspace_id, bill_number, merchant_name, normalized_merchant,
    overview_display_name, overview_category_id, note,
    transaction_date, accounting_date, currency_code, exchange_rate,
    bill_discount_minor, total_discount_minor, gross_amount_minor, net_amount_minor,
    split_divisor, my_share_amount_minor, effective_amount_minor, effective_base_amount_minor,
    status, recurring_template_id, is_reconciled, created_by
) VALUES (
    @id, @workspace_id, @bill_number, @merchant_name, @normalized_merchant,
    sqlc.narg('overview_display_name'), sqlc.narg('overview_category_id'), sqlc.narg('note'),
    @transaction_date, @accounting_date, @currency_code, @exchange_rate,
    @bill_discount_minor, @total_discount_minor, @gross_amount_minor, @net_amount_minor,
    sqlc.narg('split_divisor'), sqlc.narg('my_share_amount_minor'), @effective_amount_minor, @effective_base_amount_minor,
    @status, sqlc.narg('recurring_template_id'), @is_reconciled, sqlc.narg('created_by')
)
RETURNING *;

-- name: UpdateBill :one
-- Full replacement of the header and derived totals (items are replaced
-- separately in the same transaction).
UPDATE bills
SET bill_number                 = @bill_number,
    merchant_name               = @merchant_name,
    normalized_merchant         = @normalized_merchant,
    overview_display_name       = sqlc.narg('overview_display_name'),
    overview_category_id        = sqlc.narg('overview_category_id'),
    note                        = sqlc.narg('note'),
    transaction_date            = @transaction_date,
    accounting_date             = @accounting_date,
    currency_code               = @currency_code,
    exchange_rate               = @exchange_rate,
    bill_discount_minor         = @bill_discount_minor,
    total_discount_minor        = @total_discount_minor,
    gross_amount_minor          = @gross_amount_minor,
    net_amount_minor            = @net_amount_minor,
    split_divisor               = sqlc.narg('split_divisor'),
    my_share_amount_minor       = sqlc.narg('my_share_amount_minor'),
    effective_amount_minor      = @effective_amount_minor,
    effective_base_amount_minor = @effective_base_amount_minor,
    status                      = @status
WHERE workspace_id = @workspace_id AND id = @id
RETURNING *;

-- name: GetBill :one
SELECT * FROM bills WHERE workspace_id = @workspace_id AND id = @id;

-- name: GetBillForUpdate :one
SELECT * FROM bills WHERE workspace_id = @workspace_id AND id = @id FOR UPDATE;

-- name: DeleteBill :execrows
DELETE FROM bills WHERE workspace_id = @workspace_id AND id = @id;

-- name: SetBillReconciled :one
-- value NULL toggles the checkmark.
UPDATE bills SET is_reconciled = COALESCE(sqlc.narg('value')::bool, NOT is_reconciled)
WHERE workspace_id = @workspace_id AND id = @id
RETURNING *;

-- name: ListBills :many
-- Filters are optional (NULL / nil or empty array = no filter). Free-text
-- search takes two forms of the same user input, both LIKE-escaped (%, _):
--   search       lower(input)                 -> merchant / overview / note
--   search_norm  mapping.NormalizeName(input) -> item normalized_raw_name
-- (items are stored normalized: umlauts folded, ß -> ss, punctuation collapsed).
SELECT b.* FROM bills b
WHERE b.workspace_id = @workspace_id
  AND (sqlc.narg('accounting_month')::char(7) IS NULL OR b.accounting_month = sqlc.narg('accounting_month')::char(7))
  AND (sqlc.narg('status')::text IS NULL OR b.status = sqlc.narg('status')::text)
  AND (sqlc.narg('merchant')::text IS NULL OR b.normalized_merchant = sqlc.narg('merchant')::text)
  AND (sqlc.narg('search')::text IS NULL
       OR lower(b.merchant_name || ' ' || coalesce(b.overview_display_name, '') || ' ' || coalesce(b.note, ''))
          LIKE '%' || sqlc.narg('search')::text || '%'
       OR (sqlc.narg('search_norm')::text IS NOT NULL AND sqlc.narg('search_norm')::text <> '' AND EXISTS (
           SELECT 1 FROM bill_items si
           WHERE si.workspace_id = b.workspace_id AND si.bill_id = b.id
             AND si.normalized_raw_name LIKE '%' || sqlc.narg('search_norm')::text || '%')))
  AND (sqlc.narg('category_id')::uuid IS NULL OR EXISTS (
       SELECT 1 FROM categories f
       JOIN categories c ON c.workspace_id = f.workspace_id AND c.path <@ f.path
       WHERE f.workspace_id = b.workspace_id AND f.id = sqlc.narg('category_id')::uuid
         AND (c.id = b.overview_category_id OR EXISTS (
              SELECT 1 FROM bill_items ci
              WHERE ci.workspace_id = b.workspace_id AND ci.bill_id = b.id AND ci.category_id = c.id))))
  AND (COALESCE(cardinality(@umbrella_ids::uuid[]), 0) = 0 OR EXISTS (
       SELECT 1 FROM categories u
       WHERE u.workspace_id = b.workspace_id AND u.root_umbrella_id = ANY (@umbrella_ids::uuid[])
         AND (u.id = b.overview_category_id OR EXISTS (
              SELECT 1 FROM bill_items ui
              WHERE ui.workspace_id = b.workspace_id AND ui.bill_id = b.id AND ui.category_id = u.id))))
  AND (COALESCE(cardinality(@modifier_ids::uuid[]), 0) = 0
       OR EXISTS (SELECT 1 FROM bill_modifiers bm
                  WHERE bm.workspace_id = b.workspace_id AND bm.bill_id = b.id
                    AND bm.modifier_id = ANY (@modifier_ids::uuid[]))
       OR EXISTS (SELECT 1 FROM bill_items mi
                  JOIN bill_item_modifiers im ON im.workspace_id = mi.workspace_id AND im.bill_item_id = mi.id
                  WHERE mi.workspace_id = b.workspace_id AND mi.bill_id = b.id
                    AND im.modifier_id = ANY (@modifier_ids::uuid[])))
ORDER BY b.accounting_month DESC, b.transaction_date DESC, b.bill_number DESC, b.id
LIMIT @row_limit OFFSET @row_offset;

-- name: InsertBillItems :copyfrom
INSERT INTO bill_items (
    id, workspace_id, bill_id, sort_order, raw_name, normalized_raw_name, display_name,
    category_id, quantity, gross_amount_minor, discount_amount_minor, split_divisor,
    my_share_amount_minor, effective_amount_minor, effective_base_amount_minor
) VALUES (
    @id, @workspace_id, @bill_id, @sort_order, @raw_name, @normalized_raw_name, @display_name,
    @category_id, @quantity, @gross_amount_minor, @discount_amount_minor, @split_divisor,
    @my_share_amount_minor, @effective_amount_minor, @effective_base_amount_minor
);

-- name: DeleteBillItems :execrows
DELETE FROM bill_items WHERE workspace_id = @workspace_id AND bill_id = @bill_id;

-- name: ListBillItems :many
SELECT * FROM bill_items
WHERE workspace_id = @workspace_id AND bill_id = @bill_id
ORDER BY sort_order, id;

-- name: ListBillItemsForBills :many
SELECT * FROM bill_items
WHERE workspace_id = @workspace_id AND bill_id = ANY (@bill_ids::uuid[])
ORDER BY bill_id, sort_order, id;

-- name: InsertBillItemModifiers :copyfrom
INSERT INTO bill_item_modifiers (workspace_id, bill_item_id, modifier_id)
VALUES (@workspace_id, @bill_item_id, @modifier_id);

-- name: ListItemModifiersForBills :many
SELECT im.bill_item_id, im.modifier_id
FROM bill_item_modifiers im
JOIN bill_items i ON i.workspace_id = im.workspace_id AND i.id = im.bill_item_id
WHERE im.workspace_id = @workspace_id AND i.bill_id = ANY (@bill_ids::uuid[])
ORDER BY im.bill_item_id, im.modifier_id;

-- name: InsertBillModifiers :copyfrom
INSERT INTO bill_modifiers (workspace_id, bill_id, modifier_id)
VALUES (@workspace_id, @bill_id, @modifier_id);

-- name: DeleteBillModifiers :execrows
DELETE FROM bill_modifiers WHERE workspace_id = @workspace_id AND bill_id = @bill_id;

-- name: ListBillModifiersForBills :many
SELECT bill_id, modifier_id FROM bill_modifiers
WHERE workspace_id = @workspace_id AND bill_id = ANY (@bill_ids::uuid[])
ORDER BY bill_id, modifier_id;
