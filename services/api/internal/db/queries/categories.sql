-- Unlimited-depth category tree. path / depth / root_umbrella_id are derived
-- by triggers on insert and rewritten set-wise by MoveCategorySubtree.

-- name: CreateCategory :one
INSERT INTO categories (workspace_id, parent_id, name, color_hex, icon, include_in_baseline, sort_order)
VALUES (@workspace_id, sqlc.narg('parent_id'), @name, sqlc.narg('color_hex'), sqlc.narg('icon'),
        @include_in_baseline, @sort_order)
RETURNING *;

-- name: GetCategory :one
SELECT * FROM categories WHERE workspace_id = @workspace_id AND id = @id;

-- name: GetActiveChildByName :one
-- Inline creation is idempotent: reuse an active sibling with the same name.
SELECT * FROM categories
WHERE workspace_id = @workspace_id
  AND parent_id IS NOT DISTINCT FROM sqlc.narg('parent_id')::uuid
  AND lower(name) = lower(@name)
  AND archived_at IS NULL;

-- name: ListCategories :many
SELECT * FROM categories
WHERE workspace_id = @workspace_id
  AND (sqlc.arg('include_archived')::bool OR archived_at IS NULL)
ORDER BY path;

-- name: ListUmbrellas :many
SELECT * FROM categories
WHERE workspace_id = @workspace_id AND parent_id IS NULL AND archived_at IS NULL
ORDER BY sort_order, lower(name);

-- name: ListCategorySubtree :many
SELECT c.* FROM categories c
JOIN categories a ON a.workspace_id = c.workspace_id AND a.id = @category_id
WHERE c.workspace_id = @workspace_id AND c.path <@ a.path
ORDER BY c.path;

-- name: LockCategoryTree :exec
-- Serializes structural changes (moves / deletes) within one workspace.
SELECT pg_advisory_xact_lock(hashtextextended('folio:categories:' || CAST(sqlc.arg('workspace_id')::uuid AS text), 0));

-- name: UpdateCategory :one
UPDATE categories
SET name                = COALESCE(sqlc.narg('name'), name),
    color_hex           = CASE WHEN sqlc.arg('clear_color')::bool THEN NULL
                               ELSE COALESCE(sqlc.narg('color_hex'), color_hex) END,
    icon                = COALESCE(sqlc.narg('icon'), icon),
    include_in_baseline = COALESCE(sqlc.narg('include_in_baseline'), include_in_baseline),
    sort_order          = COALESCE(sqlc.narg('sort_order'), sort_order)
WHERE workspace_id = @workspace_id AND id = @id
RETURNING *;

-- name: MoveCategorySubtree :execrows
-- Reparents a node and rewrites path / depth / root_umbrella_id for its whole
-- subtree in one statement. new_parent_id NULL turns the node into an umbrella
-- (root_color then fills a missing color). Returns 0 rows when the node or an
-- active target is missing or when the target lies inside the moved subtree,
-- so cycles are impossible even under concurrent moves. Call after
-- LockCategoryTree in the same transaction.
WITH node AS (
    SELECT n.id, n.path
    FROM categories n
    WHERE n.workspace_id = @workspace_id AND n.id = @category_id
),
target AS (
    SELECT t.path, t.root_umbrella_id
    FROM categories t, node
    WHERE t.workspace_id = @workspace_id
      AND t.id = sqlc.narg('new_parent_id')::uuid
      AND t.archived_at IS NULL
      AND NOT (t.path <@ node.path)
)
UPDATE categories c
SET parent_id = CASE WHEN c.id = node.id THEN sqlc.narg('new_parent_id')::uuid ELSE c.parent_id END,
    path = COALESCE((SELECT target.path FROM target), ''::ltree) || subpath(c.path, nlevel(node.path) - 1),
    depth = COALESCE((SELECT nlevel(target.path) FROM target), 0) + nlevel(c.path) - nlevel(node.path),
    root_umbrella_id = COALESCE((SELECT target.root_umbrella_id FROM target), node.id),
    color_hex = CASE WHEN c.id = node.id AND sqlc.narg('new_parent_id')::uuid IS NULL
                     THEN COALESCE(c.color_hex, sqlc.narg('root_color')::char(7))
                     ELSE c.color_hex END
FROM node
WHERE c.workspace_id = @workspace_id
  AND c.path <@ node.path
  AND (sqlc.narg('new_parent_id')::uuid IS NULL OR EXISTS (SELECT 1 FROM target));

-- name: ArchiveCategorySubtree :execrows
UPDATE categories c SET archived_at = now()
FROM categories a
WHERE a.workspace_id = @workspace_id AND a.id = @category_id
  AND c.workspace_id = @workspace_id AND c.path <@ a.path AND c.archived_at IS NULL;

-- name: UnarchiveCategory :one
UPDATE categories c SET archived_at = NULL
WHERE c.workspace_id = @workspace_id AND c.id = @id
  AND (c.parent_id IS NULL OR EXISTS (
      SELECT 1 FROM categories p
      WHERE p.workspace_id = c.workspace_id AND p.id = c.parent_id AND p.archived_at IS NULL))
RETURNING *;

-- name: CountCategorySubtreeUsage :one
WITH sub AS (
    SELECT c.id FROM categories c
    JOIN categories a ON a.workspace_id = c.workspace_id AND a.id = @category_id
    WHERE c.workspace_id = @workspace_id AND c.path <@ a.path
)
SELECT
    (SELECT count(*) FROM bill_items i WHERE i.workspace_id = @workspace_id AND i.category_id IN (SELECT id FROM sub))::bigint AS item_count,
    (SELECT count(*) FROM bills b WHERE b.workspace_id = @workspace_id AND b.overview_category_id IN (SELECT id FROM sub))::bigint AS bill_count,
    (SELECT count(*) FROM recurring_templates t WHERE t.workspace_id = @workspace_id AND t.category_id IN (SELECT id FROM sub))::bigint AS template_count,
    (SELECT count(*) FROM sub)::bigint AS category_count;

-- name: ReassignSubtreeItems :execrows
UPDATE bill_items i SET category_id = @target_id
FROM categories c, categories a
WHERE a.workspace_id = @workspace_id AND a.id = @category_id
  AND c.workspace_id = @workspace_id AND c.path <@ a.path
  AND i.workspace_id = @workspace_id AND i.category_id = c.id;

-- name: ReassignSubtreeBillOverviews :execrows
UPDATE bills b SET overview_category_id = @target_id
FROM categories c, categories a
WHERE a.workspace_id = @workspace_id AND a.id = @category_id
  AND c.workspace_id = @workspace_id AND c.path <@ a.path
  AND b.workspace_id = @workspace_id AND b.overview_category_id = c.id;

-- name: ReassignSubtreeTemplates :execrows
UPDATE recurring_templates t SET category_id = @target_id
FROM categories c, categories a
WHERE a.workspace_id = @workspace_id AND a.id = @category_id
  AND c.workspace_id = @workspace_id AND c.path <@ a.path
  AND t.workspace_id = @workspace_id AND t.category_id = c.id;

-- name: DeleteCategorySubtree :execrows
-- Fails with a FK violation if any bill / item / template still uses the
-- subtree; reassign first. Mapping history for the subtree cascades.
DELETE FROM categories c
USING categories a
WHERE a.workspace_id = @workspace_id AND a.id = @category_id
  AND c.workspace_id = @workspace_id AND c.path <@ a.path;

-- name: CountActiveCategoriesByIDs :one
SELECT count(*) FROM categories
WHERE workspace_id = @workspace_id AND id = ANY (@ids::uuid[]) AND archived_at IS NULL;
