-- name: CreateRecurringTemplate :one
INSERT INTO recurring_templates (workspace_id, name, merchant_name, overview_display_name, category_id,
                                 default_amount_minor, currency_code, day_of_month, note, is_active)
VALUES (@workspace_id, @name, @merchant_name, sqlc.narg('overview_display_name'), @category_id,
        @default_amount_minor, @currency_code, @day_of_month, sqlc.narg('note'), @is_active)
RETURNING *;

-- name: GetRecurringTemplate :one
SELECT * FROM recurring_templates WHERE workspace_id = @workspace_id AND id = @id;

-- name: ListRecurringTemplates :many
SELECT * FROM recurring_templates
WHERE workspace_id = @workspace_id
  AND (sqlc.arg('include_inactive')::bool OR is_active)
ORDER BY day_of_month, lower(name);

-- name: UpdateRecurringTemplate :one
UPDATE recurring_templates
SET name                  = @name,
    merchant_name         = @merchant_name,
    overview_display_name = sqlc.narg('overview_display_name'),
    category_id           = @category_id,
    default_amount_minor  = @default_amount_minor,
    currency_code         = @currency_code,
    day_of_month          = @day_of_month,
    note                  = sqlc.narg('note'),
    is_active             = @is_active
WHERE workspace_id = @workspace_id AND id = @id
RETURNING *;

-- name: DeleteRecurringTemplate :execrows
DELETE FROM recurring_templates WHERE workspace_id = @workspace_id AND id = @id;

-- name: ListTemplatesMissingBill :many
-- Active templates with no materialized bill in the month (lazy generation).
SELECT t.* FROM recurring_templates t
WHERE t.workspace_id = @workspace_id AND t.is_active
  AND NOT EXISTS (
      SELECT 1 FROM bills b
      WHERE b.workspace_id = t.workspace_id AND b.recurring_template_id = t.id
        AND b.accounting_month = @accounting_month::char(7))
ORDER BY t.day_of_month, lower(t.name);

-- name: ListPendingRecurringBills :many
SELECT * FROM bills
WHERE workspace_id = @workspace_id AND accounting_month = @accounting_month::char(7)
  AND status = 'pending_recurring'
ORDER BY transaction_date, bill_number;

-- name: GetRecurringBillForMonth :one
SELECT * FROM bills
WHERE workspace_id = @workspace_id AND recurring_template_id = @template_id
  AND accounting_month = @accounting_month::char(7);

-- name: LockRecurringMonth :exec
-- Serializes lazy materialization per (workspace, month): a unique violation
-- would abort the whole transaction, so concurrent requests queue instead.
SELECT pg_advisory_xact_lock(hashtextextended(
    'folio:recurring:' || CAST(sqlc.arg('workspace_id')::uuid AS text) || ':' || sqlc.arg('accounting_month')::text, 0));

-- name: DeletePendingBillsForTemplate :execrows
DELETE FROM bills
WHERE workspace_id = @workspace_id AND recurring_template_id = @template_id AND status = 'pending_recurring';
