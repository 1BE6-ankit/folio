// Package server exposes the internal HTTP API of services/ocr:
//
//	POST /internal/v1/extract   images (base64) + category hints -> ExtractedReceipt
//	GET  /healthz               liveness (constant time)
//	GET  /statusz               provider status (Ollama reachable / model / vision)
//	GET  /readyz                readiness (never depends on Ollama being up)
package server

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/folio/folio/services/ocr/internal/provider"
)

// Limits on one extraction request.
const (
	MaxImages     = 20
	MaxImageBytes = 15 << 20
	MaxHints      = 300
)

// Options configures the handler.
type Options struct {
	Provider        provider.OCRProvider
	InternalToken   string
	MaxConcurrency  int
	MaxRequestBytes int64
	// Status reports backend health for /healthz (optional).
	Status func(ctx context.Context) any
	Logger *slog.Logger
}

// ExtractImage is one page in the request.
type ExtractImage struct {
	DataBase64  string `json:"data_base64"`
	ContentType string `json:"content_type"`
	PageOrder   int    `json:"page_order"`
}

// ExtractRequest is the POST /internal/v1/extract body (contract v1).
type ExtractRequest struct {
	Images        []ExtractImage `json:"images"`
	CategoryHints []string       `json:"category_hints"`
}

// ExtractResponse is the success body (contract v1).
type ExtractResponse struct {
	Provider   string                     `json:"provider"`
	DurationMS int64                      `json:"duration_ms"`
	Receipt    *provider.ExtractedReceipt `json:"receipt"`
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]apiError{"error": {Code: code, Message: msg}})
}

// New returns the root handler.
func New(o Options) http.Handler {
	if o.MaxConcurrency <= 0 {
		o.MaxConcurrency = 1
	}
	if o.MaxRequestBytes <= 0 {
		o.MaxRequestBytes = 80 << 20
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	sem := make(chan struct{}, o.MaxConcurrency)
	mux := http.NewServeMux()
	// /healthz is the liveness probe: constant time, never touches Ollama.
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "folio-ocr", "provider": o.Provider.Name()})
	})
	// /statusz reports backend health (Ollama reachable, model pulled, vision).
	mux.HandleFunc("GET /statusz", func(w http.ResponseWriter, r *http.Request) {
		body := map[string]any{"status": "ok", "service": "folio-ocr", "provider": o.Provider.Name()}
		if o.Status != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			body["backend"] = o.Status(ctx)
		}
		writeJSON(w, http.StatusOK, body)
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})
	mux.HandleFunc("POST /internal/v1/extract", func(w http.ResponseWriter, r *http.Request) {
		if o.InternalToken != "" {
			got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			if subtle.ConstantTimeCompare([]byte(got), []byte(o.InternalToken)) != 1 {
				writeErr(w, http.StatusUnauthorized, "unauthorized", "missing or invalid internal token")
				return
			}
		}
		r.Body = http.MaxBytesReader(w, r.Body, o.MaxRequestBytes)
		var req ExtractRequest
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				writeErr(w, http.StatusRequestEntityTooLarge, "payload_too_large", "request body too large")
				return
			}
			writeErr(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
			return
		}
		if len(req.Images) == 0 || len(req.Images) > MaxImages {
			writeErr(w, http.StatusBadRequest, "bad_request", "send 1-20 images")
			return
		}
		if len(req.CategoryHints) > MaxHints {
			req.CategoryHints = req.CategoryHints[:MaxHints]
		}
		images := make([]provider.ImageInput, len(req.Images))
		for i, img := range req.Images {
			data, err := base64.StdEncoding.DecodeString(img.DataBase64)
			if err != nil || len(data) == 0 {
				writeErr(w, http.StatusBadRequest, "bad_request", "images must be non-empty standard base64")
				return
			}
			if len(data) > MaxImageBytes {
				writeErr(w, http.StatusRequestEntityTooLarge, "payload_too_large", "an image exceeds 15 MiB")
				return
			}
			images[i] = provider.ImageInput{Data: data, ContentType: img.ContentType, PageOrder: img.PageOrder}
		}
		select {
		case sem <- struct{}{}:
			defer func() { <-sem }()
		case <-r.Context().Done():
			return
		}
		start := time.Now()
		rec, err := o.Provider.Extract(r.Context(), images, req.CategoryHints)
		dur := time.Since(start)
		if err != nil {
			status, code := statusFor(err)
			o.Logger.Warn("extraction failed", "provider", o.Provider.Name(), "pages", len(images), "duration_ms", dur.Milliseconds(), "code", code, "err", err)
			writeErr(w, status, code, err.Error())
			return
		}
		// Counts only: receipt contents are personal data and are not logged.
		o.Logger.Info("extraction completed", "provider", o.Provider.Name(), "pages", len(images), "items", len(rec.Items),
			"warnings", len(rec.Warnings), "duration_ms", dur.Milliseconds())
		writeJSON(w, http.StatusOK, ExtractResponse{Provider: o.Provider.Name(), DurationMS: dur.Milliseconds(), Receipt: rec})
	})
	return mux
}

func statusFor(err error) (int, string) {
	switch {
	case errors.Is(err, provider.ErrUnsupportedInput):
		return http.StatusUnsupportedMediaType, "unsupported_input"
	case errors.Is(err, provider.ErrNotImplemented):
		return http.StatusNotImplemented, "not_implemented"
	case errors.Is(err, provider.ErrModelMissing), errors.Is(err, provider.ErrNotVisionModel):
		return http.StatusServiceUnavailable, "model_unavailable"
	case errors.Is(err, provider.ErrUnavailable):
		return http.StatusServiceUnavailable, "provider_unavailable"
	case errors.Is(err, provider.ErrTimeout), errors.Is(err, context.DeadlineExceeded):
		return http.StatusGatewayTimeout, "timeout"
	case errors.Is(err, provider.ErrBadOutput):
		return http.StatusBadGateway, "bad_model_output"
	}
	return http.StatusInternalServerError, "internal_error"
}
