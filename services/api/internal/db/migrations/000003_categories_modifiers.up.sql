-- Folio schema 3/6: unlimited-depth category tree (ltree) and modifiers.
--
-- Tenant isolation is enforced by the database itself: every cross-table
-- reference is a composite (workspace_id, id) foreign key, so a row can never
-- point at another workspace's category / bill / modifier even if an
-- application query forgot a filter.
--
-- Tree integrity:
--   * BEFORE INSERT trigger derives path / depth / root_umbrella_id from the
--     parent (clients never send them).
--   * Deferred constraint trigger re-validates every inserted / moved node and
--     its direct children at COMMIT, so a subtree move must rewrite all
--     descendants in the same transaction. Consistent paths imply no cycles.
--   * parent FK uses NO ACTION (checked at end of statement) rather than
--     RESTRICT so that deleting a whole workspace can cascade through the tree;
--     for ordinary deletes it still refuses to orphan children.

CREATE TABLE IF NOT EXISTS categories (
    id                  uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id        uuid        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    parent_id           uuid,
    root_umbrella_id    uuid        NOT NULL,
    path                ltree       NOT NULL,
    depth               int         NOT NULL DEFAULT 0,
    name                text        NOT NULL,
    color_hex           char(7),
    icon                text,
    include_in_baseline boolean     NOT NULL DEFAULT TRUE,
    sort_order          int         NOT NULL DEFAULT 0,
    archived_at         timestamptz,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT categories_workspace_id_key UNIQUE (workspace_id, id),
    CONSTRAINT categories_parent_fk FOREIGN KEY (workspace_id, parent_id)
        REFERENCES categories (workspace_id, id),
    CONSTRAINT categories_root_fk FOREIGN KEY (workspace_id, root_umbrella_id)
        REFERENCES categories (workspace_id, id) DEFERRABLE INITIALLY DEFERRED,
    CONSTRAINT categories_not_self_parent CHECK (parent_id IS NULL OR parent_id <> id),
    CONSTRAINT categories_root_shape CHECK (
        (parent_id IS NULL AND depth = 0 AND root_umbrella_id = id)
        OR (parent_id IS NOT NULL AND depth > 0)),
    CONSTRAINT categories_depth_matches_path CHECK (nlevel(path) = depth + 1),
    CONSTRAINT categories_path_ends_with_self CHECK (subpath(path, -1) = folio_category_label(id)),
    CONSTRAINT categories_depth_bound CHECK (depth <= 64),
    CONSTRAINT categories_root_has_color CHECK (parent_id IS NOT NULL OR color_hex IS NOT NULL),
    CONSTRAINT categories_color_fmt CHECK (color_hex IS NULL OR color_hex ~ '^#[0-9A-F]{6}$'),
    CONSTRAINT categories_name_len CHECK (char_length(name) BETWEEN 1 AND 80 AND name = btrim(name)),
    CONSTRAINT categories_icon_len CHECK (icon IS NULL OR char_length(icon) BETWEEN 1 AND 64)
);

CREATE INDEX IF NOT EXISTS categories_ws_path_gist ON categories USING gist (workspace_id, path);
CREATE INDEX IF NOT EXISTS categories_ws_parent_sort_idx ON categories (workspace_id, parent_id, sort_order);
CREATE INDEX IF NOT EXISTS categories_ws_root_idx ON categories (workspace_id, root_umbrella_id);
-- Sibling names are unique (case-insensitive) among active categories; this is
-- what makes inline "create while tagging" idempotent.
CREATE UNIQUE INDEX IF NOT EXISTS categories_sibling_name_uq
    ON categories (workspace_id, parent_id, lower(name)) NULLS NOT DISTINCT
    WHERE archived_at IS NULL;

CREATE OR REPLACE TRIGGER categories_set_updated_at
    BEFORE UPDATE ON categories FOR EACH ROW EXECUTE FUNCTION folio_set_updated_at();

