-- Folio schema 5/6: bills, line items, modifier links, attachments.
--
-- All money is BIGINT minor units. Derived totals are computed by the Go
-- accounting engine and persisted; a deferred constraint trigger re-checks the
-- bill <-> items identities at COMMIT so no code path can store drifting totals:
--   itemized bill:  gross = Σ item.gross
--                   total_discount = bill_discount + Σ item.discount
--                   effective = Σ item.effective, effective_base = Σ item.effective_base
--   every bill:     net = gross - total_discount
--   un-itemized:    overview_category_id is required

CREATE TABLE IF NOT EXISTS bill_number_counters (
    workspace_id     uuid    NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    accounting_month char(7) NOT NULL,
    last_number      int     NOT NULL DEFAULT 0,
    PRIMARY KEY (workspace_id, accounting_month),
    CONSTRAINT bill_number_counters_month_fmt CHECK (accounting_month ~ '^\d{4}-(0[1-9]|1[0-2])$'),
    CONSTRAINT bill_number_counters_positive CHECK (last_number >= 0)
);

CREATE TABLE IF NOT EXISTS bills (
    id                          uuid          PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id                uuid          NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    bill_number                 int           NOT NULL,
    merchant_name               text          NOT NULL,
    normalized_merchant         text          NOT NULL,
    overview_display_name       text,
    overview_category_id        uuid,
    note                        text,
    transaction_date            date          NOT NULL,
    accounting_date             date          NOT NULL,
    accounting_month            char(7)       GENERATED ALWAYS AS (folio_month_of(accounting_date)) STORED,
    currency_code               char(3)       NOT NULL DEFAULT 'EUR',
    exchange_rate               numeric(18,8) NOT NULL DEFAULT 1.0,
    bill_discount_minor         bigint        NOT NULL DEFAULT 0,
    total_discount_minor        bigint        NOT NULL DEFAULT 0,
    gross_amount_minor          bigint        NOT NULL,
    net_amount_minor            bigint        NOT NULL,
    split_divisor               numeric(6,2),
    my_share_amount_minor       bigint,
    effective_amount_minor      bigint        NOT NULL,
    effective_base_amount_minor bigint        NOT NULL,
    status                      text          NOT NULL DEFAULT 'confirmed',
    recurring_template_id       uuid,
    is_reconciled               boolean       NOT NULL DEFAULT FALSE,
    created_by                  uuid          REFERENCES users (id) ON DELETE SET NULL,
    created_at                  timestamptz   NOT NULL DEFAULT now(),
    updated_at                  timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT bills_workspace_id_key UNIQUE (workspace_id, id),
    CONSTRAINT bills_number_uq UNIQUE (workspace_id, accounting_month, bill_number),
    CONSTRAINT bills_overview_category_fk FOREIGN KEY (workspace_id, overview_category_id)
        REFERENCES categories (workspace_id, id),
    CONSTRAINT bills_recurring_template_fk FOREIGN KEY (workspace_id, recurring_template_id)
        REFERENCES recurring_templates (workspace_id, id) ON DELETE SET NULL (recurring_template_id),
    CONSTRAINT bills_number_positive CHECK (bill_number > 0),
    CONSTRAINT bills_merchant_len CHECK (char_length(merchant_name) BETWEEN 1 AND 200),
    CONSTRAINT bills_normalized_merchant_len CHECK (char_length(normalized_merchant) <= 200),
    CONSTRAINT bills_overview_len CHECK (overview_display_name IS NULL OR char_length(overview_display_name) BETWEEN 1 AND 200),
    CONSTRAINT bills_overview_needs_category CHECK (overview_display_name IS NULL OR overview_category_id IS NOT NULL),
    CONSTRAINT bills_note_len CHECK (note IS NULL OR char_length(note) <= 2000),
    CONSTRAINT bills_currency_fmt CHECK (currency_code ~ '^[A-Z]{3}$'),
    CONSTRAINT bills_rate_positive CHECK (exchange_rate > 0),
    CONSTRAINT bills_discounts CHECK (bill_discount_minor >= 0 AND total_discount_minor >= bill_discount_minor),
    CONSTRAINT bills_net_identity CHECK (net_amount_minor = gross_amount_minor - total_discount_minor),
    CONSTRAINT bills_split_valid CHECK (split_divisor IS NULL OR split_divisor >= 1),
    CONSTRAINT bills_split_xor_share CHECK (split_divisor IS NULL OR my_share_amount_minor IS NULL),
    CONSTRAINT bills_amount_bounds CHECK (
        gross_amount_minor BETWEEN -10000000000000 AND 10000000000000
        AND total_discount_minor <= 10000000000000
        AND net_amount_minor BETWEEN -10000000000000 AND 10000000000000
        AND effective_amount_minor BETWEEN -10000000000000 AND 10000000000000
        AND effective_base_amount_minor BETWEEN -10000000000000 AND 10000000000000),
    CONSTRAINT bills_status CHECK (status IN ('draft', 'pending_recurring', 'confirmed')),
    CONSTRAINT bills_pending_needs_template CHECK (status <> 'pending_recurring' OR recurring_template_id IS NOT NULL)
);
CREATE INDEX IF NOT EXISTS bills_ws_month_date_idx ON bills (workspace_id, accounting_month, transaction_date DESC);
CREATE INDEX IF NOT EXISTS bills_ws_merchant_idx ON bills (workspace_id, normalized_merchant);
CREATE INDEX IF NOT EXISTS bills_ws_overview_category_idx ON bills (workspace_id, overview_category_id) WHERE overview_category_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS bills_ws_open_status_idx ON bills (workspace_id, status, accounting_month) WHERE status <> 'confirmed';
-- One materialized bill per recurring template per accounting month (lazy
-- generation is idempotent under concurrency).
CREATE UNIQUE INDEX IF NOT EXISTS bills_recurring_month_uq
    ON bills (workspace_id, recurring_template_id, accounting_month) WHERE recurring_template_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS bills_search_trgm ON bills USING gin (
    lower(merchant_name || ' ' || coalesce(overview_display_name, '') || ' ' || coalesce(note, '')) gin_trgm_ops);
