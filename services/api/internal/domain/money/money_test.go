package money

import (
	"encoding/json"
	"errors"
	"math"
	"math/big"
	"math/rand/v2"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestDivRoundHalfAwayFromZero(t *testing.T) {
	cases := []struct{ a, b, want int64 }{
		{5, 2, 3}, {-5, 2, -3}, {5, -2, -3}, {-5, -2, 3},
		{4, 2, 2}, {7, 3, 2}, {8, 3, 3}, {-7, 3, -2}, {-8, 3, -3},
		{1, 3, 0}, {-1, 3, 0}, {0, 7, 0}, {1999, 2, 1000}, {1998, 3, 666},
		{math.MaxInt64, 2, math.MaxInt64/2 + 1}, {math.MinInt64 + 1, 2, math.MinInt64 / 2},
		{math.MaxInt64, math.MaxInt64, 1}, {math.MaxInt64 - 1, math.MaxInt64, 1},
	}
	for _, c := range cases {
		got, err := DivRound(c.a, c.b)
		if err != nil || got != c.want {
			t.Errorf("DivRound(%d,%d) = %d,%v want %d", c.a, c.b, got, err, c.want)
		}
	}
	if _, err := DivRound(1, 0); !errors.Is(err, ErrDivideByZero) {
		t.Errorf("expected ErrDivideByZero, got %v", err)
	}
}

func TestDivRoundMatchesBig(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for i := 0; i < 20000; i++ {
		a := r.Int64N(2_000_000) - 1_000_000
		b := r.Int64N(2000) - 1000
		if b == 0 {
			continue
		}
		got, _ := DivRound(a, b)
		want := bigDivRound(big.NewInt(a), big.NewInt(b)).Int64()
		if got != want {
			t.Fatalf("DivRound(%d,%d)=%d big=%d", a, b, got, want)
		}
	}
}

func TestParseFixed(t *testing.T) {
	ok := []struct {
		in   string
		want Rate
		str  string
	}{
		{"1", RateOne, "1"}, {"1.0825", 108_250_000, "1.0825"}, {"0.00000001", 1, "0.00000001"},
		{" 0.92345678 ", 92_345_678, "0.92345678"}, {"+2.50", 250_000_000, "2.5"},
		{".5", 50_000_000, "0.5"}, {"7.", 700_000_000, "7"}, {"1.230000000", 123_000_000, "1.23"},
		{"-1.5", -150_000_000, "-1.5"}, {"0", 0, "0"}, {"-0", 0, "0"}, {"9999999999.99999999", 999_999_999_999_999_999, "9999999999.99999999"},
	}
	for _, c := range ok {
		got, err := ParseRate(c.in)
		if err != nil || got != c.want {
			t.Errorf("ParseRate(%q) = %d,%v want %d", c.in, got, err, c.want)
			continue
		}
		if got.String() != c.str {
			t.Errorf("Rate(%d).String() = %q want %q", got, got.String(), c.str)
		}
	}
	bad := []string{"", ".", "-", "1.000000001", "1e5", "1,5", "abc", "1.2.3", "12345678901", "NaN", "--1"}
	for _, s := range bad {
		if _, err := ParseRate(s); !errors.Is(err, ErrInvalidDecimal) {
			t.Errorf("ParseRate(%q) expected ErrInvalidDecimal, got %v", s, err)
		}
	}
	if d, err := ParseDivisor("3"); err != nil || d != 300 {
		t.Errorf("ParseDivisor(3) = %d,%v", d, err)
	}
	if _, err := ParseDivisor("2.555"); err == nil {
		t.Error("ParseDivisor must reject 3 decimals")
	}
	if _, err := ParseDivisor("10000"); err == nil {
		t.Error("ParseDivisor must reject > NUMERIC(6,2)")
	}
	if q, err := ParseQuantity("0.455"); err != nil || q != 455 || q.String() != "0.455" {
		t.Errorf("ParseQuantity(0.455) = %d,%v", q, err)
	}
}

func TestFixedJSON(t *testing.T) {
	var v struct {
		R Rate     `json:"r"`
		D Divisor  `json:"d"`
		Q Quantity `json:"q"`
	}
	if err := json.Unmarshal([]byte(`{"r":1.0825,"d":"2","q":"0.5"}`), &v); err != nil {
		t.Fatal(err)
	}
	if v.R != 108_250_000 || v.D != 200 || v.Q != 500 {
		t.Fatalf("unexpected %+v", v)
	}
	out, _ := json.Marshal(v)
	if string(out) != `{"r":"1.0825","d":"2","q":"0.5"}` {
		t.Fatalf("marshal = %s", out)
	}
	// A float literal that is not exactly representable must still parse exactly.
	if err := json.Unmarshal([]byte(`{"r":0.1}`), &v); err != nil || v.R != 10_000_000 {
		t.Fatalf("0.1 parsed as %d (%v)", v.R, err)
	}
	if err := json.Unmarshal([]byte(`{"r":1e-3}`), &v); err == nil {
		t.Fatal("exponent notation must be rejected")
	}
}

func TestNumericRoundTrip(t *testing.T) {
	for _, in := range []string{"1", "1.0825", "0.00000001", "1234.5"} {
		r, _ := ParseRate(in)
		n, err := r.NumericValue()
		if err != nil {
			t.Fatal(err)
		}
		var back Rate
		if err := back.ScanNumeric(n); err != nil || back != r {
			t.Fatalf("roundtrip %s: %d %v", in, back, err)
		}
	}
	// NUMERIC(6,2) as returned by Postgres: Int=250, Exp=-2 => 2.50
	var d Divisor
	if err := d.ScanNumeric(pgtype.Numeric{Int: big.NewInt(250), Exp: -2, Valid: true}); err != nil || d != 250 {
		t.Fatalf("divisor scan = %d %v", d, err)
	}
	// Positive exponent: 3e2 = 300.000
	var q Quantity
	if err := q.ScanNumeric(pgtype.Numeric{Int: big.NewInt(3), Exp: 2, Valid: true}); err != nil || q != 300_000 {
		t.Fatalf("quantity scan = %d %v", q, err)
	}
	if err := d.ScanNumeric(pgtype.Numeric{Int: big.NewInt(2501), Exp: -3, Valid: true}); err == nil {
		t.Fatal("over-precise numeric must be rejected")
	}
	if err := d.ScanNumeric(pgtype.Numeric{NaN: true, Valid: true}); err == nil {
		t.Fatal("NaN must be rejected")
	}
	if err := d.ScanNumeric(pgtype.Numeric{}); err == nil {
		t.Fatal("NULL must be rejected for non-pointer types")
	}
}

func TestCurrency(t *testing.T) {
	for code, want := range map[string]int{"EUR": 2, "USD": 2, "JPY": 0, "KWD": 3, "CHF": 2, "HUF": 2} {
		got, err := MinorExponent(code)
		if err != nil || got != want {
			t.Errorf("MinorExponent(%s) = %d,%v want %d", code, got, err, want)
		}
	}
	for _, bad := range []string{"eur", "EURO", "", "XXX", "E1R"} {
		if err := ValidateCurrency(bad); !errors.Is(err, ErrUnknownCurrency) {
			t.Errorf("ValidateCurrency(%q) = %v", bad, err)
		}
	}
}

func TestConvertToBase(t *testing.T) {
	rate := func(s string) Rate { r, _ := ParseRate(s); return r }
	cases := []struct {
		amount int64
		from   string
		rate   Rate
		want   int64
		name   string
	}{
		{1992, "EUR", RateOne, 1992, "identity"},
		{1000, "USD", rate("0.92345678"), 923, "usd->eur 9.2345678 -> 9.23"},
		{1005, "USD", rate("0.5"), 503, "half rounds away from zero"},
		{-1005, "USD", rate("0.5"), -503, "negative half rounds away from zero"},
		{1500, "JPY", rate("0.0061"), 915, "JPY (exp 0) 1500 yen -> 9.15 EUR"},
		{1234, "KWD", rate("2.98"), 368, "KWD (exp 3) 1.234 KWD -> 3.67732 EUR"},
		{-250, "CHF", rate("1.0625"), -266, "refund converts symmetrically"},
	}
	for _, c := range cases {
		got, err := ConvertToBase(c.amount, c.from, "EUR", c.rate)
		if err != nil || got != c.want {
			t.Errorf("%s: got %d,%v want %d", c.name, got, err, c.want)
		}
	}
	if _, err := ConvertToBase(100, "EUR", "EUR", rate("1.1")); !errors.Is(err, ErrInvalidRate) {
		t.Error("same-currency non-1 rate must fail")
	}
	if _, err := ConvertToBase(100, "USD", "EUR", 0); !errors.Is(err, ErrInvalidRate) {
		t.Error("zero rate must fail")
	}
	if got, _ := ConvertToBase(915, "EUR", "JPY", rate("163.93")); got != 1500 {
		t.Errorf("EUR->JPY = %d want 1500", got)
	}
}

func TestConvertAllToBaseSumsExactly(t *testing.T) {
	r, _ := ParseRate("0.33333333")
	total, parts, err := ConvertAllToBase([]int64{1, 1, 1, 1, 1, 1}, "USD", "EUR", r)
	if err != nil {
		t.Fatal(err)
	}
	// Each part alone rounds to 0, but the total 6*0.33333333 = 1.99999998 -> 2.
	sum := int64(0)
	for _, p := range parts {
		sum += p
	}
	if total != 2 || sum != 2 {
		t.Fatalf("total=%d parts=%v", total, parts)
	}
}

func TestApportionProperties(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 9))
	for iter := 0; iter < 5000; iter++ {
		n := 1 + r.IntN(8)
		total := r.Int64N(200_001) - 100_000
		weights := make([]int64, n)
		var sum int64
		for i := range weights {
			weights[i] = r.Int64N(20_001) - 5_000
			sum += weights[i]
		}
		if sum == 0 {
			continue
		}
		parts, err := AllocateProportional(total, weights)
		if err != nil {
			t.Fatal(err)
		}
		var got int64
		for i, p := range parts {
			got += p
			// |part - exact| < 1  <=>  |part*sum - total*w| < |sum|
			diff := new(big.Int).Sub(new(big.Int).Mul(big.NewInt(p), big.NewInt(sum)),
				new(big.Int).Mul(big.NewInt(total), big.NewInt(weights[i])))
			if diff.Abs(diff).Cmp(new(big.Int).Abs(big.NewInt(sum))) >= 0 {
				t.Fatalf("part %d=%d too far from exact (total=%d weights=%v)", i, p, total, weights)
			}
		}
		if got != total {
			t.Fatalf("sum(parts)=%d want %d (weights=%v)", got, total, weights)
		}
	}
	if _, err := AllocateProportional(10, []int64{5, -5}); !errors.Is(err, ErrDivideByZero) {
		t.Fatal("zero weight sum must fail")
	}
	got, _ := AllocateProportional(100, []int64{1, 1, 1})
	if got[0] != 34 || got[1] != 33 || got[2] != 33 {
		t.Fatalf("tie-break should favour lowest index, got %v", got)
	}
}

func TestCheckAmount(t *testing.T) {
	if CheckAmount(MaxAbsAmountMinor) != nil || CheckAmount(-MaxAbsAmountMinor) != nil {
		t.Fatal("bounds must be inclusive")
	}
	if !errors.Is(CheckAmount(MaxAbsAmountMinor+1), ErrAmountOutOfRange) {
		t.Fatal("expected out of range")
	}
}
