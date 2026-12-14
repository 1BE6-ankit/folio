package api_test

import (
	"testing"

	"github.com/google/uuid"
)

// TestBillCreation_DiscountsSplitsAndFX exercises the minor-unit engine end to
// end through the API.
func TestBillCreation_DiscountsSplitsAndFX(t *testing.T) {
	h := newHarness(t)
	u := h.newUser("ledger")
	c := u.seed()
	m := u.modifiers()

	// Penny: Spinat 1.99 (+), Melone 4.49 -0.50, Chips 2.49 split /2.5 (-L),
	// Pfand -0.25, cart coupon 1.00.
	b := u.createBill(map[string]any{
		"merchant_name": "PENNY Markt GmbH", "transaction_date": "2026-11-03", "bill_discount_minor": 100,
		"note": "Work -> Home", "modifier_ids": []any{m["-X"]},
		"items": []any{
			item("Bio Blattspinat", c["Vegetables"].ID, 199, map[string]any{"modifier_ids": []any{m["+"]}}),
			item("Wassermelone", c["Fruits"].ID, 449, map[string]any{"discount_amount_minor": 50, "quantity": "2.455"}),
			item("Chips Paprika", c["Snacks"].ID, 249, map[string]any{"split_divisor": "2.5", "modifier_ids": []any{m["-L"], m["-L"]}}),
			item("Pfand", c["Drinks"].ID, -25),
		},
	})
	// Σg = 872, D = 100 + 50 = 150, N = 722, Σe = 199 + 399 + 100 + (-25) = 673, E = 673 - 100 = 573
	if b.GrossAmountMinor != 872 || b.TotalDiscountMinor != 150 || b.NetAmountMinor != 722 || b.EffectiveAmountMinor != 573 {
		t.Fatalf("totals: %+v", b)
	}
	if b.BillNumber != 1 || b.AccountingMonth != "2026-11" || b.ItemCount != 4 || b.ExchangeRate != "1" {
		t.Fatalf("header: %+v", b)
	}
	var sum int64
	for _, it := range b.Items {
		sum += it.EffectiveAmountMinor
	}
	if sum != b.EffectiveAmountMinor || b.Items[1].Quantity != "2.455" || len(b.Items[2].ModifierIDs) != 1 {
		t.Fatalf("items: Σ=%d qty=%s mods=%v", sum, b.Items[1].Quantity, b.Items[2].ModifierIDs)
	}

	// Bill-level 50/50 split of an un-itemized dinner, deferred to December.
	dinner := u.createBill(map[string]any{"merchant_name": "Trattoria", "transaction_date": "2026-11-30", "accounting_month": "2026-12",
		"overview_category_id": c["Eating Out"].ID, "gross_amount_minor": 8455, "split_divisor": "2"})
	if dinner.EffectiveAmountMinor != 4228 || dinner.AccountingMonth != "2026-12" || dinner.TransactionDate != "2026-11-30" || dinner.BillNumber != 1 {
		t.Fatalf("dinner: %+v", dinner)
	}

	// Foreign currency: rate looked up for the transaction date (fake FX).
	usd := u.createBill(map[string]any{"merchant_name": "Amazon US", "transaction_date": "2026-11-10", "currency_code": "usd",
		"items": []any{item("Lifting belt", c["Electronics"].ID, 3999)}})
	if usd.CurrencyCode != "USD" || usd.ExchangeRate != "0.92345678" || usd.EffectiveBaseAmountMinor != 3693 || usd.EffectiveAmountMinor != 3999 {
		t.Fatalf("usd: %+v", usd)
	}
	jpy := u.createBill(map[string]any{"merchant_name": "Lawson", "transaction_date": "2026-11-11", "currency_code": "JPY",
		"exchange_rate": "0.0061", "items": []any{item("Onigiri", c["Snacks"].ID, 1500)}})
	if jpy.EffectiveBaseAmountMinor != 915 {
		t.Fatalf("jpy base = %d", jpy.EffectiveBaseAmountMinor)
	}

	// Validation errors are 422 with a pointer to the bad item.
	bad := []map[string]any{
		{"merchant_name": "X", "transaction_date": "2026-11-03", "items": []any{item("a", c["Fruits"].ID, 100, map[string]any{"discount_amount_minor": 150})}},
		{"merchant_name": "X", "transaction_date": "2026-11-03", "items": []any{item("a", c["Fruits"].ID, 100, map[string]any{"split_divisor": "2", "my_share_amount_minor": 10})}},
		{"merchant_name": "X", "transaction_date": "2026-11-03", "split_divisor": "2", "items": []any{item("a", c["Fruits"].ID, 100, map[string]any{"split_divisor": "2"})}},
		{"merchant_name": "X", "transaction_date": "2026-11-03", "gross_amount_minor": 100},
		{"merchant_name": "X", "transaction_date": "03.11.2026", "items": []any{item("a", c["Fruits"].ID, 100)}},
		{"merchant_name": "X", "transaction_date": "2026-11-03", "currency_code": "EUR", "exchange_rate": "1.1", "items": []any{item("a", c["Fruits"].ID, 100)}},
		{"merchant_name": "X", "transaction_date": "2026-11-03", "currency_code": "GBP", "items": []any{item("a", c["Fruits"].ID, 100)}},
		{"merchant_name": "X", "transaction_date": "2026-11-03", "items": []any{item("a", uuid.New(), 100)}},
		{"merchant_name": "X", "transaction_date": "2026-11-03", "overview_display_name": "No category", "items": []any{item("a", c["Fruits"].ID, 100)}},
		{"merchant_name": "", "transaction_date": "2026-11-03", "items": []any{item("a", c["Fruits"].ID, 100)}},
		{"merchant_name": "X", "transaction_date": "2026-11-03", "items": []any{item("a", c["Fruits"].ID, 100, map[string]any{"quantity": "0"})}},
	}
	for i, body := range bad {
		if r := u.req("POST", u.w("/bills"), body); r.status != 422 {
			t.Errorf("bad body %d: status %d %s", i, r.status, r.body)
		}
	}
	if r := u.req("POST", u.w("/bills"), bad[0]); !contains(string(r.body), "item 0") {
		t.Fatalf("error must name the item: %s", r.body)
	}

	// PATCH: moving to another accounting month renumbers; same month keeps #.
	edit := map[string]any{"merchant_name": "PENNY Markt GmbH", "transaction_date": "2026-11-03", "bill_discount_minor": 0,
		"items": []any{item("Bio Blattspinat", c["Vegetables"].ID, 199)}}
	var e1 bill
	u.mustJSON("PATCH", u.w("/bills/%s", b.ID), edit, 200, &e1)
	if e1.BillNumber != b.BillNumber || e1.EffectiveAmountMinor != 199 || e1.ItemCount != 1 {
		t.Fatalf("same-month edit: %+v", e1)
	}
	edit["accounting_month"] = "2026-12"
	u.mustJSON("PATCH", u.w("/bills/%s", b.ID), edit, 200, &e1)
	if e1.AccountingMonth != "2026-12" || e1.BillNumber != 2 {
		t.Fatalf("month change must renumber in December: %+v", e1)
	}

	// Reconcile toggle, list filters, delete.
	var rec bill
	u.mustJSON("POST", u.w("/bills/%s/reconcile", b.ID), nil, 200, &rec)
	if !rec.IsReconciled {
		t.Fatal("toggle")
	}
	u.mustJSON("POST", u.w("/bills/%s/reconcile", b.ID), map[string]any{"reconciled": true}, 200, &rec)
	if !rec.IsReconciled {
		t.Fatal("explicit set")
	}
	var page struct {
		Bills   []bill `json:"bills"`
		HasMore bool   `json:"has_more"`
	}
	u.mustJSON("GET", u.w("/bills?accounting_month=2026-11&limit=1"), nil, 200, &page)
	if len(page.Bills) != 1 || !page.HasMore {
		t.Fatalf("paging: %d %v", len(page.Bills), page.HasMore)
	}
	u.mustJSON("GET", u.w("/bills?search=Bl%%C3%%A4ttspinat"), nil, 200, &page)
	if len(page.Bills) != 1 {
		t.Fatalf("umlaut-insensitive item search: %d", len(page.Bills))
	}
	u.mustJSON("GET", u.w("/bills?umbrella_ids=%s", c["Investments"].ID), nil, 200, &page)
	if len(page.Bills) != 1 || page.Bills[0].ID != usd.ID {
		t.Fatalf("umbrella filter: %d", len(page.Bills))
	}
	if r := u.req("DELETE", u.w("/bills/%s", b.ID), nil); r.status != 204 {
		t.Fatalf("delete: %d", r.status)
	}
	if r := u.req("GET", u.w("/bills/%s", b.ID), nil); r.status != 404 {
		t.Fatalf("deleted bill: %d", r.status)
	}
}

