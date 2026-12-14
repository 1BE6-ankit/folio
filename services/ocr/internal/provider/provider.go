// Package provider defines the pluggable OCRProvider interface and its
// implementations: Ollama (local vision models), Mock (tests / offline dev)
// and CloudStub (extension point for commercial vision APIs).
package provider

import (
	"context"
	"errors"

	"github.com/folio/folio/services/ocr/internal/receipt"
)

// ImageInput is one receipt page.
type ImageInput struct {
	Data        []byte
	ContentType string
	PageOrder   int
}

// Re-exported contract types.
type (
	ExtractedItem    = receipt.ExtractedItem
	ExtractedReceipt = receipt.ExtractedReceipt
)

// OCRProvider extracts a structured receipt from 1..N page images.
type OCRProvider interface {
	Name() string
	Extract(ctx context.Context, images []ImageInput, categoryHints []string) (*ExtractedReceipt, error)
}

// Typed errors, mapped to HTTP statuses by the server and to user-safe
// messages by services/api.
var (
	ErrUnsupportedInput = errors.New("provider: unsupported input")        // 415 (e.g. PDF for a vision model)
	ErrUnavailable      = errors.New("provider: backend unavailable")      // 503 (Ollama down)
	ErrModelMissing     = errors.New("provider: model not installed")      // 503
	ErrNotVisionModel   = errors.New("provider: model cannot read images") // 503
	ErrBadOutput        = errors.New("provider: unusable model output")    // 502
	ErrTimeout          = errors.New("provider: timed out")                // 504
	ErrNotImplemented   = errors.New("provider: not implemented")          // 501
)
