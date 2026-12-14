package service_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/folio/folio/services/api/internal/domain/accounting"
	"github.com/folio/folio/services/api/internal/domain/money"
	"github.com/folio/folio/services/api/internal/service"
)

// The accounting parity contract: packages/shared re-implements the money
// math in TypeScript for instant (0 ms) previews. This test generates the
// expected answers from the Go implementation into
// contract/accounting-parity.v1.json; Vitest must reproduce every entry.
// Regenerate with UPDATE_CONTRACT=1 after an intentional math change.
//
// int64 values that can exceed 2^53 are encoded as decimal strings.

type parityFile struct {
	Version           int              `json:"version"`
	MaxAbsAmountMinor int64            `json:"max_abs_amount_minor"`
	Palette           []string         `json:"umbrella_palette"`
	Currencies        []string         `json:"supported_currencies"`
	Exponents         map[string]int   `json:"non_default_exponents"`
	DivRound          []divRoundCase   `json:"div_round"`
	ParseFixed        []parseFixedCase `json:"parse_fixed"`
	ConvertToBase     []fxCase         `json:"convert_to_base"`
	ConvertAll        []fxAllCase      `json:"convert_all_to_base"`
	Allocate          []allocateCase   `json:"allocate_proportional"`
	DueDate           []dueDateCase    `json:"due_date"`
	ShiftMonth        []shiftMonthCase `json:"shift_month"`
	Compute           []computeCase    `json:"compute"`
}

type divRoundCase struct {
	A    string `json:"a"`
	B    string `json:"b"`
	Want string `json:"want,omitempty"`
	Err  string `json:"error,omitempty"`
}

type parseFixedCase struct {
	Kind   string `json:"kind"` // rate | divisor | quantity
	In     string `json:"in"`
	Scaled string `json:"scaled,omitempty"`
	Format string `json:"format,omitempty"`
	Err    string `json:"error,omitempty"`
}

type fxCase struct {
	Amount int64  `json:"amount"`
	From   string `json:"from"`
	Base   string `json:"base"`
	Rate   string `json:"rate"`
	Want   *int64 `json:"want,omitempty"`
	Err    string `json:"error,omitempty"`
}

type fxAllCase struct {
	Amounts []int64 `json:"amounts"`
	From    string  `json:"from"`
	Base    string  `json:"base"`
	Rate    string  `json:"rate"`
	Total   int64   `json:"total"`
	Parts   []int64 `json:"parts"`
}

type allocateCase struct {
	Total   int64   `json:"total"`
	Weights []int64 `json:"weights"`
	Want    []int64 `json:"want,omitempty"`
	Err     string  `json:"error,omitempty"`
}

type dueDateCase struct {
	Month string `json:"month"`
	Day   int    `json:"day"`
	Want  string `json:"want,omitempty"`
	Err   string `json:"error,omitempty"`
}

type shiftMonthCase struct {
	Month string `json:"month"`
	N     int    `json:"n"`
	Want  string `json:"want"`
}

type itemIn struct {
	GrossMinor    int64   `json:"gross_minor"`
	DiscountMinor int64   `json:"discount_minor"`
	SplitDivisor  *string `json:"split_divisor"`
	MyShareMinor  *int64  `json:"my_share_minor"`
}

type billIn struct {
	CurrencyCode      string   `json:"currency_code"`
	BaseCurrency      string   `json:"base_currency"`
	ExchangeRate      string   `json:"exchange_rate"`
	GrossMinor        int64    `json:"gross_minor"`
	BillDiscountMinor int64    `json:"bill_discount_minor"`
	SplitDivisor      *string  `json:"split_divisor"`
	MyShareMinor      *int64   `json:"my_share_minor"`
	Items             []itemIn `json:"items"`
}

type itemOut struct {
	NetMinor           int64 `json:"net_minor"`
	ShareMinor         int64 `json:"share_minor"`
	EffectiveMinor     int64 `json:"effective_minor"`
	EffectiveBaseMinor int64 `json:"effective_base_minor"`
}

type billOut struct {
	GrossMinor         int64     `json:"gross_minor"`
	TotalDiscountMinor int64     `json:"total_discount_minor"`
	NetMinor           int64     `json:"net_minor"`
	EffectiveMinor     int64     `json:"effective_minor"`
	EffectiveBaseMinor int64     `json:"effective_base_minor"`
	Items              []itemOut `json:"items"`
}

type computeCase struct {
	Name  string   `json:"name"`
	Input billIn   `json:"input"`
	Want  *billOut `json:"want,omitempty"`
	Err   string   `json:"error,omitempty"`
}

