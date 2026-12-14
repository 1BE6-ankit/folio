package api_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func monthOf(t time.Time) string { return t.UTC().Format("2006-01") }

// TestRecurringPendingAndOneTapConfirm covers lazy draft generation,
// idempotency, the creation-month window and one-tap confirm.
func TestRecurringPendingAndOneTapConfirm(t *testing.T) {
	h := newHarness(t)
	u := h.newUser("recurring")
	c := u.seed()
	now := time.Now().UTC()
	month := monthOf(now)
	var rent, sim struct {
		ID uuid.UUID `json:"id"`
	}
	u.mustJSON("POST", u.w("/recurring"), map[string]any{"name": "Rent", "merchant_name": "Vonovia", "category_id": c["Rent"].ID,
		"default_amount_minor": 105000, "day_of_month": 31, "overview_display_name": "Rent"}, 201, &rent)
	u.mustJSON("POST", u.w("/recurring"), map[string]any{"name": "SIM", "category_id": c["Phone & Internet"].ID,
		"default_amount_minor": 999, "currency_code": "CHF", "day_of_month": 1}, 201, &sim)

	type pending struct {
		Month   string `json:"month"`
		Bills   []bill `json:"bills"`
		Skipped []any  `json:"skipped"`
	}
	var p1, p2 pending
	u.mustJSON("GET", u.w("/recurring/pending?month=%s", month), nil, 200, &p1)
	if len(p1.Bills) != 2 {
		t.Fatalf("pending = %d", len(p1.Bills))
	}
	u.mustJSON("GET", u.w("/recurring/pending?month=%s", month), nil, 200, &p2)
	if len(p2.Bills) != 2 || p1.Bills[0].ID != p2.Bills[0].ID {
		t.Fatal("pending generation must be idempotent")
	}
	for _, b := range p1.Bills {
		if b.Status != "pending_recurring" || b.AccountingMonth != month {
			t.Fatalf("draft: %+v", b)
		}
		if b.CurrencyCode == "CHF" && b.EffectiveBaseAmountMinor != 1061 { // 9.99 CHF * 1.0625
			t.Fatalf("CHF draft base = %d", b.EffectiveBaseAmountMinor)
		}
	}
	// Months before the template existed never spawn drafts.
	past := monthOf(now.AddDate(-1, 0, 0))
	var old pending
	u.mustJSON("GET", u.w("/recurring/pending?month=%s", past), nil, 200, &old)
	if len(old.Bills) != 0 {
		t.Fatalf("drafts created for %s, before the template existed", past)
	}
	farFuture := monthOf(now.AddDate(0, 6, 0))
	u.mustJSON("GET", u.w("/recurring/pending?month=%s", farFuture), nil, 200, &old)
	if len(old.Bills) != 0 {
		t.Fatal("drafts must not be materialized far into the future")
	}

	// Drafts are listed on the ledger but do not count.
	var l ledger
	u.mustJSON("GET", u.w("/ledger?month=%s", month), nil, 200, &l)
	if l.Totals.TotalMinor != 0 || len(l.PendingRecurring) != 2 {
		t.Fatalf("ledger before confirm: total=%d pending=%d", l.Totals.TotalMinor, len(l.PendingRecurring))
	}
	// Drafts cannot be edited as regular bills.
	if r := u.req("PATCH", u.w("/bills/%s", p1.Bills[0].ID), map[string]any{"merchant_name": "x", "transaction_date": "2026-01-01", "gross_amount_minor": 1, "overview_category_id": c["Rent"].ID}); r.status != 409 {
		t.Fatalf("editing a draft: %d", r.status)
	}

	// One-tap confirm with an amount override and a note.
	var confirmed bill
	u.mustJSON("POST", u.w("/recurring/%s/confirm", rent.ID), map[string]any{"month": month, "amount_minor": 107500, "note": "rent increase"}, 200, &confirmed)
	if confirmed.Status != "confirmed" || confirmed.EffectiveBaseAmountMinor != 107500 || confirmed.Note == nil || *confirmed.Note != "rent increase" {
		t.Fatalf("confirmed: %+v", confirmed)
	}
	if r := u.req("POST", u.w("/recurring/%s/confirm", rent.ID), map[string]any{"month": month}); r.status != 409 || r.errCode(t) != "already_confirmed" {
		t.Fatalf("double confirm: %d %s", r.status, r.body)
	}
	// Plain one-tap (no body) confirms SIM at its default amount.
	u.mustJSON("POST", u.w("/recurring/%s/confirm", sim.ID), nil, 200, &confirmed)
	u.mustJSON("GET", u.w("/ledger?month=%s", month), nil, 200, &l)
	if l.Totals.TotalMinor != 107500+1061 || len(l.PendingRecurring) != 0 {
		t.Fatalf("ledger after confirm: total=%d pending=%d", l.Totals.TotalMinor, len(l.PendingRecurring))
	}
	// Deleting a template keeps confirmed bills.
	if r := u.req("DELETE", u.w("/recurring/%s", rent.ID), nil); r.status != 204 {
		t.Fatalf("delete template: %d", r.status)
	}
	u.mustJSON("GET", u.w("/ledger?month=%s", month), nil, 200, &l)
	if l.Totals.TotalMinor != 107500+1061 {
		t.Fatal("confirmed bill lost with its template")
	}
	if r := u.req("POST", u.w("/recurring"), map[string]any{"name": "Bad", "category_id": c["Rent"].ID, "default_amount_minor": 1, "day_of_month": 32}); r.status != 422 {
		t.Fatalf("day 32: %d", r.status)
	}
}

