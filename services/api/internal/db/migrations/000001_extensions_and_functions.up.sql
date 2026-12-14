-- Folio schema 1/6: extensions and shared helper functions.
-- All migrations are idempotent (IF NOT EXISTS / OR REPLACE) so a partially
-- applied migration can be re-run safely.

CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS ltree;
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS btree_gist; -- uuid columns inside GiST (workspace_id, path)

-- Maintains updated_at on every UPDATE.
CREATE OR REPLACE FUNCTION folio_set_updated_at() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    NEW.updated_at := now();
    RETURN NEW;
END
$$;

-- Canonical form of a modifier-id set: sorted ascending, de-duplicated.
-- Used to keep item_mapping_history's unique key independent of tag order.
CREATE OR REPLACE FUNCTION folio_sorted_uuid_array(ids uuid[]) RETURNS uuid[]
LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
    SELECT COALESCE(array_agg(DISTINCT x ORDER BY x), '{}'::uuid[]) FROM unnest(ids) AS x
$$;

-- YYYY-MM of a date, built only from IMMUTABLE functions so it can back a
-- generated column (to_char() is only STABLE).
CREATE OR REPLACE FUNCTION folio_month_of(d date) RETURNS char(7)
LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
    SELECT (lpad(extract(year FROM d)::int::text, 4, '0') || '-' || lpad(extract(month FROM d)::int::text, 2, '0'))::char(7)
$$;

-- ltree label of a category id: c_<32 hex chars>.
CREATE OR REPLACE FUNCTION folio_category_label(id uuid) RETURNS ltree
LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
    SELECT text2ltree('c_' || replace(id::text, '-', ''))
$$;
