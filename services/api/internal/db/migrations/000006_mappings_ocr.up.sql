-- Folio schema 6/6: auto-learning item mappings and OCR scan jobs.

CREATE TABLE IF NOT EXISTS item_mapping_history (
    id                  uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id        uuid        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    normalized_merchant text        NOT NULL DEFAULT '',
    normalized_raw_name text        NOT NULL,
    category_id         uuid        NOT NULL,
    modifier_ids        uuid[]      NOT NULL DEFAULT '{}',
    display_name        text,
    use_count           int         NOT NULL DEFAULT 1,
    last_used_at        timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT item_mapping_history_category_fk FOREIGN KEY (workspace_id, category_id)
        REFERENCES categories (workspace_id, id) ON DELETE CASCADE,
    CONSTRAINT item_mapping_history_raw_len CHECK (char_length(normalized_raw_name) BETWEEN 1 AND 300),
    CONSTRAINT item_mapping_history_display_len CHECK (display_name IS NULL OR char_length(display_name) BETWEEN 1 AND 200),
    CONSTRAINT item_mapping_history_use_count CHECK (use_count > 0),
    -- Canonical (sorted, distinct, NULL-free) modifier sets keep the unique key
    -- independent of the order modifiers were tapped in.
    CONSTRAINT item_mapping_history_modifiers_canonical CHECK (
        array_position(modifier_ids, NULL) IS NULL AND modifier_ids = folio_sorted_uuid_array(modifier_ids))
);
CREATE UNIQUE INDEX IF NOT EXISTS item_mapping_history_key_uq
    ON item_mapping_history (workspace_id, normalized_merchant, normalized_raw_name, category_id, modifier_ids);
CREATE INDEX IF NOT EXISTS item_mapping_history_lookup_idx
    ON item_mapping_history (workspace_id, normalized_raw_name, last_used_at DESC);

-- Modifier ids inside mapping history are an array (no FK); deleting a modifier
-- removes the mappings that referenced it. (Modifiers are normally archived.)
CREATE OR REPLACE FUNCTION folio_modifiers_purge_mappings() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM item_mapping_history
     WHERE workspace_id = OLD.workspace_id AND OLD.id = ANY (modifier_ids);
    RETURN NULL;
END
$$;
CREATE OR REPLACE TRIGGER modifiers_purge_mappings
    AFTER DELETE ON modifiers FOR EACH ROW EXECUTE FUNCTION folio_modifiers_purge_mappings();

CREATE TABLE IF NOT EXISTS ocr_scan_jobs (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id    uuid        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    created_by      uuid        REFERENCES users (id) ON DELETE SET NULL,
    attachment_ids  uuid[]      NOT NULL,
    provider_used   text        NOT NULL,
    status          text        NOT NULL DEFAULT 'pending',
    attempts        int         NOT NULL DEFAULT 0,
    raw_result_json jsonb,
    error_message   text,
    created_at      timestamptz NOT NULL DEFAULT now(),
    started_at      timestamptz,
    completed_at    timestamptz,
    CONSTRAINT ocr_scan_jobs_workspace_id_key UNIQUE (workspace_id, id),
    CONSTRAINT ocr_scan_jobs_status CHECK (status IN ('pending', 'processing', 'completed', 'failed')),
    CONSTRAINT ocr_scan_jobs_attachments CHECK (cardinality(attachment_ids) BETWEEN 1 AND 20 AND array_position(attachment_ids, NULL) IS NULL),
    CONSTRAINT ocr_scan_jobs_terminal_has_time CHECK ((status IN ('completed', 'failed')) = (completed_at IS NOT NULL)),
    CONSTRAINT ocr_scan_jobs_completed_has_result CHECK (status <> 'completed' OR raw_result_json IS NOT NULL),
    CONSTRAINT ocr_scan_jobs_attempts CHECK (attempts >= 0)
);
CREATE INDEX IF NOT EXISTS ocr_scan_jobs_ws_created_idx ON ocr_scan_jobs (workspace_id, created_at DESC);
CREATE INDEX IF NOT EXISTS ocr_scan_jobs_open_idx ON ocr_scan_jobs (created_at) WHERE status IN ('pending', 'processing');
