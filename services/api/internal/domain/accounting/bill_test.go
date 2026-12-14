package accounting

import (
	"errors"
	"math/rand/v2"
	"testing"

	"github.com/folio/folio/services/api/internal/domain/money"
)

func div(s string) *money.Divisor {
	d, err := money.ParseDivisor(s)
	if err != nil {
		panic(err)
	}
	return &d
}

func rate(s string) money.Rate {
	r, err := money.ParseRate(s)
	if err != nil {
		panic(err)
	}
	return r
}

func ptr(v int64) *int64 { return &v }

func eur(items ...ItemInput) BillInput {
	return BillInput{CurrencyCode: "EUR", BaseCurrency: "EUR", ExchangeRate: money.RateOne, Items: items}
}

func assertInvariants(t *testing.T, in BillInput, got BillTotals) {
	t.Helper()
	var eff, base int64
	for _, it := range got.Items {
		eff += it.EffectiveMinor
		base += it.EffectiveBaseMinor
	}
	if len(got.Items) > 0 && (eff != got.EffectiveMinor || base != got.EffectiveBaseMinor) {
		t.Fatalf("item sums (%d, %d) != bill (%d, %d)", eff, base, got.EffectiveMinor, got.EffectiveBaseMinor)
	}
	if got.NetMinor != got.GrossMinor-got.TotalDiscountMinor {
		t.Fatalf("N_B (%d) != G_B (%d) - D_B (%d)", got.NetMinor, got.GrossMinor, got.TotalDiscountMinor)
	}
	if in.CurrencyCode == in.BaseCurrency && got.EffectiveBaseMinor != got.EffectiveMinor {
		t.Fatalf("base (%d) != effective (%d) at rate 1", got.EffectiveBaseMinor, got.EffectiveMinor)
	}
}

func TestPennyReceiptWithItemDiscountsAndPfand(t *testing.T) {
	// Penny: Bio Blattspinat 1.99, Wassermelone 4.49 (-0.50 promo), Pfand return -0.25
	in := eur(
		ItemInput{GrossMinor: 199},
		ItemInput{GrossMinor: 449, DiscountMinor: 50},
		ItemInput{GrossMinor: -25},
	)
	got, err := Compute(in)
	if err != nil {
		t.Fatal(err)
	}
	assertInvariants(t, in, got)
	want := BillTotals{GrossMinor: 623, TotalDiscountMinor: 50, NetMinor: 573, EffectiveMinor: 573, EffectiveBaseMinor: 573}
	if got.GrossMinor != want.GrossMinor || got.TotalDiscountMinor != want.TotalDiscountMinor ||
		got.NetMinor != want.NetMinor || got.EffectiveMinor != want.EffectiveMinor {
		t.Fatalf("got %+v", got)
	}
	for i, wantEff := range []int64{199, 399, -25} {
		if got.Items[i].EffectiveMinor != wantEff || got.Items[i].ShareMinor != wantEff {
			t.Errorf("item %d effective=%d share=%d want %d", i, got.Items[i].EffectiveMinor, got.Items[i].ShareMinor, wantEff)
		}
	}
}

func TestBillDiscountRollupAndApportionment(t *testing.T) {
	// 10% cart coupon of 1.00 on 3.00 + 7.00, Pfand return untouched.
	in := eur(ItemInput{GrossMinor: 300}, ItemInput{GrossMinor: 700}, ItemInput{GrossMinor: -25})
	in.BillDiscountMinor = 100
	got, err := Compute(in)
	if err != nil {
		t.Fatal(err)
	}
	assertInvariants(t, in, got)
	if got.TotalDiscountMinor != 100 || got.EffectiveMinor != 875 {
		t.Fatalf("D_B=%d E_B=%d", got.TotalDiscountMinor, got.EffectiveMinor)
	}
	if e := []int64{got.Items[0].EffectiveMinor, got.Items[1].EffectiveMinor, got.Items[2].EffectiveMinor}; e[0] != 270 || e[1] != 630 || e[2] != -25 {
		t.Fatalf("apportioned = %v", e)
	}
}

