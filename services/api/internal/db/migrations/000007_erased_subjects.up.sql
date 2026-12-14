-- Folio schema 7: GDPR erasure tombstones.
-- After DELETE /me the caller's access token stays valid until it expires
-- (<= 5 min). Without a tombstone, GET /me with that token would silently
-- re-provision the erased account. Only a SHA-256 of the Keycloak subject is
-- kept (no personal data); Keycloak issues a new subject on re-registration.
CREATE TABLE IF NOT EXISTS erased_subjects (
    subject_hash text        PRIMARY KEY,
    erased_at    timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT erased_subjects_hash_fmt CHECK (subject_hash ~ '^[0-9a-f]{64}$')
);
