// Package ocrclient calls services/ocr (POST /internal/v1/extract). The wire
// types are declared here on purpose: services/api and services/ocr are
// separate Go modules built independently (GOWORK=off), so they share the
// JSON contract (contract/ocr-extract.v1.json), not code.
package ocrclient

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Page is one receipt image sent for extraction.
type Page struct {
	Data        []byte
	ContentType string
	PageOrder   int
}

// Item mirrors the OCR ExtractedItem (minor units).
type Item struct {
	RawName           string  `json:"raw_name"`
	Quantity          float64 `json:"quantity"`
	GrossAmountMinor  int64   `json:"gross_amount_minor"`
	DiscountMinor     int64   `json:"discount_amount_minor"`
	SuggestedCategory string  `json:"suggested_category,omitempty"`
	Confidence        float64 `json:"confidence"`
	Page              int     `json:"page,omitempty"`
}

// Receipt mirrors the OCR ExtractedReceipt.
type Receipt struct {
	MerchantName      string   `json:"merchant_name"`
	TransactionDate   string   `json:"transaction_date"`
	CurrencyCode      string   `json:"currency_code"`
	BillDiscountMinor int64    `json:"bill_discount_minor"`
	Items             []Item   `json:"items"`
	RawTotalMinor     int64    `json:"raw_total_minor"`
	Warnings          []string `json:"warnings,omitempty"`
}

// Result is the extraction response.
type Result struct {
	Provider   string   `json:"provider"`
	DurationMS int64    `json:"duration_ms"`
	Receipt    *Receipt `json:"receipt"`
}

// Error is a failed extraction, classified by the OCR service's error code.
type Error struct {
	Status  int
	Code    string // unsupported_input, model_unavailable, provider_unavailable, timeout, bad_model_output, not_implemented, ...
	Message string
}

func (e *Error) Error() string { return fmt.Sprintf("ocr: %d %s: %s", e.Status, e.Code, e.Message) }

// Transient reports whether retrying later may succeed.
func (e *Error) Transient() bool {
	switch e.Code {
	case "provider_unavailable", "bad_model_output", "network":
		return true
	case "timeout", "model_unavailable", "not_implemented":
		// A model that exceeded the time limit will most likely do so again;
		// fail fast instead of making the user wait several more minutes.
		return false
	}
	return e.Status >= 500
}

// Extractor is implemented by Client (and fakes in tests).
type Extractor interface {
	Extract(ctx context.Context, pages []Page, categoryHints []string) (*Result, error)
}

// Client is the HTTP client for services/ocr.
type Client struct {
	BaseURL string
	Token   string        // optional shared secret (OCR_INTERNAL_TOKEN)
	Timeout time.Duration // must exceed the OCR service's provider timeout
	HTTP    *http.Client
}

type wireImage struct {
	DataBase64  string `json:"data_base64"`
	ContentType string `json:"content_type"`
	PageOrder   int    `json:"page_order"`
}

// Extract sends pages to the OCR service.
func (c *Client) Extract(ctx context.Context, pages []Page, hints []string) (*Result, error) {
	if c.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.Timeout)
		defer cancel()
	}
	imgs := make([]wireImage, len(pages))
	for i, p := range pages {
		imgs[i] = wireImage{DataBase64: base64.StdEncoding.EncodeToString(p.Data), ContentType: p.ContentType, PageOrder: p.PageOrder}
	}
	body, err := json.Marshal(map[string]any{"images": imgs, "category_hints": hints})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.BaseURL, "/")+"/internal/v1/extract", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	client := c.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil && !errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, ctx.Err() // caller cancelled (shutdown): not an OCR failure
		}
		code := "network"
		if errors.Is(err, context.DeadlineExceeded) {
			code = "timeout"
		}
		return nil, &Error{Status: 0, Code: code, Message: err.Error()}
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if err != nil {
		return nil, &Error{Code: "network", Message: err.Error()}
	}
	if res.StatusCode != http.StatusOK {
		var e struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(data, &e)
		if e.Error.Code == "" {
			e.Error.Code = fmt.Sprintf("http_%d", res.StatusCode)
		}
		return nil, &Error{Status: res.StatusCode, Code: e.Error.Code, Message: e.Error.Message}
	}
	var out Result
	if err := json.Unmarshal(data, &out); err != nil || out.Receipt == nil {
		return nil, &Error{Status: res.StatusCode, Code: "bad_model_output", Message: "malformed OCR response"}
	}
	return &out, nil
}