type ledgerNode struct {
	CategoryID        uuid.UUID     `json:"category_id"`
	Name              string        `json:"name"`
	IncludeInBaseline bool          `json:"include_in_baseline"`
	TotalMinor        int64         `json:"total_minor"`
	OwnMinor          int64         `json:"own_minor"`
	Entries           []ledgerEntry `json:"entries"`
	Children          []*ledgerNode `json:"children"`
}

type ledgerEntry struct {
	Kind        string `json:"kind"`
	Label       string `json:"label"`
	AmountMinor int64  `json:"amount_minor"`
	ItemCount   int    `json:"item_count"`
}

type ledger struct {
	Month  string `json:"month"`
	Totals struct {
		TotalMinor          int64 `json:"total_minor"`
		BaselineMinor       int64 `json:"baseline_minor"`
		DiscountsSavedMinor int64 `json:"discounts_saved_minor"`
		BillCount           int   `json:"bill_count"`
		ReconciledCount     int   `json:"reconciled_count"`
	} `json:"totals"`
	Previous struct {
		TotalMinor int64 `json:"total_minor"`
	} `json:"previous"`
	Delta struct {
		TotalMinor int64 `json:"total_minor"`
	} `json:"delta"`
	Umbrellas    []*ledgerNode `json:"umbrellas"`
	Accumulators []struct {
		MerchantName string `json:"merchant_name"`
		Count        int    `json:"count"`
		TotalMinor   int64  `json:"total_minor"`
	} `json:"accumulators"`
	PendingRecurring []bill `json:"pending_recurring"`
}

func findNode(nodes []*ledgerNode, name string) *ledgerNode {
	for _, n := range nodes {
		if n.Name == name {
			return n
		}
		if f := findNode(n.Children, name); f != nil {
			return f
		}
	}
	return nil
}

// checkRollup asserts total = own + Σ children at every depth.
func checkRollup(t *testing.T, nodes []*ledgerNode) int64 {
	t.Helper()
	var sum int64
	for _, n := range nodes {
		var own int64
		for _, e := range n.Entries {
			own += e.AmountMinor
		}
		if own != n.OwnMinor {
			t.Fatalf("%s own %d != Σ entries %d", n.Name, n.OwnMinor, own)
		}
		if got := n.OwnMinor + checkRollup(t, n.Children); got != n.TotalMinor {
			t.Fatalf("%s total %d != own+children %d", n.Name, n.TotalMinor, got)
		}
		sum += n.TotalMinor
	}
	return sum
}

