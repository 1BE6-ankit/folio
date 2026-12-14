-- Folio schema 2/6: users, workspaces (tenants), membership, GDPR export jobs.

CREATE TABLE IF NOT EXISTS users (
    id           uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    keycloak_sub text        NOT NULL UNIQUE,
    email        text        NOT NULL,
    display_name text,
    locale       text        NOT NULL DEFAULT 'en-DE',
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    deleted_at   timestamptz,
    CONSTRAINT users_email_len        CHECK (char_length(email) BETWEEN 1 AND 320),
    CONSTRAINT users_display_name_len CHECK (display_name IS NULL OR char_length(display_name) <= 120),
    CONSTRAINT users_locale_fmt       CHECK (locale ~ '^[a-z]{2,3}(-[A-Z]{2})?$')
);
CREATE OR REPLACE TRIGGER users_set_updated_at
    BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION folio_set_updated_at();

CREATE TABLE IF NOT EXISTS workspaces (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    name          text        NOT NULL,
    base_currency char(3)     NOT NULL DEFAULT 'EUR',
    created_by    uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT workspaces_name_len      CHECK (char_length(name) BETWEEN 1 AND 120 AND name = btrim(name)),
    CONSTRAINT workspaces_currency_fmt  CHECK (base_currency ~ '^[A-Z]{3}$')
);
CREATE OR REPLACE TRIGGER workspaces_set_updated_at
    BEFORE UPDATE ON workspaces FOR EACH ROW EXECUTE FUNCTION folio_set_updated_at();

CREATE TABLE IF NOT EXISTS workspace_members (
    workspace_id uuid        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    user_id      uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role         text        NOT NULL DEFAULT 'member',
    created_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id, user_id),
    CONSTRAINT workspace_members_role CHECK (role IN ('owner', 'admin', 'member'))
);
CREATE INDEX IF NOT EXISTS workspace_members_user_idx ON workspace_members (user_id, workspace_id);

CREATE TABLE IF NOT EXISTS data_export_jobs (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id  uuid        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    requested_by  uuid        REFERENCES users (id) ON DELETE SET NULL,
    status        text        NOT NULL DEFAULT 'pending',
    object_key    text,
    size_bytes    bigint,
    error_message text,
    expires_at    timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    completed_at  timestamptz,
    CONSTRAINT data_export_jobs_status CHECK (status IN ('pending', 'processing', 'completed', 'failed', 'expired')),
    CONSTRAINT data_export_jobs_completed_has_object CHECK (status <> 'completed' OR object_key IS NOT NULL)
);
CREATE INDEX IF NOT EXISTS data_export_jobs_ws_created_idx ON data_export_jobs (workspace_id, created_at DESC);
CREATE INDEX IF NOT EXISTS data_export_jobs_expiry_idx ON data_export_jobs (expires_at) WHERE status = 'completed';
