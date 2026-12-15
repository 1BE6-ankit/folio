// Package service implements Folio's use cases on top of the sqlc query layer
// and the pure domain packages. HTTP handlers stay thin: they decode, call a
// service method with the resolved Tenant, and encode the DTO it returns.
package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/folio/folio/services/api/internal/db"
	"github.com/folio/folio/services/api/internal/db/gen"
	"github.com/folio/folio/services/api/internal/domain/accounting"
	"github.com/folio/folio/services/api/internal/domain/categorytree"
	"github.com/folio/folio/services/api/internal/domain/money"
	"github.com/folio/folio/services/api/internal/fx"
	"github.com/folio/folio/services/api/internal/httpx"
	"github.com/folio/folio/services/api/internal/keycloak"
	"github.com/folio/folio/services/api/internal/media"
	"github.com/folio/folio/services/api/internal/ocrclient"
	"github.com/folio/folio/services/api/internal/storage"
)

// Config holds tunables.
type Config struct {
	SignedURLTTL          time.Duration // default 5m
	ExportTTL             time.Duration // default 7 days
	RecurringFutureMonths int           // how far ahead pending drafts may be materialized (default 1)
	MaxFilesPerUpload     int           // default 10

	ScanMaxAttempts  int           // OCR attempts per job (default 3)
	ScanRetryBackoff time.Duration // first retry delay, doubled each time (default 3s)
	ScanStaleAfter   time.Duration // processing jobs older than this are requeued (default 10m; > OCR client timeout)
	ScanPollEvery    time.Duration // worker poll interval (default 2s)
	SSEPollEvery     time.Duration // SSE job re-read interval (default 1s)
	SSEHeartbeat     time.Duration // SSE keep-alive comment interval (default 15s)
	ScanRetention    time.Duration // finished scan jobs (raw OCR output) are deleted after this (default 30 days)
}

// Service is the application core.
type Service struct {
	Pool  *pgxpool.Pool
	Q     *gen.Queries
	Store storage.Provider
	Media *media.Processor
	FX    fx.Provider
	IdP   keycloak.UserDeleter
	OCR   ocrclient.Extractor
	Log   *slog.Logger
	Now   func() time.Time
	Cfg   Config

	bgCtx    context.Context
	bgCancel context.CancelFunc
	bg       sync.WaitGroup // finite background jobs (exports)
	workers  sync.WaitGroup // long-lived loops (scan workers), stopped by their ctx
	scanWake chan struct{}
}

