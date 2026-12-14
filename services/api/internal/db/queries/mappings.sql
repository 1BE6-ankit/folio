-- Auto-learning item mappings (top-5 history per merchant + raw name).

-- name: UpsertMapping :one
-- Records one use of (merchant, raw name) -> (category, modifiers). modifier_ids
-- are canonicalized in SQL so tap order never creates duplicates.
INSERT INTO item_mapping_history (workspace_id, normalized_merchant, normalized_raw_name, category_id,
                                  modifier_ids, display_name, last_used_at)
VALUES (@workspace_id, @normalized_merchant, @normalized_raw_name, @category_id,
        folio_sorted_uuid_array(@modifier_ids::uuid[]), sqlc.narg('display_name'),
        COALESCE(sqlc.narg('used_at')::timestamptz, now()))
ON CONFLICT (workspace_id, normalized_merchant, normalized_raw_name, category_id, modifier_ids)
DO UPDATE SET use_count    = item_mapping_history.use_count + 1,
              last_used_at = GREATEST(item_mapping_history.last_used_at, EXCLUDED.last_used_at),
              display_name = EXCLUDED.display_name
RETURNING *;

-- name: PruneMappings :execrows
-- Keeps the 5 most recently used rows for one (merchant, raw name) key.
-- Ordering matches domain/mapping.Prune.
DELETE FROM item_mapping_history
WHERE id IN (
    SELECT h.id FROM item_mapping_history h
    WHERE h.workspace_id = @workspace_id
      AND h.normalized_merchant = @normalized_merchant
      AND h.normalized_raw_name = @normalized_raw_name
    ORDER BY h.last_used_at DESC, h.use_count DESC, h.id ASC
    OFFSET 5);

-- name: SuggestMappings :many
-- Up to 5 distinct targets for a raw name: same-merchant mappings first, then
-- most recent. Identical (category, modifiers) targets collapse to their best
-- row. Archived categories are never suggested. Ordering matches
-- domain/mapping.Rank; row 1 is the default mapping, rows 2-5 the chips.
SELECT t.id, t.workspace_id, t.normalized_merchant, t.normalized_raw_name, t.category_id,
       t.modifier_ids, t.display_name, t.use_count, t.last_used_at
FROM (
    SELECT DISTINCT ON (h.category_id, h.modifier_ids)
           h.id, h.workspace_id, h.normalized_merchant, h.normalized_raw_name, h.category_id,
           h.modifier_ids, h.display_name, h.use_count, h.last_used_at,
           (h.normalized_merchant = @normalized_merchant::text) AS merchant_match
    FROM item_mapping_history h
    JOIN categories c ON c.workspace_id = h.workspace_id AND c.id = h.category_id AND c.archived_at IS NULL
    WHERE h.workspace_id = @workspace_id AND h.normalized_raw_name = @normalized_raw_name
    ORDER BY h.category_id, h.modifier_ids,
             (h.normalized_merchant = @normalized_merchant::text) DESC,
             h.last_used_at DESC, h.use_count DESC, h.id ASC
) t
ORDER BY t.merchant_match DESC, t.last_used_at DESC, t.use_count DESC, t.id ASC
LIMIT 5;

-- name: ListMappingCandidates :many
-- Batch variant for OCR enrichment: every non-archived history row for a set of
-- raw names; rank per item in Go with domain/mapping.Rank.
SELECT h.* FROM item_mapping_history h
JOIN categories c ON c.workspace_id = h.workspace_id AND c.id = h.category_id AND c.archived_at IS NULL
WHERE h.workspace_id = @workspace_id AND h.normalized_raw_name = ANY (@normalized_raw_names::text[])
ORDER BY h.normalized_raw_name, h.last_used_at DESC;