// errorCode maps Go sentinel errors to the stable codes the TS port returns.
func errorCode(err error) string {
	for code, target := range map[string]error{
		"negative_discount":     accounting.ErrNegativeDiscount,
		"discount_exceeds_base": accounting.ErrDiscountExceedsBase,
		"invalid_divisor":       accounting.ErrInvalidDivisor,
		"split_and_share":       accounting.ErrSplitAndShare,
		"share_out_of_range":    accounting.ErrShareOutOfRange,
		"mixed_split_levels":    accounting.ErrMixedSplitLevels,
		"too_many_items":        accounting.ErrTooManyItems,
		"unknown_currency":      money.ErrUnknownCurrency,
		"invalid_rate":          money.ErrInvalidRate,
		"amount_out_of_range":   money.ErrAmountOutOfRange,
		"invalid_decimal":       money.ErrInvalidDecimal,
		"divide_by_zero":        money.ErrDivideByZero,
		"invalid_month":         accounting.ErrInvalidMonth,
	} {
		if errors.Is(err, target) {
			return code
		}
	}
	return "other:" + err.Error()
}

func ptr[T any](v T) *T { return &v }

func mustRate(s string) money.Rate {
	r, err := money.ParseRate(s)
	if err != nil {
		panic(err)
	}
	return r
}

