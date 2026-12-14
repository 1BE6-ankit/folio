package money

import (
	"errors"
	"math/big"
)

// ErrInvalidRate is returned for non-positive exchange rates or a non-1 rate
// between identical currencies.
var ErrInvalidRate = errors.New("money: invalid exchange rate")

// fxFactor returns num/den such that base_minor = amount_minor * num / den,
// accounting for the rate's 8-decimal scale and differing minor-unit exponents
// (e.g. JPY has 0, EUR has 2, KWD has 3).
func fxFactor(from, base string, rate Rate) (num, den *big.Int, err error) {
	if rate <= 0 {
		return nil, nil, ErrInvalidRate
	}
	if from == base && rate != RateOne {
		return nil, nil, ErrInvalidRate
	}
	fe, err := MinorExponent(from)
	if err != nil {
		return nil, nil, err
	}
	be, err := MinorExponent(base)
	if err != nil {
		return nil, nil, err
	}
	num = big.NewInt(int64(rate))
	den = pow10(RateScale)
	if d := be - fe; d > 0 {
		num.Mul(num, pow10(d))
	} else if d < 0 {
		den.Mul(den, pow10(-d))
	}
	return num, den, nil
}

// ConvertToBase converts amountMinor (in `from`) into `base` minor units:
// round_half_away(amount * rate), adjusted for minor-unit exponents.
func ConvertToBase(amountMinor int64, from, base string, rate Rate) (int64, error) {
	num, den, err := fxFactor(from, base, rate)
	if err != nil {
		return 0, err
	}
	v := bigDivRound(new(big.Int).Mul(big.NewInt(amountMinor), num), den)
	return toAmount(v)
}

// ConvertAllToBase converts each amount and apportions round(Σ amounts * rate)
// across them, so the converted parts always sum exactly to the converted total.
func ConvertAllToBase(amounts []int64, from, base string, rate Rate) (total int64, parts []int64, err error) {
	num, den, err := fxFactor(from, base, rate)
	if err != nil {
		return 0, nil, err
	}
	nums := make([]*big.Int, len(amounts))
	for i, a := range amounts {
		nums[i] = new(big.Int).Mul(big.NewInt(a), num)
	}
	parts, err = Apportion(nums, den)
	if err != nil {
		return 0, nil, err
	}
	for _, p := range parts {
		total += p
	}
	return total, parts, CheckAmount(total)
}