// New wires a Service. Call Close on shutdown to wait for background jobs.
func New(pool *pgxpool.Pool, store storage.Provider, mp *media.Processor, fxp fx.Provider, idp keycloak.UserDeleter, log *slog.Logger, cfg Config) *Service {
	if cfg.SignedURLTTL <= 0 {
		cfg.SignedURLTTL = 5 * time.Minute
	}
	if cfg.ExportTTL <= 0 {
		cfg.ExportTTL = 7 * 24 * time.Hour
	}
	if cfg.RecurringFutureMonths < 0 {
		cfg.RecurringFutureMonths = 0
	} else if cfg.RecurringFutureMonths == 0 {
		cfg.RecurringFutureMonths = 1
	}
	if cfg.MaxFilesPerUpload <= 0 {
		cfg.MaxFilesPerUpload = 10
	}
	if cfg.ScanMaxAttempts <= 0 {
		cfg.ScanMaxAttempts = 3
	}
	if cfg.ScanRetryBackoff <= 0 {
		cfg.ScanRetryBackoff = 3 * time.Second
	}
	if cfg.ScanStaleAfter <= 0 {
		cfg.ScanStaleAfter = 10 * time.Minute
	}
	if cfg.ScanPollEvery <= 0 {
		cfg.ScanPollEvery = 2 * time.Second
	}
	if cfg.SSEPollEvery <= 0 {
		cfg.SSEPollEvery = time.Second
	}
	if cfg.SSEHeartbeat <= 0 {
		cfg.SSEHeartbeat = 15 * time.Second
	}
	if cfg.ScanRetention <= 0 {
		cfg.ScanRetention = 30 * 24 * time.Hour
	}
	if log == nil {
		log = slog.Default()
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Service{Pool: pool, Q: gen.New(pool), Store: store, Media: mp, FX: fxp, IdP: idp, Log: log,
		Now: time.Now, Cfg: cfg, bgCtx: ctx, bgCancel: cancel, scanWake: make(chan struct{}, 1)}
}

// WaitBackground blocks until in-flight finite background jobs (exports)
// finish. Long-lived scan workers are not included.
func (s *Service) WaitBackground() { s.bg.Wait() }

// Close cancels background jobs and waits for them and for scan workers
// (whose context must be cancelled by the caller first).
func (s *Service) Close() {
	s.bgCancel()
	s.bg.Wait()
	s.workers.Wait()
}

// Tenant is the resolved caller + workspace of a /workspaces/{wid} request.
type Tenant struct {
	UserID       uuid.UUID
	WorkspaceID  uuid.UUID
	BaseCurrency string
	Role         string
}

// CanAdmin reports whether the caller may change workspace settings.
func (t Tenant) CanAdmin() bool { return t.Role == "owner" || t.Role == "admin" }

// ResolveTenant is the multi-tenant guard: the workspace is visible only
// through a membership row. Unknown and foreign workspaces are both 404.
func (s *Service) ResolveTenant(ctx context.Context, subject string, workspaceID uuid.UUID) (Tenant, error) {
	u, err := s.Q.GetUserBySub(ctx, subject)
	if err != nil {
		if db.IsNotFound(err) {
			return Tenant{}, httpx.NotFound("workspace")
		}
		return Tenant{}, err
	}
	w, err := s.Q.GetWorkspaceForMember(ctx, gen.GetWorkspaceForMemberParams{WorkspaceID: workspaceID, UserID: u.ID})
	if err != nil {
		if db.IsNotFound(err) {
			return Tenant{}, httpx.NotFound("workspace")
		}
		return Tenant{}, err
	}
	return Tenant{UserID: u.ID, WorkspaceID: w.ID, BaseCurrency: w.BaseCurrency, Role: w.Role}, nil
}

// tx runs fn in a transaction.
func (s *Service) tx(ctx context.Context, fn func(q *gen.Queries) error) error {
	return db.InTx(ctx, s.Pool, fn)
}

// mapDBError converts database / domain errors into API errors.
func mapDBError(err error, what string) error {
	var apiErr *httpx.Error
	switch {
	case err == nil:
		return nil
	case errors.As(err, &apiErr):
		return err
	case db.IsNotFound(err):
		return httpx.NotFound(what)
	case db.IsCode(err, db.CodeUniqueViolation):
		return httpx.Conflict("already_exists", what+" already exists")
	case db.IsCode(err, db.CodeForeignKeyViolation):
		return httpx.ValidationErr("a referenced "+what+" does not exist in this workspace or is still in use", err)
	case db.IsCode(err, db.CodeCheckViolation), db.IsCode(err, db.CodeIntegrityViolation):
		return httpx.ValidationErr(what+" violates a data integrity rule", err)
	}
	return mapDomainError(err)
}

func mapDomainError(err error) error {
	switch {
	case errors.Is(err, categorytree.ErrCycle), errors.Is(err, categorytree.ErrSelfParent):
		return httpx.Conflict("category_cycle", "a category cannot be moved under itself or its own descendant")
	case errors.Is(err, categorytree.ErrNotFound):
		return httpx.NotFound("category")
	case errors.Is(err, categorytree.ErrArchivedParent):
		return httpx.Validation("the parent category is archived")
	case errors.Is(err, categorytree.ErrTooDeep):
		return httpx.Validation(fmt.Sprintf("categories can be nested at most %d levels deep", categorytree.MaxDepth))
	case errors.Is(err, categorytree.ErrInvalidName), errors.Is(err, categorytree.ErrInvalidColor),
		errors.Is(err, categorytree.ErrRootNeedsColor):
		return httpx.ValidationErr(err.Error(), err)
	case errors.Is(err, accounting.ErrInvalidMonth):
		return httpx.ValidationErr("month must be YYYY-MM", err)
	case isAccountingErr(err):
		e := httpx.ValidationErr(err.Error(), err)
		var ie *accounting.ItemError
		if errors.As(err, &ie) {
			e = e.WithDetail("item_index", ie.Index)
		}
		return e
	}
	return err
}

func isAccountingErr(err error) bool {
	for _, target := range []error{
		accounting.ErrNegativeDiscount, accounting.ErrDiscountExceedsBase, accounting.ErrInvalidDivisor,
		accounting.ErrSplitAndShare, accounting.ErrShareOutOfRange, accounting.ErrMixedSplitLevels,
		accounting.ErrTooManyItems, money.ErrUnknownCurrency, money.ErrInvalidRate, money.ErrAmountOutOfRange,
	} {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}

func (s *Service) today() time.Time { return accounting.DateOnly(s.Now().UTC()) }

func (s *Service) currentMonth() string { return accounting.AccountingMonth(s.Now().UTC()) }

func lower(s string) string { return strings.ToLower(s) }

func nonNil[T any](v []T) []T {
	if v == nil {
		return []T{}
	}
	return v
}
