package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/folio/folio/services/api/internal/db/gen"
)

// NewPool opens a pgx pool with Folio's custom types registered on every
// connection. Run MigrateUp first: the ltree extension must exist.
func NewPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("db: parse DATABASE_URL: %w", err)
	}
	cfg.AfterConnect = RegisterTypes
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.MaxConnIdleTime = 5 * time.Minute
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("db: open pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("db: ping: %w", err)
	}
	return pool, nil
}

// RegisterTypes registers extension types whose OIDs differ per database
// (ltree) so they encode/decode as Go strings in both text and binary format.
func RegisterTypes(ctx context.Context, conn *pgx.Conn) error {
	var oid uint32
	if err := conn.QueryRow(ctx, "SELECT 'ltree'::regtype::oid").Scan(&oid); err != nil {
		return fmt.Errorf("db: resolve ltree type (run migrations first): %w", err)
	}
	conn.TypeMap().RegisterType(&pgtype.Type{Name: "ltree", OID: oid, Codec: pgtype.LtreeCodec{}})
	return nil
}

// TxRunner is satisfied by *pgxpool.Pool and pgx.Tx.
type TxRunner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// InTx runs fn inside a transaction, committing on success. Deferred
// constraint triggers (tree + bill integrity) fire at Commit, so a violation
// surfaces as the returned error.
func InTx(ctx context.Context, db TxRunner, fn func(q *gen.Queries) error) (err error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback(ctx)
		}
	}()
	if err = fn(gen.New(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// PostgreSQL SQLSTATEs Folio maps to API errors.
const (
	CodeUniqueViolation     = "23505"
	CodeForeignKeyViolation = "23503"
	CodeCheckViolation      = "23514"
	CodeIntegrityViolation  = "23000"
)

// IsCode reports whether err is a PostgreSQL error with the given SQLSTATE.
func IsCode(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}

// IsNotFound reports whether err means "no row" (including tenant mismatch,
// which is indistinguishable by design).
func IsNotFound(err error) bool { return errors.Is(err, pgx.ErrNoRows) }