CREATE OR REPLACE TRIGGER bills_set_updated_at
    BEFORE UPDATE ON bills FOR EACH ROW EXECUTE FUNCTION folio_set_updated_at();

CREATE TABLE IF NOT EXISTS bill_items (
    id                          uuid          PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id                uuid          NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    bill_id                     uuid          NOT NULL,
    sort_order                  int           NOT NULL DEFAULT 0,
    raw_name                    text          NOT NULL,
    normalized_raw_name         text          NOT NULL,
    display_name                text,
    category_id                 uuid          NOT NULL,
    quantity                    numeric(10,3) NOT NULL DEFAULT 1,
    gross_amount_minor          bigint        NOT NULL,
    discount_amount_minor       bigint        NOT NULL DEFAULT 0,
    split_divisor               numeric(6,2),
    my_share_amount_minor       bigint,
    effective_amount_minor      bigint        NOT NULL,
    effective_base_amount_minor bigint        NOT NULL,
    created_at                  timestamptz   NOT NULL DEFAULT now(),
    updated_at                  timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT bill_items_workspace_id_key UNIQUE (workspace_id, id),
    CONSTRAINT bill_items_bill_fk FOREIGN KEY (workspace_id, bill_id)
        REFERENCES bills (workspace_id, id) ON DELETE CASCADE,
    CONSTRAINT bill_items_category_fk FOREIGN KEY (workspace_id, category_id)
        REFERENCES categories (workspace_id, id),
    CONSTRAINT bill_items_raw_name_len CHECK (char_length(raw_name) BETWEEN 1 AND 300),
    CONSTRAINT bill_items_normalized_len CHECK (char_length(normalized_raw_name) <= 300),
    CONSTRAINT bill_items_display_len CHECK (display_name IS NULL OR char_length(display_name) BETWEEN 1 AND 200),
    CONSTRAINT bill_items_quantity_positive CHECK (quantity > 0),
    CONSTRAINT bill_items_discount CHECK (discount_amount_minor >= 0 AND discount_amount_minor <= greatest(gross_amount_minor, 0)),
    CONSTRAINT bill_items_split_valid CHECK (split_divisor IS NULL OR split_divisor >= 1),
    CONSTRAINT bill_items_split_xor_share CHECK (split_divisor IS NULL OR my_share_amount_minor IS NULL),
    CONSTRAINT bill_items_amount_bounds CHECK (
        gross_amount_minor BETWEEN -10000000000000 AND 10000000000000
        AND effective_amount_minor BETWEEN -10000000000000 AND 10000000000000
        AND effective_base_amount_minor BETWEEN -10000000000000 AND 10000000000000)
);
CREATE INDEX IF NOT EXISTS bill_items_ws_bill_sort_idx ON bill_items (workspace_id, bill_id, sort_order);
CREATE INDEX IF NOT EXISTS bill_items_ws_category_idx ON bill_items (workspace_id, category_id);
CREATE INDEX IF NOT EXISTS bill_items_ws_normalized_idx ON bill_items (workspace_id, normalized_raw_name);
CREATE INDEX IF NOT EXISTS bill_items_normalized_trgm ON bill_items USING gin (normalized_raw_name gin_trgm_ops);
CREATE OR REPLACE TRIGGER bill_items_set_updated_at
    BEFORE UPDATE ON bill_items FOR EACH ROW EXECUTE FUNCTION folio_set_updated_at();

