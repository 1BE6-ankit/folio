package money

import (
	"math/big"
	"sort"
)

// Apportion rounds the exact rationals nums[i]/den to integers whose sum equals
// round_half_away(Σnums/den) — the largest-remainder (Hamilton) method:
// every part is first floored, then the remaining units go to the parts with the
// largest fractional remainders (ties: lowest index first). Each part differs
// from its exact value by less than 1 minor unit.
func Apportion(nums []*big.Int, den *big.Int) ([]int64, error) {
	if den.Sign() == 0 {
		return nil, ErrDivideByZero
	}
	d := new(big.Int).Set(den)
	sign := int64(1)
	if d.Sign() < 0 {
		d.Neg(d)
		sign = -1
	}
	n := len(nums)
	floors := make([]*big.Int, n)
	rems := make([]*big.Int, n)
	sumNum := new(big.Int)
	sumFloor := new(big.Int)
	for i, x := range nums {
		v := new(big.Int).Mul(x, big.NewInt(sign))
		sumNum.Add(sumNum, v)
		// Euclidean division with d > 0 is floor division; remainder in [0, d).
		q, r := new(big.Int).DivMod(v, d, new(big.Int))
		floors[i], rems[i] = q, r
		sumFloor.Add(sumFloor, q)
	}
	target := bigDivRound(sumNum, d)
	extra := new(big.Int).Sub(target, sumFloor) // provably within [0, n]
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return rems[order[a]].Cmp(rems[order[b]]) > 0 })
	k := int(extra.Int64())
	for j := 0; j < k && j < n; j++ {
		floors[order[j]].Add(floors[order[j]], big.NewInt(1))
	}
	out := make([]int64, n)
	for i, f := range floors {
		v, err := toAmount(f)
		if err != nil {
			return nil, err
		}
		out[i] = v
	}
	return out, nil
}

// AllocateProportional splits total across weights proportionally (largest
// remainder); the result always sums to exactly total. Σweights must be non-zero.
func AllocateProportional(total int64, weights []int64) ([]int64, error) {
	sum := new(big.Int)
	nums := make([]*big.Int, len(weights))
	for i, w := range weights {
		sum.Add(sum, big.NewInt(w))
		nums[i] = new(big.Int).Mul(big.NewInt(total), big.NewInt(w))
	}
	if sum.Sign() == 0 {
		return nil, ErrDivideByZero
	}
	return Apportion(nums, sum)
}