func buildParity() parityFile {
	r := rand.New(rand.NewPCG(20261214, 5))
	pf := parityFile{Version: 1, MaxAbsAmountMinor: money.MaxAbsAmountMinor, Palette: service.UmbrellaPalette,
		Currencies: money.SupportedCurrencies(), Exponents: money.NonDefaultExponents()}

	// DivRound: hand-picked edges (ties, signs, int64 extremes) + random.
	pairs := [][2]int64{{5, 2}, {-5, 2}, {5, -2}, {-5, -2}, {7, 3}, {8, 3}, {-7, 3}, {-8, 3}, {1, 3}, {-1, 3}, {0, 7},
		{1999, 2}, {1998, 3}, {math.MaxInt64, 2}, {math.MinInt64 + 1, 2}, {math.MaxInt64, math.MaxInt64}, {math.MaxInt64 - 1, math.MaxInt64},
		{1, 0}, {-15, 10}, {15, 10}, {25, 10}, {-25, 10}}
	for i := 0; i < 200; i++ {
		b := r.Int64N(20_000) - 10_000
		pairs = append(pairs, [2]int64{r.Int64N(2_000_000_000) - 1_000_000_000, b})
	}
	for _, p := range pairs {
		c := divRoundCase{A: strconv.FormatInt(p[0], 10), B: strconv.FormatInt(p[1], 10)}
		if v, err := money.DivRound(p[0], p[1]); err != nil {
			c.Err = errorCode(err)
		} else {
			c.Want = strconv.FormatInt(v, 10)
		}
		pf.DivRound = append(pf.DivRound, c)
	}

	// Fixed-point parsing / formatting of wire decimals.
	inputs := map[string][]string{
		"rate":     {"1", "1.0825", "0.00000001", " 0.92345678 ", "+2.50", ".5", "7.", "1.230000000", "-1.5", "0", "-0", "9999999999.99999999", "", ".", "-", "1.000000001", "1e5", "1,5", "abc", "1.2.3", "12345678901", "NaN", "--1", "0.1", "163.93"},
		"divisor":  {"2", "2.5", "3", "1", "0.5", "2.555", "10000", "9999.99", "1.00"},
		"quantity": {"1", "0.455", "2.455", "10", "0.0005", "1234567.123", "12345678", "3,5"},
	}
	for _, kind := range []string{"rate", "divisor", "quantity"} {
		for _, in := range inputs[kind] {
			c := parseFixedCase{Kind: kind, In: in}
			var scaled int64
			var format string
			var err error
			switch kind {
			case "rate":
				var v money.Rate
				v, err = money.ParseRate(in)
				scaled, format = int64(v), v.String()
			case "divisor":
				var v money.Divisor
				v, err = money.ParseDivisor(in)
				scaled, format = int64(v), v.String()
			default:
				var v money.Quantity
				v, err = money.ParseQuantity(in)
				scaled, format = int64(v), v.String()
			}
			if err != nil {
				c.Err = errorCode(err)
			} else {
				c.Scaled, c.Format = strconv.FormatInt(scaled, 10), format
			}
			pf.ParseFixed = append(pf.ParseFixed, c)
		}
	}

	// FX conversion across exponents.
	rates := []string{"1", "0.92345678", "0.5", "0.0061", "2.98", "1.0625", "163.93", "0.33333333", "1.08250001"}
	ccys := []string{"EUR", "USD", "JPY", "KWD", "CHF"}
	for i := 0; i < 250; i++ {
		from, base := ccys[r.IntN(len(ccys))], ccys[r.IntN(len(ccys))]
		rate := rates[r.IntN(len(rates))]
		if from == base {
			rate = "1"
		}
		c := fxCase{Amount: r.Int64N(2_000_000) - 500_000, From: from, Base: base, Rate: rate}
		if v, err := money.ConvertToBase(c.Amount, from, base, mustRate(rate)); err != nil {
			c.Err = errorCode(err)
		} else {
			c.Want = &v
		}
		pf.ConvertToBase = append(pf.ConvertToBase, c)
	}
	pf.ConvertToBase = append(pf.ConvertToBase,
		fxCase{Amount: 100, From: "EUR", Base: "EUR", Rate: "1.1", Err: "invalid_rate"},
		fxCase{Amount: 100, From: "USD", Base: "EUR", Rate: "0", Err: "invalid_rate"},
		fxCase{Amount: 100, From: "XXX", Base: "EUR", Rate: "1.5", Err: "unknown_currency"})
	for i := 0; i < 80; i++ {
		n := 1 + r.IntN(8)
		amounts := make([]int64, n)
		for j := range amounts {
			amounts[j] = r.Int64N(50_000) - 10_000
		}
		from := ccys[1+r.IntN(len(ccys)-1)]
		rate := rates[1+r.IntN(len(rates)-1)]
		total, parts, err := money.ConvertAllToBase(amounts, from, "EUR", mustRate(rate))
		if err != nil {
			panic(err)
		}
		pf.ConvertAll = append(pf.ConvertAll, fxAllCase{Amounts: amounts, From: from, Base: "EUR", Rate: rate, Total: total, Parts: parts})
	}

	// Largest-remainder allocation incl. ties and signs.
	allocs := []allocateCase{{Total: 100, Weights: []int64{1, 1, 1}}, {Total: -100, Weights: []int64{1, 1, 1}}, {Total: 10, Weights: []int64{5, -5}},
		{Total: 7, Weights: []int64{2, 2, 2, 2}}, {Total: 0, Weights: []int64{3, 4}}, {Total: 1, Weights: []int64{-1, 2}}}
	for i := 0; i < 300; i++ {
		n := 1 + r.IntN(8)
		w := make([]int64, n)
		for j := range w {
			w[j] = r.Int64N(2_000) - 400
			if r.IntN(4) == 0 {
				w[j] = 3 // force remainder ties
			}
		}
		allocs = append(allocs, allocateCase{Total: r.Int64N(200_001) - 100_000, Weights: w})
	}
	for _, a := range allocs {
		if parts, err := money.AllocateProportional(a.Total, a.Weights); err != nil {
			a.Err = errorCode(err)
		} else {
			a.Want = parts
		}
		pf.Allocate = append(pf.Allocate, a)
	}

	// Periods.
	for _, c := range []struct {
		m string
		d int
	}{{"2026-02", 31}, {"2028-02", 30}, {"2026-04", 31}, {"2026-01", 1}, {"2026-01", 15}, {"2026-12", 31}, {"2026-01", 0}, {"2026-01", 32}, {"2026-13", 1}} {
		dc := dueDateCase{Month: c.m, Day: c.d}
		if d, err := accounting.DueDate(c.m, c.d); err != nil {
			dc.Err = "invalid"
		} else {
			dc.Want = d.Format("2006-01-02")
		}
		pf.DueDate = append(pf.DueDate, dc)
	}
	for _, c := range []struct {
		m string
		n int
	}{{"2026-12", 1}, {"2026-01", -1}, {"2026-08", -12}, {"2026-08", 0}, {"2026-03", 25}, {"2000-01", -1}} {
		w, _ := accounting.ShiftMonth(c.m, c.n)
		pf.ShiftMonth = append(pf.ShiftMonth, shiftMonthCase{Month: c.m, N: c.n, Want: w})
	}

	// Full bill computations: named scenarios + randomized (valid and invalid).
	named := map[string]billIn{
		"penny with discounts and pfand": {CurrencyCode: "EUR", BaseCurrency: "EUR", ExchangeRate: "1", BillDiscountMinor: 100,
			Items: []itemIn{{GrossMinor: 199}, {GrossMinor: 449, DiscountMinor: 50}, {GrossMinor: 249, SplitDivisor: ptr("2.5")}, {GrossMinor: -25}}},
		"bill level split": {CurrencyCode: "EUR", BaseCurrency: "EUR", ExchangeRate: "1", BillDiscountMinor: 500, SplitDivisor: ptr("2"),
			Items: []itemIn{{GrossMinor: 4500}, {GrossMinor: 2105}, {GrossMinor: -100}}},
		"explicit bill share": {CurrencyCode: "EUR", BaseCurrency: "EUR", ExchangeRate: "1", MyShareMinor: ptr(int64(2000)),
			Items: []itemIn{{GrossMinor: 4500}, {GrossMinor: 2105}}},
		"unitemized rent split":      {CurrencyCode: "EUR", BaseCurrency: "EUR", ExchangeRate: "1", GrossMinor: 105000, BillDiscountMinor: 5000, SplitDivisor: ptr("2")},
		"zero share coupon":          {CurrencyCode: "EUR", BaseCurrency: "EUR", ExchangeRate: "1", BillDiscountMinor: 80, Items: []itemIn{{GrossMinor: 500, MyShareMinor: ptr(int64(0))}, {GrossMinor: 300, MyShareMinor: ptr(int64(0))}}},
		"usd half cents":             {CurrencyCode: "USD", BaseCurrency: "EUR", ExchangeRate: "0.5", Items: []itemIn{{GrossMinor: 1}, {GrossMinor: 1}, {GrossMinor: 1}}},
		"jpy to eur":                 {CurrencyCode: "JPY", BaseCurrency: "EUR", ExchangeRate: "0.0061", Items: []itemIn{{GrossMinor: 1000}, {GrossMinor: 500}}},
		"err discount above gross":   {CurrencyCode: "EUR", BaseCurrency: "EUR", ExchangeRate: "1", Items: []itemIn{{GrossMinor: 100, DiscountMinor: 101}}},
		"err mixed split":            {CurrencyCode: "EUR", BaseCurrency: "EUR", ExchangeRate: "1", SplitDivisor: ptr("2"), Items: []itemIn{{GrossMinor: 100, SplitDivisor: ptr("2")}}},
		"err split and share":        {CurrencyCode: "EUR", BaseCurrency: "EUR", ExchangeRate: "1", Items: []itemIn{{GrossMinor: 100, SplitDivisor: ptr("2"), MyShareMinor: ptr(int64(10))}}},
		"err share range":            {CurrencyCode: "EUR", BaseCurrency: "EUR", ExchangeRate: "1", Items: []itemIn{{GrossMinor: -100, MyShareMinor: ptr(int64(1))}}},
		"err divisor below one":      {CurrencyCode: "EUR", BaseCurrency: "EUR", ExchangeRate: "1", Items: []itemIn{{GrossMinor: 100, SplitDivisor: ptr("0.5")}}},
		"err negative bill discount": {CurrencyCode: "EUR", BaseCurrency: "EUR", ExchangeRate: "1", BillDiscountMinor: -1, Items: []itemIn{{GrossMinor: 100}}},
		"err unknown currency":       {CurrencyCode: "EURO", BaseCurrency: "EUR", ExchangeRate: "1"},
		"err same ccy rate":          {CurrencyCode: "EUR", BaseCurrency: "EUR", ExchangeRate: "1.1", GrossMinor: 1},
		"err amount range":           {CurrencyCode: "EUR", BaseCurrency: "EUR", ExchangeRate: "1", Items: []itemIn{{GrossMinor: money.MaxAbsAmountMinor + 1}}},
		"err coupon above purchases": {CurrencyCode: "EUR", BaseCurrency: "EUR", ExchangeRate: "1", BillDiscountMinor: 101, Items: []itemIn{{GrossMinor: 100}, {GrossMinor: -50}}},
	}
	names := make([]string, 0, len(named))
	for k := range named {
		names = append(names, k)
	}
	sortStrings(names)
	for _, n := range names {
		pf.Compute = append(pf.Compute, compute(n, named[n]))
	}
	divs := []string{"1", "1.5", "2", "2.5", "3", "4", "0.5"}
	for i := 0; i < 400; i++ {
		in := billIn{BaseCurrency: "EUR"}
		if r.IntN(3) == 0 {
			in.CurrencyCode, in.ExchangeRate = "EUR", "1"
		} else {
			in.CurrencyCode, in.ExchangeRate = ccys[1+r.IntN(len(ccys)-1)], rates[1+r.IntN(len(rates)-1)]
		}
		n := r.IntN(10)
		perItem := r.IntN(2) == 0
		var positive int64
		for j := 0; j < n; j++ {
			g := r.Int64N(50_000) - 5_000
			it := itemIn{GrossMinor: g}
			if g > 0 && r.IntN(3) == 0 {
				it.DiscountMinor = r.Int64N(g + 1)
			}
			net := it.GrossMinor - it.DiscountMinor
			if net > 0 {
				positive += net
			}
			if perItem {
				switch r.IntN(3) {
				case 0:
					it.SplitDivisor = ptr(divs[r.IntN(len(divs))])
				case 1:
					s := r.Int64N(absI(net)+1) * signI(net)
					if r.IntN(25) == 0 {
						s = net + 1 // occasionally out of range
					}
					it.MyShareMinor = &s
				}
			}
			in.Items = append(in.Items, it)
		}
		if n == 0 {
			in.GrossMinor = r.Int64N(100_000) - 10_000
			positive = max(in.GrossMinor, 0)
		}
		if r.IntN(2) == 0 {
			in.BillDiscountMinor = r.Int64N(positive + 2) // may exceed: error case
		}
		if !perItem && r.IntN(2) == 0 {
			in.SplitDivisor = ptr(divs[r.IntN(len(divs))])
		}
		if r.IntN(10) == 0 {
			in.MyShareMinor, in.SplitDivisor = ptr(r.Int64N(20_000)), nil
		}
		pf.Compute = append(pf.Compute, compute("random "+strconv.Itoa(i), in))
	}
	return pf
}