func TestTotalDiscountIncludesItemDiscounts(t *testing.T) {
	in := eur(ItemInput{GrossMinor: 500, DiscountMinor: 100}, ItemInput{GrossMinor: 250, DiscountMinor: 30})
	in.BillDiscountMinor = 20
	got, err := Compute(in)
	if err != nil {
		t.Fatal(err)
	}
	assertInvariants(t, in, got)
	if got.TotalDiscountMinor != 150 || got.NetMinor != 600 || got.EffectiveMinor != 600 {
		t.Fatalf("got %+v", got)
	}
}

func TestPerItemSplitsAndShares(t *testing.T) {
	in := eur(
		ItemInput{GrossMinor: 1999, SplitDivisor: div("2")},   // 999.5 -> 1000
		ItemInput{GrossMinor: 1000, SplitDivisor: div("3")},   // 333.33 -> 333
		ItemInput{GrossMinor: 1000, MyShareMinor: ptr(250)},   // explicit
		ItemInput{GrossMinor: 1001, SplitDivisor: div("2.5")}, // 400.4 -> 400
		ItemInput{GrossMinor: -5, SplitDivisor: div("2")},     // -2.5 -> -3 (away from zero)
	)
	got, err := Compute(in)
	if err != nil {
		t.Fatal(err)
	}
	assertInvariants(t, in, got)
	want := []int64{1000, 333, 250, 400, -3}
	for i, w := range want {
		if got.Items[i].EffectiveMinor != w {
			t.Errorf("item %d = %d want %d", i, got.Items[i].EffectiveMinor, w)
		}
	}
	if got.EffectiveMinor != 1980 || got.NetMinor != 4995 {
		t.Fatalf("E_B=%d N_B=%d", got.EffectiveMinor, got.NetMinor)
	}
}

func TestSpecFormulaEBEqualsSumSharesMinusBillDiscount(t *testing.T) {
	in := eur(ItemInput{GrossMinor: 1000, SplitDivisor: div("2")}, ItemInput{GrossMinor: 600})
	in.BillDiscountMinor = 200
	got, err := Compute(in)
	if err != nil {
		t.Fatal(err)
	}
	assertInvariants(t, in, got)
	if got.EffectiveMinor != 500+600-200 {
		t.Fatalf("E_B=%d want 900", got.EffectiveMinor)
	}
}

func TestBillLevelSplit(t *testing.T) {
	in := eur(ItemInput{GrossMinor: 4500}, ItemInput{GrossMinor: 2105}, ItemInput{GrossMinor: -100})
	in.BillDiscountMinor = 500
	in.SplitDivisor = div("2")
	got, err := Compute(in)
	if err != nil {
		t.Fatal(err)
	}
	assertInvariants(t, in, got)
	// N_B = 6505 - 500 = 6005 ; E_B = round(3002.5) = 3003
	if got.NetMinor != 6005 || got.EffectiveMinor != 3003 {
		t.Fatalf("N_B=%d E_B=%d", got.NetMinor, got.EffectiveMinor)
	}

	in.SplitDivisor = nil
	in.MyShareMinor = ptr(2000)
	got, err = Compute(in)
	if err != nil {
		t.Fatal(err)
	}
	assertInvariants(t, in, got)
	if got.EffectiveMinor != 2000 {
		t.Fatalf("E_B=%d want explicit share 2000", got.EffectiveMinor)
	}
}

func TestUnitemizedBill(t *testing.T) {
	in := BillInput{CurrencyCode: "EUR", BaseCurrency: "EUR", ExchangeRate: money.RateOne,
		GrossMinor: 105000, BillDiscountMinor: 5000, SplitDivisor: div("2")}
	got, err := Compute(in)
	if err != nil {
		t.Fatal(err)
	}
	assertInvariants(t, in, got)
	if got.NetMinor != 100000 || got.EffectiveMinor != 50000 || got.EffectiveBaseMinor != 50000 || len(got.Items) != 0 {
		t.Fatalf("got %+v", got)
	}
	// Refund bill (negative gross) is allowed without discount.
	got, err = Compute(BillInput{CurrencyCode: "EUR", BaseCurrency: "EUR", ExchangeRate: money.RateOne, GrossMinor: -1999})
	if err != nil || got.EffectiveMinor != -1999 {
		t.Fatalf("refund: %+v %v", got, err)
	}
}

