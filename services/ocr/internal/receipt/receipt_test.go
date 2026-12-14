package receipt

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParseAmountGermanAndInternational(t *testing.T) {
	cases := []struct {
		in   string
		exp  int
		want int64
	}{
		{"1,99", 2, 199}, {"1.99", 2, 199}, {"4,49 €", 2, 449}, {"EUR 12,00", 2, 1200}, {"1,99 A", 2, 199},
		{"1,99 B*", 2, 199}, {"0,25-", 2, -25}, {"-0,25", 2, -25}, {"(0,50)", 2, -50}, {"−1,00", 2, -100},
		{"1.234,56", 2, 123456}, {"1,234.56", 2, 123456}, {"1.234", 2, 123400}, {"1.234.567", 2, 123456700},
		{"0,455", 2, 46}, {"12.5", 2, 1250}, {"3", 2, 300}, {"0,1", 2, 10}, {"1500", 0, 1500}, {"1.500", 0, 1500},
		{"1,234", 3, 1234}, {"0,995", 2, 100}, {" 12,99 EUR ", 2, 1299}, {"1.99-", 2, -199},
	}
	for _, c := range cases {
		got, err := ParseAmount(c.in, c.exp)
		if err != nil || got != c.want {
			t.Errorf("ParseAmount(%q, %d) = %d, %v; want %d", c.in, c.exp, got, err, c.want)
		}
	}
	for _, bad := range []string{"", "EUR", "abc", "--", ",."} {
		if _, err := ParseAmount(bad, 2); err == nil {
			t.Errorf("ParseAmount(%q) should fail", bad)
		}
	}
}

func TestParseQuantityDateCurrency(t *testing.T) {
	for in, want := range map[string]float64{"": 1, "2": 2, "2 x": 2, "0,455 kg": 0.455, "1.5": 1.5, "x": 1, "0": 1, "3,0005": 3.001} {
		if got := ParseQuantity(in); got != want {
			t.Errorf("ParseQuantity(%q) = %v want %v", in, got, want)
		}
	}
	for in, want := range map[string]string{"14.12.26": "2026-12-14", "14.12.2026": "2026-12-14", "2026-12-14": "2026-12-14",
		"Datum: 03.11.2026 18:32": "2026-11-03", "3.1.26": "2026-01-03", "14/12/2026": "2026-12-14"} {
		if got, ok := ParseDate(in); !ok || got != want {
			t.Errorf("ParseDate(%q) = %q %v want %q", in, got, ok, want)
		}
	}
	for _, bad := range []string{"", "gestern", "32.13.2026", "01.01.1899"} {
		if _, ok := ParseDate(bad); ok {
			t.Errorf("ParseDate(%q) should fail", bad)
		}
	}
	for in, want := range map[string]string{"€": "EUR", "eur": "EUR", "EUR": "EUR", "Fr.": "CHF", "£": "GBP", "usd": "USD", "$": "", "": "", "Euronen": "", "SEK": "SEK"} {
		if got := NormalizeCurrency(in); got != want {
			t.Errorf("NormalizeCurrency(%q) = %q want %q", in, got, want)
		}
	}
}

func TestMinorExponentsPinned(t *testing.T) {
	// Must equal services/api/internal/domain/money minorExponents.
	if MinorExponent("EUR") != 2 || MinorExponent("JPY") != 0 || MinorExponent("KWD") != 3 || len(minorExponents) != 24 {
		t.Fatal("minor-unit exponent table drifted from the API's")
	}
}