// TestLedgerRollups builds a realistic month and checks every ledger rule.
func TestLedgerRollups(t *testing.T) {
	h := newHarness(t)
	u := h.newUser("sheet")
	c := u.seed()
	u.createBill(map[string]any{"merchant_name": "Rewe", "transaction_date": "2026-09-20", "items": []any{item("Brot", c["Bakery"].ID, 500)}})

	u.createBill(map[string]any{"merchant_name": "Penny", "transaction_date": "2026-10-03", "bill_discount_minor": 30,
		"items": []any{item("Bio Blattspinat", c["Vegetables"].ID, 199), item("Wassermelone", c["Fruits"].ID, 449, map[string]any{"discount_amount_minor": 50}),
			item("Milch", c["Dairy"].ID, 119)}})
	// Overview roll-up: TK-Maxx bill with items in two categories, shown as one line under Clothes.
	u.createBill(map[string]any{"merchant_name": "TK Maxx", "transaction_date": "2026-10-05", "overview_display_name": "TK-Maxx Clothes",
		"overview_category_id": c["Clothes"].ID, "items": []any{item("Jacke", c["Clothes"].ID, 4999), item("Duftkerze", c["Household"].ID, 899),
			item("Socken", c["Clothes"].ID, 799)}})
	for _, d := range []string{"2026-10-02", "2026-10-09", "2026-10-16"} {
		u.createBill(map[string]any{"merchant_name": "Laundry", "transaction_date": d, "overview_category_id": c["Laundry"].ID,
			"gross_amount_minor": 300, "note": "machine 4"})
	}
	u.createBill(map[string]any{"merchant_name": "Vonovia", "transaction_date": "2026-10-01", "overview_display_name": "Rent",
		"overview_category_id": c["Rent"].ID, "gross_amount_minor": 105000})
	u.createBill(map[string]any{"merchant_name": "Trade Republic", "transaction_date": "2026-10-15", "overview_category_id": c["Savings Plan"].ID,
		"gross_amount_minor": 25000})
	u.createBill(map[string]any{"merchant_name": "Draft", "transaction_date": "2026-10-20", "status": "draft",
		"overview_category_id": c["Fruits"].ID, "gross_amount_minor": 99999})

	var l ledger
	u.mustJSON("GET", u.w("/ledger?month=2026-10"), nil, 200, &l)

	// Penny: 199 + 399 + 119 - 30 = 687; TK = 6697; Laundry 900; Rent 105000; Savings 25000.
	wantTotal := int64(687 + 6697 + 900 + 105000 + 25000)
	if l.Totals.TotalMinor != wantTotal {
		t.Fatalf("total %d want %d", l.Totals.TotalMinor, wantTotal)
	}
	if got := checkRollup(t, l.Umbrellas); got != l.Totals.TotalMinor {
		t.Fatalf("Σ umbrellas %d != total %d", got, l.Totals.TotalMinor)
	}
	// Baseline: Essentials + Fixed (Misc and Investments are not baseline).
	if l.Totals.BaselineMinor != 687+105000 {
		t.Fatalf("baseline %d", l.Totals.BaselineMinor)
	}
	if l.Totals.DiscountsSavedMinor != 80 || l.Totals.BillCount != 7 { // the draft does not count
		t.Fatalf("discounts=%d bills=%d", l.Totals.DiscountsSavedMinor, l.Totals.BillCount)
	}
	food := findNode(l.Umbrellas, "Food")
	if food == nil || food.TotalMinor != 687 || food.OwnMinor != 0 || len(food.Children) != 3 {
		t.Fatalf("Food subtree: %+v", food)
	}
	clothes := findNode(l.Umbrellas, "Clothes")
	if len(clothes.Entries) != 1 || clothes.Entries[0].Kind != "overview" || clothes.Entries[0].Label != "TK-Maxx Clothes" ||
		clothes.Entries[0].AmountMinor != 6697 || clothes.Entries[0].ItemCount != 3 {
		t.Fatalf("overview roll-up: %+v", clothes.Entries)
	}
	if findNode(l.Umbrellas, "Household") != nil {
		t.Fatal("rolled-up overview items must not appear under their own categories in the ledger")
	}
	if len(l.Accumulators) != 1 || l.Accumulators[0].MerchantName != "Laundry" || l.Accumulators[0].Count != 3 || l.Accumulators[0].TotalMinor != 900 {
		t.Fatalf("accumulators: %+v", l.Accumulators)
	}
	if l.Previous.TotalMinor != 500 || l.Delta.TotalMinor != wantTotal-500 {
		t.Fatalf("previous=%d delta=%d", l.Previous.TotalMinor, l.Delta.TotalMinor)
	}

	// Umbrella pills: only Essentials + Fixed.
	var f ledger
	u.mustJSON("GET", u.w("/ledger?month=2026-10&umbrella_ids=%s,%s", c["Essentials"].ID, c["Fixed"].ID), nil, 200, &f)
	if f.Totals.TotalMinor != 687+105000 || len(f.Umbrellas) != 2 || f.Totals.BillCount != 2 {
		t.Fatalf("filtered ledger: total=%d umbrellas=%d", f.Totals.TotalMinor, len(f.Umbrellas))
	}
	if r := u.req("GET", u.w("/ledger?month=2026-13"), nil); r.status != 422 {
		t.Fatalf("bad month: %d", r.status)
	}

	// Analytics attribute TK-Maxx items to their own categories.
	var ov struct {
		Months []struct {
			Month         string `json:"month"`
			TotalMinor    int64  `json:"total_minor"`
			BaselineMinor int64  `json:"baseline_minor"`
		} `json:"months"`
		TotalAverageMinor int64         `json:"total_average_minor"`
		Tree              []*ledgerNode `json:"tree"`
	}
	u.mustJSON("GET", u.w("/analytics/overview?from=2026-09&to=2026-10"), nil, 200, &ov)
	if len(ov.Months) != 2 || ov.Months[0].TotalMinor != 500 || ov.Months[1].TotalMinor != wantTotal {
		t.Fatalf("trend: %+v", ov.Months)
	}
	if ov.TotalAverageMinor != (500+wantTotal+1)/2 {
		t.Fatalf("average %d", ov.TotalAverageMinor)
	}
	if hh := findNode(ov.Tree, "Household"); hh == nil || hh.TotalMinor != 899 {
		t.Fatalf("analytics must attribute rolled-up items to their own category: %+v", hh)
	}
	// Baseline per month differs from the ledger here by design: the candle
	// (Household, Essentials) counts as baseline in analytics.
	if ov.Months[1].BaselineMinor != 687+899+105000 {
		t.Fatalf("analytics baseline %d", ov.Months[1].BaselineMinor)
	}
	if r := u.req("GET", u.w("/analytics/overview?from=2023-01&to=2026-12"), nil); r.status != 422 {
		t.Fatalf("over-long range: %d", r.status)
	}

}

