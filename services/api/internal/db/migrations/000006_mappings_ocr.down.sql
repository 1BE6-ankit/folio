DROP TABLE IF EXISTS ocr_scan_jobs;
DROP TRIGGER IF EXISTS modifiers_purge_mappings ON modifiers;
DROP FUNCTION IF EXISTS folio_modifiers_purge_mappings();
DROP TABLE IF EXISTS item_mapping_history;