func decode(t *testing.T, s string) RawReceipt {
	t.Helper()
	var r RawReceipt
	if err := json.Unmarshal([]byte(s), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestNormalizePennyReceipt(t *testing.T) {
	raw := decode(t, `{
	  "merchant_name": "  PENNY   Markt GmbH ", "transaction_date": "03.11.26", "currency": "€",
	  "lines": [
	    {"text": "Bio Blattspinat", "amount": "1,99 A", "kind": "item", "page": 1, "suggested_category": "Vegetables"},
	    {"text": "Wassermelone", "amount": 4.49, "kind": "item", "page": 1},
	    {"text": "Preisvorteil", "amount": "0,50-", "kind": "item", "page": 1},
	    {"text": "Bananen 0,455 kg x 2,19 EUR/kg", "quantity": "0,455 kg", "amount": "1,00", "kind": "item", "page": 1},
	    {"text": "Pfand", "amount": "0,25", "kind": "item", "page": 2},
	    {"text": "Leergut", "amount": "0,75", "kind": "item", "page": 2},
	    {"text": "Milch 1,5%", "quantity": "2", "amount": "2,38", "kind": "item", "page": 2},
	    {"text": "Milch 1,5%", "quantity": "2", "amount": "2,38", "kind": "item", "page": 2},
	    {"text": "10% Coupon", "amount": "-1,00", "kind": "coupon", "page": 2},
	    {"text": "SUMME", "amount": "10,24", "kind": "item", "page": 2},
	    {"text": "EC-Karte", "amount": "10,24", "kind": "item", "page": 2},
	    {"text": "MwSt 7%", "amount": "0,90", "page": 2}
	  ],
	  "total": "10,24"
	}`)
	got := Normalize(raw, 0.8)
	if got.MerchantName != "PENNY Markt GmbH" || got.TransactionDate != "2026-11-03" || got.CurrencyCode != "EUR" {
		t.Fatalf("header: %+v", got)
	}
	if len(got.Items) != 7 {
		t.Fatalf("items = %d: %+v", len(got.Items), got.Items)
	}
	melon := got.Items[1]
	if melon.GrossAmountMinor != 449 || melon.DiscountMinor != 50 {
		t.Fatalf("Preisvorteil must fold into the melon: %+v", melon)
	}
	if got.Items[2].Quantity != 0.455 || got.Items[2].GrossAmountMinor != 100 {
		t.Fatalf("weight item: %+v", got.Items[2])
	}
	if got.Items[3].GrossAmountMinor != 25 || got.Items[4].GrossAmountMinor != -75 {
		t.Fatalf("Pfand %d / Leergut %d", got.Items[3].GrossAmountMinor, got.Items[4].GrossAmountMinor)
	}
	if got.Items[5].GrossAmountMinor != 238 || got.Items[6].GrossAmountMinor != 238 {
		t.Fatal("two identical milk lines are two real purchases and must both stay")
	}
	if got.BillDiscountMinor != 100 || got.RawTotalMinor != 1024 || Computed(got) != 1024 || len(got.Warnings) != 0 {
		t.Fatalf("totals: bill discount %d raw %d computed %d warnings %v", got.BillDiscountMinor, got.RawTotalMinor, Computed(got), got.Warnings)
	}
	if got.Items[0].SuggestedCategory != "Vegetables" || got.Items[0].Confidence != 0.8 || got.Items[4].Page != 2 {
		t.Fatalf("metadata: %+v", got.Items[0])
	}
}

func TestNormalizeWarnsInsteadOfFixing(t *testing.T) {
	raw := decode(t, `{"merchant_name":"Lidl","transaction_date":"vorgestern","currency":"Kronen",
	  "lines":[{"text":"Rabatt","amount":"0,30-"},{"text":"Brot","amount":"1,29"},{"text":"Rabatt","amount":"5,00-"},
	           {"text":"Butter","amount":"??"}],
	  "total":"9,99"}`)
	got := Normalize(raw, 0.9)
	if got.CurrencyCode != "" || got.TransactionDate != "" {
		t.Fatalf("unknown currency/date must be empty: %+v", got)
	}
	if got.BillDiscountMinor != 530 || got.Items[0].DiscountMinor != 0 {
		t.Fatalf("unmatchable discounts go to the bill: %+v", got)
	}
	joined := strings.Join(got.Warnings, " | ")
	for _, want := range []string{"date", "could not be matched", "unreadable amount", "printed total 9,99 does not match the sum of the lines -4,01"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing warning %q in %q", want, joined)
		}
	}
}

func TestFlexAcceptsStringsNumbersNull(t *testing.T) {
	var v struct{ A, B, C Flex }
	if err := json.Unmarshal([]byte(`{"A":"1,99","B":1.5,"C":null}`), &v); err != nil || v.A != "1,99" || v.B != "1.5" || v.C != "" {
		t.Fatalf("%+v %v", v, err)
	}
	if err := json.Unmarshal([]byte(`{"A":true}`), &v); err == nil {
		t.Fatal("booleans must be rejected")
	}
}

func TestSplitRowAndDetailRows(t *testing.T) {
	for row, want := range map[string][2]string{
		"Bio Blattspinat           1,99 A": {"Bio Blattspinat", "1,99"},
		"Preisvorteil             -0,50 A": {"Preisvorteil", "-0,50"},
		"Leergut 0,25- B":                  {"Leergut", "0,25-"},
		"Milch 1,5%                2,38 A": {"Milch 1,5%", "2,38"},
		"SUMME                    12,31":   {"SUMME", "12,31"},
		"Fernseher 1.299,00 B*":            {"Fernseher", "1.299,00"},
		"ToiPa 8x150Bl             3,45 B": {"ToiPa 8x150Bl", "3,45"},
	} {
		name, amt, ok := SplitRow(row)
		if !ok || name != want[0] || amt != want[1] {
			t.Errorf("SplitRow(%q) = %q %q %v", row, name, amt, ok)
		}
	}
	for _, row := range []string{"PENNY Markt GmbH", "Hauptstr. 12, 10115 Berlin", "03.11.2026 18:32 Bon 4711", "---------"} {
		if _, _, ok := SplitRow(row); ok {
			t.Errorf("SplitRow(%q) must find no amount", row)
		}
	}
	for row, want := range map[string]float64{"  0,455 kg x 2,19 EUR/kg": 0.455, "2 x 1,19": 2, "3 Stk x 0,99": 3} {
		if q, ok := DetailQuantity(row); !ok || q != want {
			t.Errorf("DetailQuantity(%q) = %v %v", row, q, ok)
		}
	}
	if _, err := ParseAmount("2 x 1,19", 2); err == nil {
		t.Error("amounts with several numbers must be rejected, not glued")
	}
}

// TestNormalizeVerbatimRows mirrors real qwen2.5vl output shape: verbatim
// rows with detail rows interleaved. Amounts come from each row itself, so a
// detail row can no longer shift amounts onto the wrong products.
func TestNormalizeVerbatimRows(t *testing.T) {
	raw := decode(t, `{"merchant_name":"PENNY Markt GmbH","transaction_date":"03.11.2026 18:32","currency":"EUR","total":"12,31",
	 "lines":[
	  {"row":"Bio Blattspinat           1,99 A","kind":"item","page":1},
	  {"row":"Wassermelone              4,49 A","kind":"item","page":1},
	  {"row":"Preisvorteil             -0,50 A","kind":"discount","page":1},
	  {"row":"Bananen                   1,00 A","kind":"item","page":1},
	  {"row":"  0,455 kg x 2,19 EUR/kg","kind":"detail","page":1},
	  {"row":"ToiPa 8x150Bl             3,45 B","kind":"item","page":1},
	  {"row":"Milch 1,5%                2,38 A","kind":"item","page":1},
	  {"row":"  2 x 1,19","kind":"item","page":1},
	  {"row":"Pfand                     0,25 B","kind":"deposit","page":1},
	  {"row":"Leergut                  -0,75 B","kind":"deposit_return","page":1},
	  {"row":"SUMME                    12,31","kind":"ignore","page":1},
	  {"row":"EC-Karte                 12,31","kind":"ignore","page":1}
	 ]}`)
	got := Normalize(raw, 0.8)
	if len(got.Items) != 7 || Computed(got) != 1231 || got.RawTotalMinor != 1231 || len(got.Warnings) != 0 {
		t.Fatalf("items=%d computed=%d warnings=%v %+v", len(got.Items), Computed(got), got.Warnings, got.Items)
	}
	if got.Items[1].DiscountMinor != 50 || got.Items[2].Quantity != 0.455 || got.Items[4].Quantity != 2 || got.Items[4].RawName != "Milch 1,5%" {
		t.Fatalf("detail rows / discount: %+v", got.Items)
	}
}