func TestAnalyticsModifiersAndItemInflation(t *testing.T) {
	h := newHarness(t)
	u := h.newUser("analyst")
	c := u.seed()
	m := u.modifiers()
	// -L on the item AND on the bill: counted once.
	u.createBill(map[string]any{"merchant_name": "Rewe", "transaction_date": "2026-08-03", "modifier_ids": []any{m["-L"]},
		"items": []any{item("Pizza", c["Snacks"].ID, 399, map[string]any{"modifier_ids": []any{m["-L"]}}),
			item("Eier 10 Stk", c["Dairy"].ID, 329, map[string]any{"quantity": "10"})}})
	u.createBill(map[string]any{"merchant_name": "Rewe", "transaction_date": "2026-09-03",
		"items": []any{item("Eier 10 Stk", c["Dairy"].ID, 359, map[string]any{"quantity": "10", "discount_amount_minor": 20, "modifier_ids": []any{m["+"]}})}})
	u.createBill(map[string]any{"merchant_name": "Rewe", "transaction_date": "2026-09-20", "overview_category_id": c["Eating Out"].ID,
		"gross_amount_minor": 1250, "modifier_ids": []any{m["-X"]}})

	var mods struct {
		Modifiers []struct {
			ShortCode  string `json:"short_code"`
			TotalMinor int64  `json:"total_minor"`
			LineCount  int64  `json:"line_count"`
			ByUmbrella []struct {
				Name        string `json:"name"`
				AmountMinor int64  `json:"amount_minor"`
			} `json:"by_umbrella"`
		} `json:"modifiers"`
	}
	u.mustJSON("GET", u.w("/analytics/modifiers?from=2026-08&to=2026-09"), nil, 200, &mods)
	got := map[string]int64{}
	for _, x := range mods.Modifiers {
		got[x.ShortCode] = x.TotalMinor
	}
	// -L: bill tag spreads to both items (399 + 329), item tag on pizza deduplicated.
	if got["-L"] != 399+329 || got["+"] != 339 || got["-X"] != 1250 || got["-LV"] != 0 {
		t.Fatalf("modifier totals: %v", got)
	}

	var infl struct {
		Months []struct {
			Month             string `json:"month"`
			SpendMinor        int64  `json:"spend_minor"`
			PurchaseCount     int    `json:"purchase_count"`
			Quantity          string `json:"quantity"`
			AvgUnitPriceMinor *int64 `json:"avg_unit_price_minor"`
		} `json:"months"`
	}
	u.mustJSON("GET", u.w("/analytics/item-inflation?raw_name=EIER%%2010%%20STK&months=3&to=2026-09"), nil, 200, &infl)
	if len(infl.Months) != 3 || infl.Months[0].PurchaseCount != 0 || infl.Months[0].AvgUnitPriceMinor != nil {
		t.Fatalf("inflation months: %+v", infl.Months)
	}
	aug, sep := infl.Months[1], infl.Months[2]
	if aug.Quantity != "10" || *aug.AvgUnitPriceMinor != 33 || *sep.AvgUnitPriceMinor != 34 || sep.SpendMinor != 339 {
		t.Fatalf("unit prices: aug=%+v sep=%+v", aug, sep)
	}
	u.mustJSON("GET", u.w("/analytics/item-inflation?category_id=%s&months=2&to=2026-09", c["Food"].ID), nil, 200, &infl)
	if infl.Months[0].SpendMinor != 399+329 || infl.Months[1].SpendMinor != 339 {
		t.Fatalf("category subtree inflation: %+v", infl.Months)
	}
	if r := u.req("GET", u.w("/analytics/item-inflation"), nil); r.status != 422 {
		t.Fatalf("missing filter: %d", r.status)
	}
}
