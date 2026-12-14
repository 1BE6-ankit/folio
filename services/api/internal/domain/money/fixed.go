package money

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

// Scales of the fixed-point types (decimal places), matching the SQL columns.
const (
	RateScale     = 8 // bills.exchange_rate     NUMERIC(18,8)
	DivisorScale  = 2 // *.split_divisor         NUMERIC(6,2)
	QuantityScale = 3 // bill_items.quantity     NUMERIC(10,3)
)

// ErrInvalidDecimal is returned for malformed or over-precise decimal input.
var ErrInvalidDecimal = errors.New("money: invalid decimal")

// Rate is an FX rate with 8 decimal places: 1 unit of the bill currency equals
// Rate units of the workspace base currency. Rate(100000000) == 1.0.
type Rate int64

// Divisor is a split divisor with 2 decimal places. Divisor(200) == 2.00 (50/50).
type Divisor int64

// Quantity is an item quantity with 3 decimal places. Quantity(1500) == 1.500.
type Quantity int64

// Common constants.
const (
	RateOne     Rate     = 100_000_000
	DivisorOne  Divisor  = 100
	QuantityOne Quantity = 1000
)

// ParseRate parses an exact decimal such as "1.0825".
func ParseRate(s string) (Rate, error) { v, err := parseFixed(s, RateScale, 18); return Rate(v), err }

// ParseDivisor parses an exact decimal such as "2" or "2.5".
func ParseDivisor(s string) (Divisor, error) {
	v, err := parseFixed(s, DivisorScale, 6)
	return Divisor(v), err
}

// ParseQuantity parses an exact decimal such as "0.455".
func ParseQuantity(s string) (Quantity, error) {
	v, err := parseFixed(s, QuantityScale, 10)
	return Quantity(v), err
}

func (r Rate) String() string     { return formatFixed(int64(r), RateScale) }
func (d Divisor) String() string  { return formatFixed(int64(d), DivisorScale) }
func (q Quantity) String() string { return formatFixed(int64(q), QuantityScale) }

// MarshalJSON encodes as a JSON string to preserve exactness across clients.
func (r Rate) MarshalJSON() ([]byte, error)     { return json.Marshal(r.String()) }
func (d Divisor) MarshalJSON() ([]byte, error)  { return json.Marshal(d.String()) }
func (q Quantity) MarshalJSON() ([]byte, error) { return json.Marshal(q.String()) }

// UnmarshalJSON accepts a JSON string or a JSON number literal, parsed exactly.
func (r *Rate) UnmarshalJSON(b []byte) error {
	v, err := unmarshalFixed(b, RateScale, 18)
	*r = Rate(v)
	return err
}

func (d *Divisor) UnmarshalJSON(b []byte) error {
	v, err := unmarshalFixed(b, DivisorScale, 6)
	*d = Divisor(v)
	return err
}

func (q *Quantity) UnmarshalJSON(b []byte) error {
	v, err := unmarshalFixed(b, QuantityScale, 10)
	*q = Quantity(v)
	return err
}

func unmarshalFixed(b []byte, scale, precision int) (int64, error) {
	b = bytes.TrimSpace(b)
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return 0, err
		}
		return parseFixed(s, scale, precision)
	}
	return parseFixed(string(b), scale, precision)
}

// parseFixed parses a plain decimal ("-12.345", "7", ".5") into an int64 scaled by
// 10^scale. More fractional digits than scale, exponents, or more than
// `precision` significant digits (the SQL NUMERIC precision) are rejected.
func parseFixed(s string, scale, precision int) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("%w: empty", ErrInvalidDecimal)
	}
	neg := false
	switch s[0] {
	case '-':
		neg, s = true, s[1:]
	case '+':
		s = s[1:]
	}
	intPart, frac, hasDot := strings.Cut(s, ".")
	if (intPart == "" && frac == "") || (hasDot && frac == "" && intPart == "") {
		return 0, fmt.Errorf("%w: %q", ErrInvalidDecimal, s)
	}
	for _, part := range []string{intPart, frac} {
		for _, c := range part {
			if c < '0' || c > '9' {
				return 0, fmt.Errorf("%w: %q", ErrInvalidDecimal, s)
			}
		}
	}
	frac = strings.TrimRight(frac, "0")
	if len(frac) > scale {
		return 0, fmt.Errorf("%w: more than %d decimal places", ErrInvalidDecimal, scale)
	}
	intPart = strings.TrimLeft(intPart, "0")
	if len(intPart) > precision-scale {
		return 0, fmt.Errorf("%w: too many integer digits", ErrInvalidDecimal)
	}
	digits := intPart + frac + strings.Repeat("0", scale-len(frac))
	if digits == "" {
		return 0, nil
	}
	v, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrInvalidDecimal, err)
	}
	if neg {
		v = -v
	}
	return v, nil
}

// formatFixed renders a scaled int64 with trailing fractional zeros trimmed.
func formatFixed(v int64, scale int) string {
	b := new(big.Int).SetInt64(v)
	neg := b.Sign() < 0
	b.Abs(b)
	s := b.String()
	if len(s) <= scale {
		s = strings.Repeat("0", scale-len(s)+1) + s
	}
	intPart, frac := s[:len(s)-scale], strings.TrimRight(s[len(s)-scale:], "0")
	out := intPart
	if frac != "" {
		out += "." + frac
	}
	if neg && out != "0" {
		out = "-" + out
	}
	return out
}