CREATE TABLE IF NOT EXISTS bill_item_modifiers (
    workspace_id uuid NOT NULL,
    bill_item_id uuid NOT NULL,
    modifier_id  uuid NOT NULL,
    PRIMARY KEY (bill_item_id, modifier_id),
    CONSTRAINT bill_item_modifiers_item_fk FOREIGN KEY (workspace_id, bill_item_id)
        REFERENCES bill_items (workspace_id, id) ON DELETE CASCADE,
    CONSTRAINT bill_item_modifiers_modifier_fk FOREIGN KEY (workspace_id, modifier_id)
        REFERENCES modifiers (workspace_id, id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS bill_item_modifiers_ws_modifier_idx ON bill_item_modifiers (workspace_id, modifier_id);

CREATE TABLE IF NOT EXISTS bill_modifiers (
    workspace_id uuid NOT NULL,
    bill_id      uuid NOT NULL,
    modifier_id  uuid NOT NULL,
    PRIMARY KEY (bill_id, modifier_id),
    CONSTRAINT bill_modifiers_bill_fk FOREIGN KEY (workspace_id, bill_id)
        REFERENCES bills (workspace_id, id) ON DELETE CASCADE,
    CONSTRAINT bill_modifiers_modifier_fk FOREIGN KEY (workspace_id, modifier_id)
        REFERENCES modifiers (workspace_id, id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS bill_modifiers_ws_modifier_idx ON bill_modifiers (workspace_id, modifier_id);

CREATE TABLE IF NOT EXISTS bill_attachments (
    id                uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id      uuid        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    bill_id           uuid,
    object_key        text        NOT NULL UNIQUE,
    original_filename text,
    content_type      text        NOT NULL,
    size_bytes        bigint      NOT NULL,
    width             int,
    height            int,
    page_order        int         NOT NULL DEFAULT 0,
    created_by        uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at        timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT bill_attachments_workspace_id_key UNIQUE (workspace_id, id),
    CONSTRAINT bill_attachments_bill_fk FOREIGN KEY (workspace_id, bill_id)
        REFERENCES bills (workspace_id, id) ON DELETE CASCADE,
    -- Object keys are namespaced by tenant: workspaces/<workspace_id>/...
    CONSTRAINT bill_attachments_key_scoped CHECK (object_key LIKE 'workspaces/' || workspace_id::text || '/%'),
    CONSTRAINT bill_attachments_content_type CHECK (content_type IN ('image/webp', 'image/jpeg', 'application/pdf')),
    CONSTRAINT bill_attachments_size CHECK (size_bytes > 0),
    CONSTRAINT bill_attachments_dims CHECK ((width IS NULL OR width > 0) AND (height IS NULL OR height > 0)),
    CONSTRAINT bill_attachments_page_order CHECK (page_order >= 0),
    CONSTRAINT bill_attachments_filename_len CHECK (original_filename IS NULL OR char_length(original_filename) <= 255)
);
CREATE INDEX IF NOT EXISTS bill_attachments_ws_bill_idx ON bill_attachments (workspace_id, bill_id, page_order);
CREATE INDEX IF NOT EXISTS bill_attachments_orphans_idx ON bill_attachments (created_at) WHERE bill_id IS NULL;

-- Bill <-> items integrity, checked at COMMIT.
CREATE OR REPLACE FUNCTION folio_bills_check_integrity() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    ws  uuid;
    bid uuid;
    b   bills%ROWTYPE;
    agg record;
BEGIN
    IF TG_TABLE_NAME = 'bills' THEN
        ws := NEW.workspace_id; bid := NEW.id;
    ELSIF TG_OP = 'DELETE' THEN
        ws := OLD.workspace_id; bid := OLD.bill_id;
    ELSE
        ws := NEW.workspace_id; bid := NEW.bill_id;
    END IF;
    SELECT * INTO b FROM bills WHERE workspace_id = ws AND id = bid;
    IF NOT FOUND THEN
        RETURN NULL; -- bill deleted in this transaction
    END IF;
    SELECT count(*) AS n,
           COALESCE(sum(gross_amount_minor), 0)          AS gross,
           COALESCE(sum(discount_amount_minor), 0)       AS discount,
           COALESCE(sum(effective_amount_minor), 0)      AS effective,
           COALESCE(sum(effective_base_amount_minor), 0) AS effective_base
      INTO agg
      FROM bill_items WHERE workspace_id = ws AND bill_id = bid;
    IF agg.n = 0 THEN
        IF b.overview_category_id IS NULL THEN
            RAISE EXCEPTION 'bill % has no line items and no overview category', bid USING ERRCODE = 'check_violation';
        END IF;
        IF b.total_discount_minor <> b.bill_discount_minor THEN
            RAISE EXCEPTION 'bill % total discount must equal bill discount without items', bid USING ERRCODE = 'check_violation';
        END IF;
    ELSIF agg.gross <> b.gross_amount_minor
       OR b.bill_discount_minor + agg.discount <> b.total_discount_minor
       OR agg.effective <> b.effective_amount_minor
       OR agg.effective_base <> b.effective_base_amount_minor THEN
        RAISE EXCEPTION 'bill % totals do not match its line items', bid USING ERRCODE = 'check_violation';
    END IF;
    RETURN NULL;
END
$$;

DROP TRIGGER IF EXISTS bills_check_integrity ON bills;
CREATE CONSTRAINT TRIGGER bills_check_integrity
    AFTER INSERT OR UPDATE ON bills
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION folio_bills_check_integrity();

DROP TRIGGER IF EXISTS bill_items_check_integrity ON bill_items;
CREATE CONSTRAINT TRIGGER bill_items_check_integrity
    AFTER INSERT OR UPDATE OR DELETE ON bill_items
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION folio_bills_check_integrity();