type suggestion struct {
	NormalizedRawName string `json:"normalized_raw_name"`
	Default           *struct {
		CategoryID    uuid.UUID `json:"category_id"`
		MerchantMatch bool      `json:"merchant_match"`
		UseCount      int       `json:"use_count"`
	} `json:"default_mapping"`
	Alternatives []struct {
		CategoryID    uuid.UUID `json:"category_id"`
		MerchantMatch bool      `json:"merchant_match"`
	} `json:"alternative_mappings"`
}

// TestTop5MappingSuggestions: the most recent mapping is the default; up to
// 4 alternatives follow; edits that do not change a mapping do not count.
func TestTop5MappingSuggestions(t *testing.T) {
	h := newHarness(t)
	u := h.newUser("mapper")
	c := u.seed()
	order := []string{"Vegetables", "Fruits", "Dairy", "Bakery", "Snacks", "Drinks"}
	var last bill
	for i, name := range order {
		last = u.createBill(map[string]any{"merchant_name": "Penny", "transaction_date": "2026-11-0" + string(rune('1'+i)),
			"items": []any{item("Bio Blattspinat", c[name].ID, 199)}})
	}
	var s suggestion
	u.mustJSON("GET", u.w("/mappings/suggest?merchant=PENNY%%20Markt%%20GmbH&raw_name=BIO%%20BLATTSPINAT"), nil, 200, &s)
	if s.NormalizedRawName != "bio blattspinat" || s.Default == nil || s.Default.CategoryID != c["Drinks"].ID {
		t.Fatalf("default: %+v", s.Default)
	}
	want := []string{"Snacks", "Bakery", "Dairy", "Fruits"}
	if len(s.Alternatives) != 4 {
		t.Fatalf("alternatives = %d", len(s.Alternatives))
	}
	for i, w := range want {
		if s.Alternatives[i].CategoryID != c[w].ID {
			t.Fatalf("alternative %d = %s want %s", i, s.Alternatives[i].CategoryID, w)
		}
	}
	// Re-saving an unchanged bill must not inflate use counts.
	body := map[string]any{"merchant_name": "Penny", "transaction_date": "2026-11-06", "items": []any{item("Bio Blattspinat", c["Drinks"].ID, 199)}}
	u.mustJSON("PATCH", u.w("/bills/%s", last.ID), body, 200, nil)
	u.mustJSON("PATCH", u.w("/bills/%s", last.ID), body, 200, nil)
	u.mustJSON("GET", u.w("/mappings/suggest?merchant=Penny&raw_name=Bio%%20Blattspinat"), nil, 200, &s)
	if s.Default.UseCount != 1 {
		t.Fatalf("use_count inflated to %d by no-op edits", s.Default.UseCount)
	}
	// Another merchant: Penny's history still applies, flagged as non-matching.
	u.mustJSON("GET", u.w("/mappings/suggest?merchant=Lidl&raw_name=Bio%%20Blattspinat"), nil, 200, &s)
	if s.Default == nil || s.Default.MerchantMatch {
		t.Fatalf("cross-merchant fallback: %+v", s.Default)
	}
	u.mustJSON("GET", u.w("/mappings/suggest?merchant=Penny&raw_name=Never%%20bought"), nil, 200, &s)
	if s.Default != nil || len(s.Alternatives) != 0 {
		t.Fatal("unknown item must have no suggestions")
	}
}
