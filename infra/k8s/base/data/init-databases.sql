-- Runs once on first Postgres boot (docker-entrypoint-initdb.d, via psql).
-- Creates the Keycloak database next to the Folio application database.
-- A .sql file (not .sh) so it needs no execute bit on bind mounts.
SELECT 'CREATE DATABASE keycloak'
WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = 'keycloak')\gexec
