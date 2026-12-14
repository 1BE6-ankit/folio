// Package dbtest provisions an isolated, fully migrated PostgreSQL database per
// test. Point FOLIO_TEST_DATABASE_URL at a server where the user may CREATE
// DATABASE (`make test-db-up` starts one). Without it, DB tests are skipped —
// unless FOLIO_REQUIRE_DB=1 (CI / phase gates), which turns the skip into a
// failure so a missing database can never pass silently.
package dbtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/folio/folio/services/api/internal/db"
)

// EnvURL is the admin connection string for the test server.
const EnvURL = "FOLIO_TEST_DATABASE_URL"

// URL returns a fresh, migrated database URL (dropped on cleanup).
func URL(t testing.TB) string {
	t.Helper()
	admin := os.Getenv(EnvURL)
	if admin == "" {
		if os.Getenv("FOLIO_REQUIRE_DB") == "1" {
			t.Fatalf("%s is required (FOLIO_REQUIRE_DB=1)", EnvURL)
		}
		t.Skipf("%s not set; run `make test-db-up` to enable PostgreSQL integration tests", EnvURL)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var b [6]byte
	_, _ = rand.Read(b[:])
	name := "folio_t_" + hex.EncodeToString(b[:])

	conn, err := pgx.Connect(ctx, admin)
	if err != nil {
		t.Fatalf("dbtest: connect admin: %v", err)
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Fatalf("dbtest: create database: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		c, err := pgx.Connect(ctx, admin)
		if err != nil {
			t.Logf("dbtest: cleanup connect: %v", err)
			return
		}
		defer c.Close(ctx)
		if _, err := c.Exec(ctx, "DROP DATABASE IF EXISTS "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); err != nil {
			t.Logf("dbtest: drop %s: %v", name, err)
		}
	})

	u, err := url.Parse(admin)
	if err != nil {
		t.Fatalf("dbtest: parse url: %v", err)
	}
	u.Path = "/" + name
	return u.String()
}

// New returns a pool on a fresh database with all migrations applied.
func New(t testing.TB) *pgxpool.Pool {
	t.Helper()
	dsn := URL(t)
	if _, err := db.MigrateUp(dsn); err != nil {
		t.Fatalf("dbtest: migrate: %v", err)
	}
	pool, err := db.NewPool(context.Background(), dsn)
	if err != nil {
		t.Fatalf("dbtest: pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}
