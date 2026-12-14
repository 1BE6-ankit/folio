// Package receipt turns raw, model-shaped receipt text (amounts exactly as
// printed: "1,99", "0,25-", "1.234,56 A") into the exact minor-unit
// ExtractedReceipt contract. Money never passes through model arithmetic or
// JSON floats: every amount is parsed here, deterministically.
package receipt

import (
	"encoding/json"
	"strconv"
	"strings"
)

// ExtractedItem is one receipt line in minor units (wire contract v1).
type ExtractedItem struct {
	RawName           string  `json:"raw_name"`
	Quantity          float64 `json:"quantity"`
	GrossAmountMinor  int64   `json:"gross_amount_minor"`
	DiscountMinor     int64   `json:"discount_amount_minor"`
	SuggestedCategory string  `json:"suggested_category,omitempty"`
	Confidence        float64 `json:"confidence"`
	Page              int     `json:"page,omitempty"`
}

// ExtractedReceipt is the normalized extraction (wire contract v1).
type ExtractedReceipt struct {
	MerchantName      string          `json:"merchant_name"`
	TransactionDate   string          `json:"transaction_date"` // YYYY-MM-DD or "" when unreadable
	CurrencyCode      string          `json:"currency_code"`    // ISO 4217 or "" (caller falls back to its base currency)
	BillDiscountMinor int64           `json:"bill_discount_minor"`
	Items             []ExtractedItem `json:"items"`
	RawTotalMinor     int64           `json:"raw_total_minor"` // printed total, 0 when absent
	Warnings          []string        `json:"warnings,omitempty"`
}

// Line kinds the model classifies (keyword rules back them up).
const (
	KindItem          = "item"
	KindDiscount      = "discount"       // line discount for the item above (Rabatt, Preisvorteil)
	KindCoupon        = "coupon"         // cart-wide discount
	KindDeposit       = "deposit"        // Pfand charged
	KindDepositReturn = "deposit_return" // Leergut / Pfandrückgabe (negative)
	KindIgnore        = "ignore"         // totals, payment, VAT lines
	KindDetail        = "detail"         // "0,455 kg x 2,19 EUR/kg" under a product: sets its quantity
)

// RawLine is one line as the model (or the mock) reads it. Vision models
// transcribe whole printed rows reliably but misalign separate name / amount
// columns, so Row (the verbatim row) wins when present: Go splits it into
// name, amount and quantity itself. Text / Amount / Quantity are the
// fallback (and what the mock uses).
type RawLine struct {
	Row               string   `json:"row"`
	Text              string   `json:"text"`
	Quantity          Flex     `json:"quantity"`
	Amount            Flex     `json:"amount"`
	Kind              string   `json:"kind"`
	Page              int      `json:"page"`
	SuggestedCategory string   `json:"suggested_category"`
	Confidence        *float64 `json:"confidence"`
}

// RawReceipt is the model-shaped extraction, before normalization.
type RawReceipt struct {
	MerchantName    string    `json:"merchant_name"`
	TransactionDate string    `json:"transaction_date"`
	Currency        string    `json:"currency"`
	Lines           []RawLine `json:"lines"`
	Total           Flex      `json:"total"`
}

// Flex accepts a JSON string, number or null and keeps the literal text, so
// "1,99" and 1.99 both reach the exact decimal parser untouched.
type Flex string

func (f *Flex) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	switch {
	case s == "null":
		*f = ""
	case strings.HasPrefix(s, `"`):
		var v string
		if err := json.Unmarshal(b, &v); err != nil {
			return err
		}
		*f = Flex(v)
	default:
		if _, err := strconv.ParseFloat(s, 64); err != nil {
			return err
		}
		*f = Flex(s)
	}
	return nil
}
