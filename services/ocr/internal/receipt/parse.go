package receipt

import (
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// ErrNoAmount is returned when a string holds no parsable amount.
var ErrNoAmount = errors.New("receipt: no amount")

// minorExponents mirrors services/api/internal/domain/money (ISO 4217 minor
// units that differ from 2). The modules share no code by design; the
// TestMinorExponentsPinned test keeps both tables honest.
var minorExponents = map[string]int{
	"BIF": 0, "CLP": 0, "DJF": 0, "GNF": 0, "ISK": 0, "JPY": 0, "KMF": 0, "KRW": 0,
	"PYG": 0, "RWF": 0, "UGX": 0, "UYI": 0, "VND": 0, "VUV": 0, "XAF": 0, "XOF": 0, "XPF": 0,
	"BHD": 3, "IQD": 3, "JOD": 3, "KWD": 3, "LYD": 3, "OMR": 3, "TND": 3,
}

// MinorExponent returns the minor-unit exponent of a currency (default 2).
func MinorExponent(code string) int {
	if e, ok := minorExponents[code]; ok {
		return e
	}
	return 2
}

var currencyAliases = map[string]string{
	"€": "EUR", "EURO": "EUR", "EUROS": "EUR", "EUR": "EUR",
	"£": "GBP", "GBP": "GBP",
	"CHF": "CHF", "FR.": "CHF", "SFR": "CHF", "SFR.": "CHF",
	"USD": "USD", "US$": "USD",
	"¥": "JPY", "JPY": "JPY", "YEN": "JPY",
	"KR": "", "$": "", // ambiguous: let the caller fall back
}

var isoCode = regexp.MustCompile(`^[A-Z]{3}$`)

// NormalizeCurrency maps printed currency markers to ISO 4217, or "" when
// unknown / ambiguous (the API then uses the workspace base currency).
func NormalizeCurrency(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	if v, ok := currencyAliases[s]; ok {
		return v
	}
	if isoCode.MatchString(s) {
		return s
	}
	return ""
}

var numberGroupRe = regexp.MustCompile(`\d[\d.,]*`)

// ParseAmount converts a printed amount into minor units of a currency with
// the given exponent. It understands comma or dot decimals, thousands
// separators, currency markers, VAT class letters ("1,99 A"), and negative
// amounts written "-0,25", "0,25-" or "(0,25)".
func ParseAmount(s string, exponent int) (int64, error) {
	t := strings.TrimSpace(s)
	if t == "" {
		return 0, ErrNoAmount
	}
	neg := false
	if strings.HasPrefix(t, "(") && strings.HasSuffix(t, ")") {
		neg, t = true, t[1:len(t)-1]
	}
	var b strings.Builder
	for _, r := range t {
		switch {
		case unicode.IsDigit(r), r == ',', r == '.':
			b.WriteRune(r)
		case r == '-' || r == '−' || r == '–':
			neg = true
		}
	}
	num := strings.Trim(b.String(), ".,")
	if num == "" || !strings.ContainsAny(num, "0123456789") {
		return 0, ErrNoAmount
	}
	// "2 x 1,19" or "0,455 kg x 2,19" hold several numbers: never glue them
	// into one amount.
	if len(numberGroupRe.FindAllString(t, -1)) > 1 {
		return 0, fmt.Errorf("%w: ambiguous amount %q", ErrNoAmount, s)
	}
	intPart, frac := splitDecimal(num, exponent)
	intPart = strings.NewReplacer(",", "", ".", "").Replace(intPart)
	if len(frac) > exponent {
		// More decimals than the currency has: round half away from zero.
		r, ok := new(big.Rat).SetString(intPart + "." + frac)
		if !ok {
			return 0, fmt.Errorf("receipt: invalid amount %q", s)
		}
		r.Mul(r, new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(exponent)), nil)))
		q, rem := new(big.Int).QuoRem(r.Num(), r.Denom(), new(big.Int))
		if new(big.Int).Lsh(rem, 1).Cmp(r.Denom()) >= 0 {
			q.Add(q, big.NewInt(1))
		}
		if !q.IsInt64() {
			return 0, fmt.Errorf("receipt: amount out of range %q", s)
		}
		v := q.Int64()
		if neg {
			v = -v
		}
		return v, nil
	}
	frac += strings.Repeat("0", exponent-len(frac))
	if intPart == "" {
		intPart = "0"
	}
	v, err := strconv.ParseInt(intPart+frac, 10, 64)
	if err != nil || v > 10_000_000_000_000 {
		return 0, fmt.Errorf("receipt: invalid amount %q", s)
	}
	if neg {
		v = -v
	}
	return v, nil
}

