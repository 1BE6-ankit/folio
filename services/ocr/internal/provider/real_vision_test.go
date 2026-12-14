package provider

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/folio/folio/services/ocr/internal/receipt"
)

// TestRealOllamaVision runs real receipt photos (contract/fixtures, rendered
// by tools/receiptfixture) through a real local vision model. Opt-in:
//
//	FOLIO_TEST_OLLAMA_URL=http://localhost:11434 FOLIO_TEST_OLLAMA_VISION_MODEL=qwen2.5vl:7b
func TestRealOllamaVision(t *testing.T) {
	url, model := os.Getenv("FOLIO_TEST_OLLAMA_URL"), os.Getenv("FOLIO_TEST_OLLAMA_VISION_MODEL")
	if url == "" || model == "" {
		t.Skip("set FOLIO_TEST_OLLAMA_URL and FOLIO_TEST_OLLAMA_VISION_MODEL")
	}
	load := func(name string) ImageInput {
		b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contract", "fixtures", name))
		if err != nil {
			t.Fatal(err)
		}
		return ImageInput{Data: b, ContentType: "image/jpeg"}
	}
	hints := []string{"Essentials > Food > Vegetables", "Essentials > Food > Fruits", "Essentials > Food > Dairy",
		"Essentials > Food > Drinks", "Essentials > Household"}
	o := NewOllama(OllamaConfig{BaseURL: url, Model: model, Structured: true, Timeout: 5 * time.Minute})

	cases := map[string][]ImageInput{
		"single photo":           {load("penny-receipt.jpg")},
		"two overlapping photos": {load("penny-receipt-part1.jpg"), load("penny-receipt-part2.jpg")},
	}
	for name, pages := range cases {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			r, err := o.Extract(context.Background(), pages, hints)
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, it := range r.Items {
				names = append(names, it.RawName)
			}
			t.Logf("%s in %v: merchant=%q date=%s ccy=%s items=%d [%s] total=%d computed=%d bill_discount=%d warnings=%v",
				model, time.Since(start).Round(time.Second), r.MerchantName, r.TransactionDate, r.CurrencyCode, len(r.Items),
				strings.Join(names, " | "), r.RawTotalMinor, receipt.Computed(*r), r.BillDiscountMinor, r.Warnings)
			if !strings.Contains(strings.ToUpper(r.MerchantName), "PENNY") || r.TransactionDate != "2026-11-03" || r.CurrencyCode != "EUR" {
				t.Errorf("header: merchant=%q date=%q ccy=%q", r.MerchantName, r.TransactionDate, r.CurrencyCode)
			}
			if r.RawTotalMinor != 1231 {
				t.Errorf("printed total read as %d, want 1231", r.RawTotalMinor)
			}
			if receipt.Computed(*r) != 1231 {
				t.Errorf("lines sum to %d, want 1231 (missing, invented or duplicated lines)", receipt.Computed(*r))
			}
			var leergut, melonDiscount int64
			for _, it := range r.Items {
				n := strings.ToLower(it.RawName)
				if strings.Contains(n, "leergut") {
					leergut = it.GrossAmountMinor
				}
				if strings.Contains(n, "melone") {
					melonDiscount = it.DiscountMinor
				}
			}
			if leergut != -75 || melonDiscount != 50 {
				t.Errorf("Leergut=%d (want -75), Preisvorteil on melon=%d (want 50)", leergut, melonDiscount)
			}
		})
	}
}