func absI(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func signI(v int64) int64 {
	if v < 0 {
		return -1
	}
	return 1
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func compute(name string, in billIn) computeCase {
	c := computeCase{Name: name, Input: in}
	div := func(s *string) (*money.Divisor, error) {
		if s == nil {
			return nil, nil
		}
		d, err := money.ParseDivisor(*s)
		return &d, err
	}
	rate, err := money.ParseRate(in.ExchangeRate)
	if err != nil {
		c.Err = errorCode(err)
		return c
	}
	calc := accounting.BillInput{CurrencyCode: in.CurrencyCode, BaseCurrency: in.BaseCurrency, ExchangeRate: rate,
		GrossMinor: in.GrossMinor, BillDiscountMinor: in.BillDiscountMinor, MyShareMinor: in.MyShareMinor}
	if calc.SplitDivisor, err = div(in.SplitDivisor); err != nil {
		c.Err = errorCode(err)
		return c
	}
	for _, it := range in.Items {
		d, err := div(it.SplitDivisor)
		if err != nil {
			c.Err = errorCode(err)
			return c
		}
		calc.Items = append(calc.Items, accounting.ItemInput{GrossMinor: it.GrossMinor, DiscountMinor: it.DiscountMinor, SplitDivisor: d, MyShareMinor: it.MyShareMinor})
	}
	tot, err := accounting.Compute(calc)
	if err != nil {
		c.Err = errorCode(err)
		return c
	}
	out := &billOut{GrossMinor: tot.GrossMinor, TotalDiscountMinor: tot.TotalDiscountMinor, NetMinor: tot.NetMinor,
		EffectiveMinor: tot.EffectiveMinor, EffectiveBaseMinor: tot.EffectiveBaseMinor, Items: []itemOut{}}
	for _, it := range tot.Items {
		out.Items = append(out.Items, itemOut{NetMinor: it.NetMinor, ShareMinor: it.ShareMinor, EffectiveMinor: it.EffectiveMinor, EffectiveBaseMinor: it.EffectiveBaseMinor})
	}
	c.Want = out
	return c
}

func TestAccountingParityContract(t *testing.T) {
	pf := buildParity()
	var errs, ok int
	for _, c := range pf.Compute {
		if c.Err != "" {
			errs++
		} else {
			ok++
		}
		if len(c.Err) > 6 && c.Err[:6] == "other:" {
			t.Fatalf("unmapped error in %q: %s", c.Name, c.Err)
		}
	}
	if errs < 20 || ok < 200 {
		t.Fatalf("parity set unbalanced: %d ok / %d errors", ok, errs)
	}
	got, err := json.MarshalIndent(pf, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	path := filepath.Join("..", "..", "..", "..", "contract", "accounting-parity.v1.json")
	if os.Getenv("UPDATE_CONTRACT") == "1" {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s (regenerate with UPDATE_CONTRACT=1): %v", path, err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s is stale: the Go money/accounting math changed. Review, then regenerate with UPDATE_CONTRACT=1 and make packages/shared pass again", path)
	}
}
