package money

import (
	"fmt"
	"math/big"

	"github.com/jackc/pgx/v5/pgtype"
)

// The fixed-point types implement pgx's NumericScanner / NumericValuer so sqlc
// can map NUMERIC columns to them directly (see sqlc.yaml column overrides).

func (r *Rate) ScanNumeric(n pgtype.Numeric) error    { return scanFixed(n, RateScale, (*int64)(r)) }
func (d *Divisor) ScanNumeric(n pgtype.Numeric) error { return scanFixed(n, DivisorScale, (*int64)(d)) }
func (q *Quantity) ScanNumeric(n pgtype.Numeric) error {
	return scanFixed(n, QuantityScale, (*int64)(q))
}

func (r Rate) NumericValue() (pgtype.Numeric, error) { return fixedNumeric(int64(r), RateScale), nil }
func (d Divisor) NumericValue() (pgtype.Numeric, error) {
	return fixedNumeric(int64(d), DivisorScale), nil
}
func (q Quantity) NumericValue() (pgtype.Numeric, error) {
	return fixedNumeric(int64(q), QuantityScale), nil
}

func fixedNumeric(v int64, scale int) pgtype.Numeric {
	return pgtype.Numeric{Int: big.NewInt(v), Exp: int32(-scale), Valid: true}
}

func scanFixed(n pgtype.Numeric, scale int, dst *int64) error {
	if !n.Valid {
		return fmt.Errorf("%w: NULL numeric scanned into non-nullable fixed type", ErrInvalidDecimal)
	}
	if n.NaN || n.InfinityModifier != pgtype.Finite {
		return fmt.Errorf("%w: non-finite numeric", ErrInvalidDecimal)
	}
	v := new(big.Int).Set(n.Int)
	shift := int(n.Exp) + scale
	if shift >= 0 {
		v.Mul(v, pow10(shift))
	} else {
		q, r := new(big.Int).QuoRem(v, pow10(-shift), new(big.Int))
		if r.Sign() != 0 {
			return fmt.Errorf("%w: numeric has more than %d decimal places", ErrInvalidDecimal, scale)
		}
		v = q
	}
	if !v.IsInt64() {
		return fmt.Errorf("%w: numeric out of range", ErrInvalidDecimal)
	}
	*dst = v.Int64()
	return nil
}