// splitDecimal decides which separator (if any) is the decimal point:
//   - both ',' and '.' present: the last one ("1.234,56", "1,234.56")
//   - one kind, repeated: thousands ("1.234.567")
//   - one kind, exactly 3 trailing digits after a non-zero integer part:
//     thousands ("1.234"), unless the currency has 3 decimals
//   - otherwise: decimal ("1,99", "0,455", "12.5")
func splitDecimal(num string, exponent int) (string, string) {
	lastComma, lastDot := strings.LastIndex(num, ","), strings.LastIndex(num, ".")
	if lastComma < 0 && lastDot < 0 {
		return num, ""
	}
	sep := max(lastComma, lastDot)
	intPart, tail := num[:sep], num[sep+1:]
	if lastComma >= 0 && lastDot >= 0 {
		return intPart, tail
	}
	sepChar := num[sep : sep+1]
	if strings.Count(num, sepChar) > 1 {
		return num, ""
	}
	if len(tail) == 3 && exponent != 3 && strings.Trim(intPart, "0") != "" {
		return num, ""
	}
	return intPart, tail
}

var (
	// trailingAmountRe finds the amount at the right edge of a printed row,
	// optionally followed by a VAT class ("1,99 A", "-0,50 A", "0,25- B", "12,31").
	trailingAmountRe = regexp.MustCompile(`(?:^|\s)(-?\d{1,3}(?:[.,]\d{3})*[.,]\d{2}-?|-?\d+[.,]\d{2}-?)\s*(?:[A-Z]{1,2}\*?|\*)?\s*$`)
	// detailRe matches quantity / unit-price rows printed under a product.
	detailRe = regexp.MustCompile(`(?i)^\s*(\d+(?:[.,]\d+)?)\s*(kg|g|l|ml|stk|st|x)?\s*[x×*]\s*\d+[.,]\d{2}`)
)

// SplitRow splits a verbatim receipt row into its name and trailing amount.
// ok is false when the row has no amount at its right edge.
func SplitRow(row string) (name, amount string, ok bool) {
	row = strings.TrimSpace(row)
	m := trailingAmountRe.FindStringSubmatchIndex(row)
	if m == nil {
		return row, "", false
	}
	return strings.TrimSpace(row[:m[2]]), row[m[2]:m[3]], true
}

// DetailQuantity reads the quantity of a "2 x 1,19" / "0,455 kg x 2,19 EUR/kg"
// row; ok is false for anything else.
func DetailQuantity(row string) (float64, bool) {
	m := detailRe.FindStringSubmatch(row)
	if m == nil {
		return 0, false
	}
	return ParseQuantity(m[1]), true
}

var qtyRe = regexp.MustCompile(`(\d+(?:[.,]\d+)?)`)

// ParseQuantity reads "2", "2 x", "0,455 kg", "1.5" (default 1, max 3 dp).
func ParseQuantity(s string) float64 {
	m := qtyRe.FindString(s)
	if m == "" {
		return 1
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(m, ",", "."), 64)
	if err != nil || v <= 0 || v > 9_999_999 {
		return 1
	}
	return float64(int64(v*1000+0.5)) / 1000
}

var dateLayouts = []string{
	"2006-01-02", "02.01.2006", "02.01.06", "2.1.2006", "2.1.06", "02/01/2006", "02/01/06",
	"02-01-2006", "2006/01/02", "02.01.2006 15:04", "02.01.06 15:04", "02.01.2006 15:04:05",
}

var dateToken = regexp.MustCompile(`\d{1,4}[./-]\d{1,2}[./-]\d{2,4}`)

// ParseDate normalizes printed dates (German day-first) to YYYY-MM-DD.
func ParseDate(s string) (string, bool) {
	t := strings.TrimSpace(s)
	if m := dateToken.FindString(t); m != "" {
		t = m
	}
	for _, layout := range dateLayouts {
		if d, err := time.Parse(layout, t); err == nil {
			if d.Year() < 2000 || d.Year() > 2100 {
				return "", false
			}
			return d.Format("2006-01-02"), true
		}
	}
	return "", false
}
