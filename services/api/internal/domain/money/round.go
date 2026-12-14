package money

import (
	"errors"
	"math/big"
)

// ErrDivideByZero is returned when a division has a zero denominator.
var ErrDivideByZero = errors.New("money: division by zero")

// DivRound returns a/b rounded half away from zero. It never overflows.
func DivRound(a, b int64) (int64, error) {
	if b == 0 {
		return 0, ErrDivideByZero
	}
	q, r := a/b, a%b
	if r == 0 {
		return q, nil
	}
	absR, absB := abs64(r), abs64(b)
	// 2|r| >= |b|  <=>  |r| >= |b| - |r|  (written to avoid overflow)
	if absR >= absB-absR {
		if (a < 0) != (b < 0) {
			q--
		} else {
			q++
		}
	}
	return q, nil
}

// bigDivRound returns num/den rounded half away from zero (den != 0).
func bigDivRound(num, den *big.Int) *big.Int {
	n, d := new(big.Int).Set(num), new(big.Int).Set(den)
	if d.Sign() < 0 {
		n.Neg(n)
		d.Neg(d)
	}
	neg := n.Sign() < 0
	if neg {
		n.Neg(n)
	}
	q, r := new(big.Int).QuoRem(n, d, new(big.Int))
	if new(big.Int).Lsh(r, 1).Cmp(d) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if neg {
		q.Neg(q)
	}
	return q
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func pow10(n int) *big.Int {
	return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil)
}

// toInt64 converts a big.Int, reporting whether it fits in MaxAbsAmountMinor.
func toAmount(v *big.Int) (int64, error) {
	if !v.IsInt64() || abs64(v.Int64()) > MaxAbsAmountMinor {
		return 0, ErrAmountOutOfRange
	}
	return v.Int64(), nil
}

// ErrAmountOutOfRange is returned when a result exceeds MaxAbsAmountMinor.
var ErrAmountOutOfRange = errors.New("money: amount out of range")

// CheckAmount validates a stored amount against MaxAbsAmountMinor.
func CheckAmount(v int64) error {
	if v > MaxAbsAmountMinor || v < -MaxAbsAmountMinor {
		return ErrAmountOutOfRange
	}
	return nil
}
