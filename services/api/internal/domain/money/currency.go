package money

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
)

// DefaultCurrency is the workspace default base currency (PRD §2.1).
const DefaultCurrency = "EUR"

// ErrUnknownCurrency is returned for codes that are not supported ISO 4217 codes.
var ErrUnknownCurrency = errors.New("money: unknown currency")

var codeRe = regexp.MustCompile(`^[A-Z]{3}$`)

// minorExponents lists ISO 4217 minor-unit exponents that differ from 2. Any other
// well-formed code in supported has exponent 2.
var minorExponents = map[string]int{
	"BIF": 0, "CLP": 0, "DJF": 0, "GNF": 0, "ISK": 0, "JPY": 0, "KMF": 0, "KRW": 0,
	"PYG": 0, "RWF": 0, "UGX": 0, "UYI": 0, "VND": 0, "VUV": 0, "XAF": 0, "XOF": 0, "XPF": 0,
	"BHD": 3, "IQD": 3, "JOD": 3, "KWD": 3, "LYD": 3, "OMR": 3, "TND": 3,
}

// supported is the set of active ISO 4217 currency codes Folio accepts.
var supported = func() map[string]struct{} {
	codes := []string{
		"AED", "AFN", "ALL", "AMD", "ANG", "AOA", "ARS", "AUD", "AWG", "AZN", "BAM", "BBD", "BDT", "BGN",
		"BHD", "BIF", "BMD", "BND", "BOB", "BRL", "BSD", "BTN", "BWP", "BYN", "BZD", "CAD", "CDF", "CHF",
		"CLP", "CNY", "COP", "CRC", "CUP", "CVE", "CZK", "DJF", "DKK", "DOP", "DZD", "EGP", "ERN", "ETB",
		"EUR", "FJD", "FKP", "GBP", "GEL", "GHS", "GIP", "GMD", "GNF", "GTQ", "GYD", "HKD", "HNL", "HTG",
		"HUF", "IDR", "ILS", "INR", "IQD", "IRR", "ISK", "JMD", "JOD", "JPY", "KES", "KGS", "KHR", "KMF",
		"KRW", "KWD", "KYD", "KZT", "LAK", "LBP", "LKR", "LRD", "LSL", "LYD", "MAD", "MDL", "MGA", "MKD",
		"MMK", "MNT", "MOP", "MRU", "MUR", "MVR", "MWK", "MXN", "MYR", "MZN", "NAD", "NGN", "NIO", "NOK",
		"NPR", "NZD", "OMR", "PAB", "PEN", "PGK", "PHP", "PKR", "PLN", "PYG", "QAR", "RON", "RSD", "RUB",
		"RWF", "SAR", "SBD", "SCR", "SDG", "SEK", "SGD", "SHP", "SLE", "SOS", "SRD", "SSP", "STN", "SYP",
		"SZL", "THB", "TJS", "TMT", "TND", "TOP", "TRY", "TTD", "TWD", "TZS", "UAH", "UGX", "USD", "UYI",
		"UYU", "UZS", "VES", "VND", "VUV", "WST", "XAF", "XCD", "XOF", "XPF", "YER", "ZAR", "ZMW", "ZWG",
	}
	m := make(map[string]struct{}, len(codes))
	for _, c := range codes {
		m[c] = struct{}{}
	}
	return m
}()

// ValidateCurrency checks that code is a supported ISO 4217 code (upper case).
func ValidateCurrency(code string) error {
	if !codeRe.MatchString(code) {
		return fmt.Errorf("%w: %q", ErrUnknownCurrency, code)
	}
	if _, ok := supported[code]; !ok {
		return fmt.Errorf("%w: %q", ErrUnknownCurrency, code)
	}
	return nil
}

// MinorExponent returns the number of minor-unit decimal places of code.
func MinorExponent(code string) (int, error) {
	if err := ValidateCurrency(code); err != nil {
		return 0, err
	}
	if e, ok := minorExponents[code]; ok {
		return e, nil
	}
	return 2, nil
}

// SupportedCurrencies returns every accepted ISO 4217 code, sorted.
func SupportedCurrencies() []string {
	out := make([]string, 0, len(supported))
	for c := range supported {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

// NonDefaultExponents returns the currencies whose minor-unit exponent is
// not 2 (a copy; callers may not mutate the table).
func NonDefaultExponents() map[string]int {
	out := make(map[string]int, len(minorExponents))
	for k, v := range minorExponents {
		out[k] = v
	}
	return out
}
