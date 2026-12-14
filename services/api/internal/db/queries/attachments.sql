-- Receipt images / PDFs. Binaries live in object storage; rows hold metadata.

-- name: CreateAttachment :one
INSERT INTO bill_attachments (id, workspace_id, bill_id, object_key, original_filename, content_type,
                              size_bytes, width, height, page_order, created_by)
VALUES (@id, @workspace_id, sqlc.narg('bill_id'), @object_key, sqlc.narg('original_filename'), @content_type,
        @size_bytes, sqlc.narg('width'), sqlc.narg('height'), @page_order, sqlc.narg('created_by'))
RETURNING *;

-- name: GetAttachment :one
SELECT * FROM bill_attachments WHERE workspace_id = @workspace_id AND id = @id;

-- name: ListAttachmentsByIDs :many
SELECT * FROM bill_attachments
WHERE workspace_id = @workspace_id AND id = ANY (@ids::uuid[])
ORDER BY array_position(@ids::uuid[], id);

-- name: ListAttachmentsForBills :many
SELECT * FROM bill_attachments
WHERE workspace_id = @workspace_id AND bill_id = ANY (@bill_ids::uuid[])
ORDER BY bill_id, page_order, created_at;

-- name: AssignAttachmentsToBill :execrows
-- Links uploaded (unlinked or already-linked-here) attachments to a bill in the
-- given order. Rows owned by another bill are left untouched (count mismatch
-- tells the caller).
UPDATE bill_attachments
SET bill_id = @bill_id::uuid, page_order = array_position(@ids::uuid[], id) - 1
WHERE workspace_id = @workspace_id AND id = ANY (@ids::uuid[])
  AND (bill_id IS NULL OR bill_id = @bill_id::uuid);

-- name: DetachAttachmentsNotIn :many
-- Attachments removed from a bill during edit; caller deletes their objects.
DELETE FROM bill_attachments
WHERE workspace_id = @workspace_id AND bill_id = @bill_id::uuid AND NOT (id = ANY (COALESCE(@keep_ids::uuid[], ARRAY[]::uuid[])))
RETURNING object_key;

-- name: DeleteAttachment :one
DELETE FROM bill_attachments WHERE workspace_id = @workspace_id AND id = @id
RETURNING object_key;

-- name: ListBillObjectKeys :many
SELECT object_key FROM bill_attachments WHERE workspace_id = @workspace_id AND bill_id = @bill_id::uuid;

-- name: ListWorkspaceObjectKeys :many
SELECT object_key FROM bill_attachments WHERE workspace_id = @workspace_id ORDER BY created_at;

-- name: DeleteOrphanAttachments :many
-- Uploads never linked to a bill (abandoned scans) older than the cutoff.
DELETE FROM bill_attachments
WHERE bill_attachments.bill_id IS NULL AND bill_attachments.created_at < @older_than
  AND NOT EXISTS (
      SELECT 1 FROM ocr_scan_jobs j
      WHERE j.workspace_id = bill_attachments.workspace_id
        AND bill_attachments.id = ANY (j.attachment_ids)
        AND j.status IN ('pending', 'processing'))
RETURNING workspace_id, object_key;
