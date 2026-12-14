// Command ocr is the Folio OCR microservice (services/ocr).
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

	"github.com/folio/folio/services/ocr/internal/config"
	"github.com/folio/folio/services/ocr/internal/provider"
	"github.com/folio/folio/services/ocr/internal/server"
)

func main() {
	if err := run(); err != nil {
		slog.Error("folio-ocr exited with error", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	level := slog.LevelInfo
	if strings.EqualFold(cfg.LogLevel, "debug") {
		level = slog.LevelDebug
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(logger)

	var p provider.OCRProvider
	var status func(context.Context) any
	switch cfg.Provider {
	case config.ProviderOllama:
		o := provider.NewOllama(provider.OllamaConfig{BaseURL: cfg.OllamaBaseURL, Model: cfg.OllamaModel,
			Timeout: cfg.OllamaTimeout, Structured: cfg.OllamaStructured})
		p, status = o, func(ctx context.Context) any { return o.Status(ctx) }
	case config.ProviderMock:
		p = &provider.Mock{}
	case config.ProviderCloudStub:
		p = provider.CloudStub{}
	default:
		return fmt.Errorf("unknown OCR_PROVIDER %q", cfg.Provider)
	}
	if cfg.InternalToken == "" {
		logger.Warn("OCR_INTERNAL_TOKEN not set: /internal/v1/extract relies on network isolation only")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv := &http.Server{
		Addr: fmt.Sprintf(":%d", cfg.Port),
		Handler: server.New(server.Options{Provider: p, InternalToken: cfg.InternalToken, MaxConcurrency: cfg.MaxConcurrency,
			MaxRequestBytes: cfg.MaxRequestBytes, Status: status, Logger: logger}),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       time.Minute,
		// Must exceed the provider timeout so slow vision models can answer.
		WriteTimeout: cfg.OllamaTimeout + 30*time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		logger.Info("folio-ocr listening", "addr", srv.Addr, "provider", p.Name(), "ollama", cfg.OllamaBaseURL)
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
	logger.Info("folio-ocr shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
