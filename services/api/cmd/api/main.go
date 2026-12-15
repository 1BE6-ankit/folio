// Command api is the Folio core backend (services/api).
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"

	"github.com/folio/folio/services/api/internal/api"
	"github.com/folio/folio/services/api/internal/auth"
	"github.com/folio/folio/services/api/internal/config"
	"github.com/folio/folio/services/api/internal/db"
	"github.com/folio/folio/services/api/internal/fx"
	"github.com/folio/folio/services/api/internal/keycloak"
	"github.com/folio/folio/services/api/internal/media"
	"github.com/folio/folio/services/api/internal/ocrclient"
	"github.com/folio/folio/services/api/internal/service"
	"github.com/folio/folio/services/api/internal/storage"
)

func main() {
	if err := run(); err != nil {
		slog.Error("folio-api exited with error", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: parseLevel(cfg.LogLevel)}))
	slog.SetDefault(logger)
	if cfg.DatabaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cfg.MigrateOnStart {
		v, err := db.MigrateUp(cfg.DatabaseURL)
		if err != nil {
			return err
		}
		logger.Info("database migrated", "version", v)
	}
	pool, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	store, err := newStorage(ctx, cfg)
	if err != nil {
		return err
	}

	var idp keycloak.UserDeleter
	if cfg.AdminClientSecret != "" {
		idp = &keycloak.Admin{BaseURL: cfg.KeycloakAdminBaseURL, Realm: cfg.KeycloakRealm, ClientID: cfg.AdminClientID, ClientSecret: cfg.AdminClientSecret}
	} else {
		logger.Warn("FOLIO_API_ADMIN_CLIENT_SECRET not set: account erasure cannot delete Keycloak identities")
	}

	svc := service.New(pool, store,
		media.New(media.Config{MaxEdge: cfg.ImageMaxEdge, Quality: cfg.ImageQuality, Format: cfg.MediaFormat, MaxBytes: cfg.UploadMaxBytes}),
		fx.NewCached(&fx.Frankfurter{BaseURL: cfg.FXProviderURL}), idp, logger,
		service.Config{SignedURLTTL: cfg.SignedURLTTL, ExportTTL: cfg.ExportTTL, RecurringFutureMonths: cfg.RecurringFutureMonths,
			ScanRetention: cfg.ScanRetention})
	// Workers stop on SIGTERM or when run returns for any other reason;
	// Close then waits for them and for in-flight exports.
	workerCtx, stopWorkers := context.WithCancel(ctx)
	defer func() { stopWorkers(); svc.Close() }()
	if cfg.OCRServiceURL != "" {
		svc.OCR = &ocrclient.Client{BaseURL: cfg.OCRServiceURL, Token: cfg.OCRInternalToken, Timeout: cfg.OCRClientTimeout}
		svc.StartScanWorkers(workerCtx, cfg.ScanWorkers)
	}

	// The key set lives as long as the process (background key refresh).
	verifier := auth.NewOIDCVerifier(context.Background(), cfg.KeycloakIssuerURL, cfg.KeycloakJWKSURL, cfg.KeycloakAudience)

	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	handler := api.NewRouter(api.Options{
		Service: svc, Verifier: verifier, AllowedOrigins: cfg.CORSAllowedOrigins, Registry: reg, Logger: logger,
		Ready: func(ctx context.Context) error { return pool.Ping(ctx) },
	})

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       2 * time.Minute, // multi-photo uploads on mobile networks
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       2 * time.Minute,
	}

	go janitor(ctx, svc, cfg, logger)

	if cfg.MetricsPort > 0 {
		metricsSrv := &http.Server{Addr: fmt.Sprintf(":%d", cfg.MetricsPort), Handler: api.MetricsHandler(reg), ReadHeaderTimeout: 10 * time.Second}
		go func() {
			logger.Info("folio-api metrics listening (internal)", "addr", metricsSrv.Addr)
			if err := metricsSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				logger.Error("metrics listener failed", "err", err)
			}
		}()
		defer metricsSrv.Close()
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("folio-api listening", "addr", srv.Addr, "issuer", cfg.KeycloakIssuerURL, "storage", store.Name())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()
	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	logger.Info("folio-api shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

func newStorage(ctx context.Context, cfg config.Config) (storage.Provider, error) {
	switch cfg.StorageProvider {
	case "gcs":
		return storage.NewGCS(ctx, cfg.S3Bucket)
	case "s3", "":
		s, err := storage.NewS3(storage.S3Config{Endpoint: cfg.S3Endpoint, PublicEndpoint: cfg.S3PublicEndpoint, Region: cfg.S3Region,
			Bucket: cfg.S3Bucket, AccessKey: cfg.S3AccessKey, SecretKey: cfg.S3SecretKey, UsePathStyle: cfg.S3UsePathStyle})
		if err != nil {
			return nil, err
		}
		if cfg.StorageEnsureBucket {
			if err := s.EnsureBucket(ctx); err != nil {
				return nil, err
			}
		}
		return s, nil
	}
	return nil, fmt.Errorf("unknown STORAGE_PROVIDER %q (want s3 or gcs)", cfg.StorageProvider)
}

func janitor(ctx context.Context, svc *service.Service, cfg config.Config, log *slog.Logger) {
	t := time.NewTicker(cfg.JanitorInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := svc.Janitor(ctx, cfg.OrphanUploadAge); err != nil {
				log.Warn("janitor run failed", "err", err)
			}
		}
	}
}

func parseLevel(s string) slog.Level {
	switch strings.ToLower(s) {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
