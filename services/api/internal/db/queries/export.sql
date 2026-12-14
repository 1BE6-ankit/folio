-- Full-workspace reads for the GDPR export.

-- name: ListWorkspaceBills :many
SELECT * FROM bills WHERE workspace_id = @workspace_id
ORDER BY accounting_month, bill_number, id;

-- name: ListWorkspaceMappings :many
SELECT * FROM item_mapping_history WHERE workspace_id = @workspace_id
ORDER BY normalized_merchant, normalized_raw_name, last_used_at DESC;

-- name: ListWorkspaceAttachments :many
SELECT * FROM bill_attachments WHERE workspace_id = @workspace_id
ORDER BY bill_id NULLS LAST, page_order, created_at;

-- name: GetWorkspace :one
SELECT * FROM workspaces WHERE id = @workspace_id;
