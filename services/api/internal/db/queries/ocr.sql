-- Async OCR scan jobs.

-- name: CreateScanJob :one
INSERT INTO ocr_scan_jobs (workspace_id, created_by, attachment_ids, provider_used)
VALUES (@workspace_id, sqlc.narg('created_by'), @attachment_ids::uuid[], @provider_used)
RETURNING *;

-- name: GetScanJob :one
SELECT * FROM ocr_scan_jobs WHERE workspace_id = @workspace_id AND id = @id;

-- name: ClaimNextScanJob :one
-- Worker pickup: one pending job, skipping rows locked by other replicas.
UPDATE ocr_scan_jobs
SET status = 'processing', started_at = now(), attempts = attempts + 1
WHERE id = (
    SELECT j.id FROM ocr_scan_jobs j
    WHERE j.status = 'pending'
    ORDER BY j.created_at
    FOR UPDATE SKIP LOCKED
    LIMIT 1)
RETURNING *;

-- name: CompleteScanJob :one
UPDATE ocr_scan_jobs
SET status = 'completed', raw_result_json = @raw_result_json, provider_used = @provider_used,
    error_message = NULL, completed_at = now()
WHERE workspace_id = @workspace_id AND id = @id AND status = 'processing'
RETURNING *;

-- name: FailScanJob :one
-- error_message is shown to users: keep it free of upstream internals.
UPDATE ocr_scan_jobs
SET status = 'failed', error_message = @error_message,
    provider_used = COALESCE(sqlc.narg('provider_used')::text, provider_used), completed_at = now()
WHERE workspace_id = @workspace_id AND id = @id AND status IN ('pending', 'processing')
RETURNING *;

-- name: ListWorkspaceScanJobs :many
SELECT * FROM ocr_scan_jobs WHERE workspace_id = @workspace_id ORDER BY created_at;

-- name: RequeueStaleScanJobs :many
-- Jobs stuck in processing (crashed replica): retry, or fail after max_attempts.
UPDATE ocr_scan_jobs
SET status       = CASE WHEN attempts >= @max_attempts::int THEN 'failed' ELSE 'pending' END,
    error_message = CASE WHEN attempts >= @max_attempts::int THEN 'scan timed out' ELSE error_message END,
    completed_at = CASE WHEN attempts >= @max_attempts::int THEN now() ELSE NULL END
WHERE status = 'processing' AND started_at < @stale_before::timestamptz
RETURNING id, workspace_id, status;

-- name: TouchScanJob :execrows
-- Worker heartbeat before each OCR attempt: keeps a long-running (retrying)
-- job from being requeued as stale; 0 rows means it was taken away.
UPDATE ocr_scan_jobs SET started_at = now()
WHERE workspace_id = @workspace_id AND id = @id AND status = 'processing';

-- name: DeleteFinishedScanJobs :execrows
-- Data minimisation: finished scans keep raw OCR output (merchant, items,
-- prices); it is only needed while the user reviews the draft.
DELETE FROM ocr_scan_jobs
WHERE status IN ('completed', 'failed') AND completed_at < @before::timestamptz;
