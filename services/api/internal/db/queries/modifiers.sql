-- name: CreateModifier :one
INSERT INTO modifiers (workspace_id, name, short_code, color_hex, sort_order)
VALUES (@workspace_id, @name, @short_code, @color_hex, @sort_order)
RETURNING *;

-- name: GetModifier :one
SELECT * FROM modifiers WHERE workspace_id = @workspace_id AND id = @id;

-- name: ListModifiers :many
SELECT * FROM modifiers
WHERE workspace_id = @workspace_id
  AND (sqlc.arg('include_archived')::bool OR archived_at IS NULL)
ORDER BY sort_order, lower(name);

-- name: UpdateModifier :one
UPDATE modifiers
SET name       = COALESCE(sqlc.narg('name'), name),
    short_code = COALESCE(sqlc.narg('short_code'), short_code),
    color_hex  = COALESCE(sqlc.narg('color_hex'), color_hex),
    sort_order = COALESCE(sqlc.narg('sort_order'), sort_order)
WHERE workspace_id = @workspace_id AND id = @id
RETURNING *;

-- name: SetModifierArchived :one
UPDATE modifiers SET archived_at = CASE WHEN sqlc.arg('archived')::bool THEN now() ELSE NULL END
WHERE workspace_id = @workspace_id AND id = @id
RETURNING *;

-- name: DeleteModifier :execrows
DELETE FROM modifiers WHERE workspace_id = @workspace_id AND id = @id;

-- name: CountActiveModifiersByIDs :one
SELECT count(*) FROM modifiers
WHERE workspace_id = @workspace_id AND id = ANY (@ids::uuid[]) AND archived_at IS NULL;