func TestForeignCurrencyBaseApportionment(t *testing.T) {
	// 3 x 0.01 USD at 0.5 -> each 0.005 EUR exact; total 0.015 -> 0.02 EUR.
	in := BillInput{CurrencyCode: "USD", BaseCurrency: "EUR", ExchangeRate: rate("0.5"),
		Items: []ItemInput{{GrossMinor: 1}, {GrossMinor: 1}, {GrossMinor: 1}}}
	got, err := Compute(in)
	if err != nil {
		t.Fatal(err)
	}
	assertInvariants(t, in, got)
	if got.EffectiveBaseMinor != 2 {
		t.Fatalf("base total = %d want 2", got.EffectiveBaseMinor)
	}
	// JPY receipt into EUR: 1500 yen @ 0.0061 = 9.15 EUR
	in = BillInput{CurrencyCode: "JPY", BaseCurrency: "EUR", ExchangeRate: rate("0.0061"),
		Items: []ItemInput{{GrossMinor: 1000}, {GrossMinor: 500}}}
	got, err = Compute(in)
	if err != nil {
		t.Fatal(err)
	}
	assertInvariants(t, in, got)
	if got.EffectiveBaseMinor != 915 || got.Items[0].EffectiveBaseMinor != 610 || got.Items[1].EffectiveBaseMinor != 305 {
		t.Fatalf("JPY base = %+v", got)
	}
}

func TestValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		in   BillInput
		want error
	}{
		{"negative item discount", eur(ItemInput{GrossMinor: 100, DiscountMinor: -1}), ErrNegativeDiscount},
		{"discount above gross", eur(ItemInput{GrossMinor: 100, DiscountMinor: 101}), ErrDiscountExceedsBase},
		{"discount on refund", eur(ItemInput{GrossMinor: -100, DiscountMinor: 1}), ErrDiscountExceedsBase},
		{"divisor below 1", eur(ItemInput{GrossMinor: 100, SplitDivisor: div("0.5")}), ErrInvalidDivisor},
		{"split and share", eur(ItemInput{GrossMinor: 100, SplitDivisor: div("2"), MyShareMinor: ptr(10)}), ErrSplitAndShare},
		{"share above net", eur(ItemInput{GrossMinor: 100, MyShareMinor: ptr(101)}), ErrShareOutOfRange},
		{"negative share on purchase", eur(ItemInput{GrossMinor: 100, MyShareMinor: ptr(-1)}), ErrShareOutOfRange},
		{"positive share on refund", eur(ItemInput{GrossMinor: -100, MyShareMinor: ptr(1)}), ErrShareOutOfRange},
		{"bill discount exceeds purchases", func() BillInput {
			b := eur(ItemInput{GrossMinor: 100}, ItemInput{GrossMinor: -50})
			b.BillDiscountMinor = 101
			return b
		}(), ErrDiscountExceedsBase},
		{"negative bill discount", func() BillInput { b := eur(ItemInput{GrossMinor: 100}); b.BillDiscountMinor = -1; return b }(), ErrNegativeDiscount},
		{"mixed split levels", func() BillInput {
			b := eur(ItemInput{GrossMinor: 100, SplitDivisor: div("2")})
			b.SplitDivisor = div("2")
			return b
		}(), ErrMixedSplitLevels},
		{"unknown currency", BillInput{CurrencyCode: "EURO", BaseCurrency: "EUR", ExchangeRate: money.RateOne}, money.ErrUnknownCurrency},
		{"same currency rate != 1", BillInput{CurrencyCode: "EUR", BaseCurrency: "EUR", ExchangeRate: rate("1.1"), GrossMinor: 1}, money.ErrInvalidRate},
		{"amount out of range", eur(ItemInput{GrossMinor: money.MaxAbsAmountMinor + 1}), money.ErrAmountOutOfRange},
		{"too many items", eur(make([]ItemInput, MaxItemsPerBill+1)...), ErrTooManyItems},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := Compute(c.in); !errors.Is(err, c.want) {
				t.Fatalf("got %v want %v", err, c.want)
			}
		})
	}
}

