-- Users, workspaces, membership, GDPR export jobs.

-- name: CreateUserIfNotExists :one
-- Returns pgx.ErrNoRows when the user already exists (then use GetUserBySub).
INSERT INTO users (keycloak_sub, email, display_name, locale)
VALUES (@keycloak_sub, @email, sqlc.narg('display_name'), @locale)
ON CONFLICT (keycloak_sub) DO NOTHING
RETURNING *;

-- name: GetUserBySub :one
SELECT * FROM users WHERE keycloak_sub = @keycloak_sub AND deleted_at IS NULL;

-- name: GetUserByID :one
SELECT * FROM users WHERE id = @id AND deleted_at IS NULL;

-- name: UpdateUserProfile :one
UPDATE users
SET email        = COALESCE(sqlc.narg('email'), email),
    display_name = COALESCE(sqlc.narg('display_name'), display_name),
    locale       = COALESCE(sqlc.narg('locale'), locale)
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: DeleteUser :execrows
DELETE FROM users WHERE id = @id;

-- name: CreateWorkspace :one
INSERT INTO workspaces (name, base_currency, created_by)
VALUES (@name, @base_currency, @created_by)
RETURNING *;

-- name: AddWorkspaceMember :exec
INSERT INTO workspace_members (workspace_id, user_id, role)
VALUES (@workspace_id, @user_id, @role)
ON CONFLICT (workspace_id, user_id) DO UPDATE SET role = EXCLUDED.role;

-- name: GetWorkspaceForMember :one
-- The tenant guard: a workspace is only visible through a membership row.
SELECT w.*, m.role
FROM workspaces w
JOIN workspace_members m ON m.workspace_id = w.id
WHERE w.id = @workspace_id AND m.user_id = @user_id;

-- name: ListWorkspacesForUser :many
SELECT w.*, m.role
FROM workspaces w
JOIN workspace_members m ON m.workspace_id = w.id
WHERE m.user_id = @user_id
ORDER BY w.created_at, w.id;

-- name: UpdateWorkspace :one
UPDATE workspaces
SET name          = COALESCE(sqlc.narg('name'), name),
    base_currency = COALESCE(sqlc.narg('base_currency'), base_currency)
WHERE id = @workspace_id
RETURNING *;

-- name: CountWorkspaceBills :one
SELECT count(*) FROM bills WHERE workspace_id = @workspace_id;

-- name: ListSoleMemberWorkspaces :many
-- Workspaces that would be orphaned if the user were erased (GDPR Art. 17).
SELECT m.workspace_id
FROM workspace_members m
WHERE m.user_id = @user_id
  AND NOT EXISTS (
      SELECT 1 FROM workspace_members o
      WHERE o.workspace_id = m.workspace_id AND o.user_id <> m.user_id);

-- name: DeleteWorkspace :execrows
DELETE FROM workspaces WHERE id = @workspace_id;

-- name: CreateExportJob :one
INSERT INTO data_export_jobs (workspace_id, requested_by)
VALUES (@workspace_id, @requested_by)
RETURNING *;

-- name: GetExportJob :one
SELECT * FROM data_export_jobs WHERE workspace_id = @workspace_id AND id = @id;

-- name: MarkExportProcessing :one
UPDATE data_export_jobs SET status = 'processing'
WHERE workspace_id = @workspace_id AND id = @id AND status = 'pending'
RETURNING *;

-- name: CompleteExportJob :one
UPDATE data_export_jobs
SET status = 'completed', object_key = @object_key, size_bytes = @size_bytes,
    expires_at = @expires_at, completed_at = now()
WHERE workspace_id = @workspace_id AND id = @id
RETURNING *;

-- name: FailExportJob :exec
UPDATE data_export_jobs SET status = 'failed', error_message = @error_message, completed_at = now()
WHERE workspace_id = @workspace_id AND id = @id;

-- name: ExpireExportJobs :many
UPDATE data_export_jobs SET status = 'expired'
WHERE status = 'completed' AND expires_at < @now::timestamptz
RETURNING workspace_id, id, object_key;

-- name: InsertErasedSubject :exec
INSERT INTO erased_subjects (subject_hash) VALUES (@subject_hash) ON CONFLICT DO NOTHING;

-- name: IsSubjectErased :one
SELECT EXISTS (SELECT 1 FROM erased_subjects WHERE subject_hash = @subject_hash);

-- name: ListExportObjectKeys :many
SELECT object_key::text FROM data_export_jobs
WHERE workspace_id = @workspace_id AND object_key IS NOT NULL;

-- name: FailStaleExportJobs :many
-- Exports are built in-process; a job still pending/processing long after the
-- build timeout was orphaned by a restart. Fail it so the user can retry.
UPDATE data_export_jobs
SET status = 'failed', error_message = 'export was interrupted; please request a new one', completed_at = now()
WHERE status IN ('pending', 'processing') AND created_at < @stale_before::timestamptz
RETURNING workspace_id, id;