CREATE OR REPLACE FUNCTION folio_categories_derive_tree() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    p record;
BEGIN
    IF NEW.parent_id IS NULL THEN
        NEW.root_umbrella_id := NEW.id;
        NEW.depth := 0;
        NEW.path := folio_category_label(NEW.id);
        RETURN NEW;
    END IF;
    SELECT c.path, c.depth, c.root_umbrella_id, c.archived_at INTO p
    FROM categories c
    WHERE c.workspace_id = NEW.workspace_id AND c.id = NEW.parent_id;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'parent category % does not exist in workspace %', NEW.parent_id, NEW.workspace_id
            USING ERRCODE = 'foreign_key_violation';
    END IF;
    IF p.archived_at IS NOT NULL THEN
        RAISE EXCEPTION 'parent category % is archived', NEW.parent_id USING ERRCODE = 'check_violation';
    END IF;
    NEW.root_umbrella_id := p.root_umbrella_id;
    NEW.depth := p.depth + 1;
    NEW.path := p.path || folio_category_label(NEW.id);
    RETURN NEW;
END
$$;

CREATE OR REPLACE TRIGGER categories_derive_tree
    BEFORE INSERT ON categories FOR EACH ROW EXECUTE FUNCTION folio_categories_derive_tree();

CREATE OR REPLACE FUNCTION folio_categories_check_tree() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    cur categories%ROWTYPE;
    par categories%ROWTYPE;
BEGIN
    SELECT * INTO cur FROM categories WHERE id = NEW.id;
    IF NOT FOUND THEN
        RETURN NULL; -- deleted later in the same transaction
    END IF;
    IF cur.parent_id IS NULL THEN
        IF cur.path <> folio_category_label(cur.id) OR cur.depth <> 0 OR cur.root_umbrella_id <> cur.id THEN
            RAISE EXCEPTION 'category tree inconsistent at root %', cur.id USING ERRCODE = 'integrity_constraint_violation';
        END IF;
    ELSE
        SELECT * INTO par FROM categories WHERE workspace_id = cur.workspace_id AND id = cur.parent_id;
        IF NOT FOUND
           OR cur.path <> par.path || folio_category_label(cur.id)
           OR cur.depth <> par.depth + 1
           OR cur.root_umbrella_id <> par.root_umbrella_id THEN
            RAISE EXCEPTION 'category tree inconsistent at %', cur.id USING ERRCODE = 'integrity_constraint_violation';
        END IF;
    END IF;
    IF EXISTS (
        SELECT 1 FROM categories ch
        WHERE ch.workspace_id = cur.workspace_id AND ch.parent_id = cur.id
          AND (ch.path <> cur.path || folio_category_label(ch.id)
               OR ch.depth <> cur.depth + 1
               OR ch.root_umbrella_id <> cur.root_umbrella_id)
    ) THEN
        RAISE EXCEPTION 'descendants of category % were not moved with it', cur.id
            USING ERRCODE = 'integrity_constraint_violation';
    END IF;
    RETURN NULL;
END
$$;

DROP TRIGGER IF EXISTS categories_check_tree ON categories;
CREATE CONSTRAINT TRIGGER categories_check_tree
    AFTER INSERT OR UPDATE OF parent_id, path, depth, root_umbrella_id ON categories
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION folio_categories_check_tree();

CREATE TABLE IF NOT EXISTS modifiers (
    id           uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    name         text        NOT NULL,
    short_code   text        NOT NULL,
    color_hex    char(7)     NOT NULL,
    sort_order   int         NOT NULL DEFAULT 0,
    archived_at  timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT modifiers_workspace_id_key UNIQUE (workspace_id, id),
    CONSTRAINT modifiers_name_len CHECK (char_length(name) BETWEEN 1 AND 60 AND name = btrim(name)),
    CONSTRAINT modifiers_code_fmt CHECK (char_length(short_code) BETWEEN 1 AND 8 AND short_code !~ '\s'),
    CONSTRAINT modifiers_color_fmt CHECK (color_hex ~ '^#[0-9A-F]{6}$')
);
CREATE UNIQUE INDEX IF NOT EXISTS modifiers_ws_name_uq ON modifiers (workspace_id, lower(name));
CREATE UNIQUE INDEX IF NOT EXISTS modifiers_ws_code_uq ON modifiers (workspace_id, short_code) WHERE archived_at IS NULL;
CREATE INDEX IF NOT EXISTS modifiers_ws_sort_idx ON modifiers (workspace_id, sort_order);
CREATE OR REPLACE TRIGGER modifiers_set_updated_at
    BEFORE UPDATE ON modifiers FOR EACH ROW EXECUTE FUNCTION folio_set_updated_at();
