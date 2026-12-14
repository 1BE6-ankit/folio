-- Folio schema 4/6: recurring templates (Rent, BVG, SIM, Urban Sports Club, ...).

CREATE TABLE IF NOT EXISTS recurring_templates (
    id                    uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id          uuid        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    name                  text        NOT NULL,
    merchant_name         text        NOT NULL,
    overview_display_name text,
    category_id           uuid        NOT NULL,
    default_amount_minor  bigint      NOT NULL,
    currency_code         char(3)     NOT NULL DEFAULT 'EUR',
    day_of_month          int         NOT NULL,
    note                  text,
    is_active             boolean     NOT NULL DEFAULT TRUE,
    created_at            timestamptz NOT NULL DEFAULT now(),
    updated_at            timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT recurring_templates_workspace_id_key UNIQUE (workspace_id, id),
    CONSTRAINT recurring_templates_category_fk FOREIGN KEY (workspace_id, category_id)
        REFERENCES categories (workspace_id, id),
    CONSTRAINT recurring_templates_name_len CHECK (char_length(name) BETWEEN 1 AND 120 AND name = btrim(name)),
    CONSTRAINT recurring_templates_merchant_len CHECK (char_length(merchant_name) BETWEEN 1 AND 200),
    CONSTRAINT recurring_templates_overview_len CHECK (overview_display_name IS NULL OR char_length(overview_display_name) BETWEEN 1 AND 200),
    CONSTRAINT recurring_templates_amount_bound CHECK (default_amount_minor BETWEEN -10000000000000 AND 10000000000000),
    CONSTRAINT recurring_templates_currency_fmt CHECK (currency_code ~ '^[A-Z]{3}$'),
    CONSTRAINT recurring_templates_day CHECK (day_of_month BETWEEN 1 AND 31),
    CONSTRAINT recurring_templates_note_len CHECK (note IS NULL OR char_length(note) <= 2000)
);
CREATE INDEX IF NOT EXISTS recurring_templates_ws_active_idx ON recurring_templates (workspace_id, is_active, day_of_month);
CREATE INDEX IF NOT EXISTS recurring_templates_ws_category_idx ON recurring_templates (workspace_id, category_id);
CREATE OR REPLACE TRIGGER recurring_templates_set_updated_at
    BEFORE UPDATE ON recurring_templates FOR EACH ROW EXECUTE FUNCTION folio_set_updated_at();
