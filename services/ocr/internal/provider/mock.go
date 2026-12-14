package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/folio/folio/services/ocr/internal/receipt"
)

// MockRaw is the deterministic, model-shaped extraction the mock returns. It
// goes through the same normalizer as real model output, so mock-based tests
// exercise the German receipt parser: string amounts, a Preisvorteil line, a
// weight item, Pfand + Leergut, a coupon, and a total that reconciles.
const MockRaw = `{
  "merchant_name": "PENNY Markt GmbH",
  "transaction_date": "%s",
  "currency": "€",
  "lines": [
    {"text": "Bio Blattspinat", "amount": "1,99 A", "kind": "item", "page": 1, "suggested_category": "Vegetables", "confidence": 0.97},
    {"text": "Wassermelone", "amount": "4,49 A", "kind": "item", "page": 1, "suggested_category": "Fruits", "confidence": 0.95},
    {"text": "Preisvorteil", "amount": "0,50-", "kind": "discount", "page": 1},
    {"text": "Bananen", "quantity": "0,455 kg", "amount": "1,00 A", "kind": "item", "page": 1, "suggested_category": "Fruits", "confidence": 0.9},
    {"text": "ToiPa 8x150Bl", "amount": "3,45 B", "kind": "item", "page": 1, "suggested_category": "Household", "confidence": 0.88},
    {"text": "Milch 1,5%%", "quantity": "2", "amount": "2,38 A", "kind": "item", "page": 2, "suggested_category": "Dairy", "confidence": 0.93},
    {"text": "Pfand", "amount": "0,25 B", "kind": "deposit", "page": 2, "suggested_category": "Drinks", "confidence": 0.99},
    {"text": "Leergut", "amount": "0,75-", "kind": "deposit_return", "page": 2, "suggested_category": "Drinks", "confidence": 0.99},
    {"text": "SUMME", "amount": "12,31", "kind": "ignore", "page": 2}
  ],
  "total": "12,31"
}`

// Mock returns MockRaw for any input (no network, instant).
type Mock struct {
	// Date is the receipt date; zero means today (UTC).
	Date time.Time
}

func (m *Mock) Name() string { return "mock" }

func (m *Mock) Extract(ctx context.Context, images []ImageInput, _ []string) (*ExtractedReceipt, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(images) == 0 {
		return nil, fmt.Errorf("%w: no images", ErrUnsupportedInput)
	}
	d := m.Date
	if d.IsZero() {
		d = time.Now().UTC()
	}
	var raw receipt.RawReceipt
	if err := json.Unmarshal([]byte(fmt.Sprintf(MockRaw, d.Format("02.01.2006"))), &raw); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBadOutput, err)
	}
	r := receipt.Normalize(raw, 1)
	return &r, nil
}