func TestZeroShareItemsStillBearCoupon(t *testing.T) {
	// Every line is fully someone else's, yet the spec subtracts d_B from E_B.
	in := eur(ItemInput{GrossMinor: 500, MyShareMinor: ptr(0)}, ItemInput{GrossMinor: 300, MyShareMinor: ptr(0)})
	in.BillDiscountMinor = 80
	got, err := Compute(in)
	if err != nil {
		t.Fatal(err)
	}
	assertInvariants(t, in, got)
	if got.EffectiveMinor != -80 {
		t.Fatalf("E_B=%d want -80", got.EffectiveMinor)
	}
}

func TestRandomizedInvariants(t *testing.T) {
	r := rand.New(rand.NewPCG(42, 4242))
	rates := []money.Rate{money.RateOne, rate("0.92345678"), rate("1.0825"), rate("0.0061"), rate("163.93")}
	ccys := []string{"USD", "CHF", "JPY", "KWD", "GBP"}
	for iter := 0; iter < 4000; iter++ {
		n := r.IntN(12)
		in := BillInput{BaseCurrency: "EUR"}
		if r.IntN(3) == 0 {
			in.CurrencyCode, in.ExchangeRate = "EUR", money.RateOne
		} else {
			in.CurrencyCode, in.ExchangeRate = ccys[r.IntN(len(ccys))], rates[1+r.IntN(len(rates)-1)]
		}
		var positive int64
		perItemSplit := r.IntN(2) == 0
		for i := 0; i < n; i++ {
			g := r.Int64N(50_000) - 5_000
			it := ItemInput{GrossMinor: g}
			if g > 0 && r.IntN(3) == 0 {
				it.DiscountMinor = r.Int64N(g + 1)
			}
			net := g - it.DiscountMinor
			if net > 0 {
				positive += net
			}
			if perItemSplit {
				switch r.IntN(3) {
				case 0:
					d := money.Divisor(100 + r.Int64N(400))
					it.SplitDivisor = &d
				case 1:
					s := r.Int64N(abs(net)+1) * sign(net)
					it.MyShareMinor = &s
				}
			}
			in.Items = append(in.Items, it)
		}
		if n == 0 {
			in.GrossMinor = r.Int64N(100_000) - 10_000
			positive = max(in.GrossMinor, 0)
		}
		if positive > 0 && r.IntN(2) == 0 {
			in.BillDiscountMinor = r.Int64N(positive + 1)
		}
		if !perItemSplit && r.IntN(2) == 0 {
			d := money.Divisor(100 + r.Int64N(300))
			in.SplitDivisor = &d
		}
		got, err := Compute(in)
		if err != nil {
			t.Fatalf("iter %d: unexpected error %v for %+v", iter, err, in)
		}
		assertInvariants(t, in, got)
		// Base total must equal a direct conversion of E_B (up to the apportioning
		// of an exact total, which is identical by construction).
		direct, err := money.ConvertToBase(got.EffectiveMinor, in.CurrencyCode, in.BaseCurrency, in.ExchangeRate)
		if err != nil || direct != got.EffectiveBaseMinor {
			t.Fatalf("iter %d: base %d != convert(E_B)=%d", iter, got.EffectiveBaseMinor, direct)
		}
	}
}

func abs(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func sign(v int64) int64 {
	if v < 0 {
		return -1
	}
	return 1
}

func TestItemErrorCarriesIndex(t *testing.T) {
	_, err := Compute(BillInput{CurrencyCode: "EUR", BaseCurrency: "EUR", ExchangeRate: money.RateOne,
		Items: []ItemInput{{GrossMinor: 100}, {GrossMinor: 100, DiscountMinor: 200}}})
	var ie *ItemError
	if !errors.As(err, &ie) || ie.Index != 1 || !errors.Is(err, ErrDiscountExceedsBase) {
		t.Fatalf("want ItemError{1, ErrDiscountExceedsBase}, got %v", err)
	}
	if err.Error() != "item 1: "+ErrDiscountExceedsBase.Error() {
		t.Fatalf("message changed: %q", err.Error())
	}
}
