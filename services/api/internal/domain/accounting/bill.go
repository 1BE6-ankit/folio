// Package accounting is Folio's minor-unit bill engine (PRD §2.2).
//
// For each line item i:   n_i = g_i - d_i
//
//	e_i = s_i | round(n_i / k_i) | n_i
//
// For the bill:           D_B = d_B + Σ d_i,  G_B = Σ g_i,  N_B = G_B - D_B
//
//	E_B = s_B | round(N_B / k_B) | Σ e_i - d_B
//
// Bill-level adjustments (the cart coupon d_B and a bill-level split k_B / s_B) are
// apportioned back onto the items with the largest-remainder method, so every
// stored item carries its exact share of the final spend:
//
//	Σ item.Effective     == bill.Effective      (bill currency)
//	Σ item.EffectiveBase == bill.EffectiveBase  (workspace base currency)
//
// That invariant makes per-category ledger rollups add up to Total Spend to the
// cent. With no bill-level adjustments, item.Effective == e_i exactly; base
// amounts equal round(e_i * r) up to the sub-cent residual needed for the sums.
package accounting

import (
	"errors"
	"fmt"
	"math/big"

	"github.com/folio/folio/services/api/internal/domain/money"
)

// MaxItemsPerBill bounds a single bill (long receipts span a few hundred lines).
const MaxItemsPerBill = 2000

// Validation errors. Wrapped errors carry the offending item index.
var (
	ErrNegativeDiscount    = errors.New("accounting: discount must be >= 0")
	ErrDiscountExceedsBase = errors.New("accounting: discount exceeds the amount it applies to")
	ErrInvalidDivisor      = errors.New("accounting: split divisor must be >= 1")
	ErrSplitAndShare       = errors.New("accounting: split divisor and explicit share are mutually exclusive")
	ErrShareOutOfRange     = errors.New("accounting: my share must lie between 0 and the net amount")
	ErrMixedSplitLevels    = errors.New("accounting: bill-level split cannot be combined with per-item splits")
	ErrTooManyItems        = errors.New("accounting: too many items")
)

// ItemInput is one line item as entered (bill currency, minor units).
type ItemInput struct {
	GrossMinor    int64          // g_i, signed (refunds / Pfand returns are negative)
	DiscountMinor int64          // d_i >= 0
	SplitDivisor  *money.Divisor // k_i >= 1
	MyShareMinor  *int64         // s_i, explicit share
}

// BillInput is a bill as entered. GrossMinor is used only when Items is empty.
type BillInput struct {
	CurrencyCode      string
	BaseCurrency      string
	ExchangeRate      money.Rate
	GrossMinor        int64
	BillDiscountMinor int64
	SplitDivisor      *money.Divisor
	MyShareMinor      *int64
	Items             []ItemInput
}

// ItemTotals are the derived amounts persisted on bill_items.
type ItemTotals struct {
	NetMinor           int64 // n_i
	ShareMinor         int64 // e_i (before bill-level adjustments)
	EffectiveMinor     int64 // e_i after apportioned bill-level adjustments
	EffectiveBaseMinor int64 // EffectiveMinor in base currency
}

// BillTotals are the derived amounts persisted on bills.
type BillTotals struct {
	GrossMinor         int64 // G_B
	TotalDiscountMinor int64 // D_B
	NetMinor           int64 // N_B
	EffectiveMinor     int64 // E_B
	EffectiveBaseMinor int64 // E_B in base currency
	Items              []ItemTotals
}

// HasPerItemSplit reports whether any item carries its own split or share.
func (b BillInput) HasPerItemSplit() bool {
	for _, it := range b.Items {
		if it.SplitDivisor != nil || it.MyShareMinor != nil {
			return true
		}
	}
	return false
}

func (b BillInput) hasBillSplit() bool { return b.SplitDivisor != nil || b.MyShareMinor != nil }

// Compute validates the input and derives all persisted totals.
func Compute(in BillInput) (BillTotals, error) {
	if err := money.ValidateCurrency(in.CurrencyCode); err != nil {
		return BillTotals{}, err
	}
	if err := money.ValidateCurrency(in.BaseCurrency); err != nil {
		return BillTotals{}, err
	}
	if len(in.Items) > MaxItemsPerBill {
		return BillTotals{}, fmt.Errorf("%w: %d > %d", ErrTooManyItems, len(in.Items), MaxItemsPerBill)
	}
	if in.BillDiscountMinor < 0 {
		return BillTotals{}, fmt.Errorf("bill: %w", ErrNegativeDiscount)
	}
	if err := checkSplit(in.SplitDivisor, in.MyShareMinor); err != nil {
		return BillTotals{}, fmt.Errorf("bill: %w", err)
	}
	if in.hasBillSplit() && in.HasPerItemSplit() {
		return BillTotals{}, ErrMixedSplitLevels
	}
	for _, v := range []int64{in.GrossMinor, in.BillDiscountMinor} {
		if err := money.CheckAmount(v); err != nil {
			return BillTotals{}, err
		}
	}
	if len(in.Items) == 0 {
		return computeUnitemized(in)
	}
	return computeItemized(in)
}

func computeUnitemized(in BillInput) (BillTotals, error) {
	if in.BillDiscountMinor > max(in.GrossMinor, 0) {
		return BillTotals{}, fmt.Errorf("bill: %w", ErrDiscountExceedsBase)
	}
	net := in.GrossMinor - in.BillDiscountMinor
	eff, err := applySplit(net, in.SplitDivisor, in.MyShareMinor)
	if err != nil {
		return BillTotals{}, fmt.Errorf("bill: %w", err)
	}
	base, err := money.ConvertToBase(eff, in.CurrencyCode, in.BaseCurrency, in.ExchangeRate)
	if err != nil {
		return BillTotals{}, err
	}
	return BillTotals{
		GrossMinor:         in.GrossMinor,
		TotalDiscountMinor: in.BillDiscountMinor,
		NetMinor:           net,
		EffectiveMinor:     eff,
		EffectiveBaseMinor: base,
	}, nil
}

// ItemError attributes a validation error to one bill line (0-based), so
// clients can highlight the offending row.
type ItemError struct {
	Index int
	Err   error
}

func (e *ItemError) Error() string { return fmt.Sprintf("item %d: %v", e.Index, e.Err) }
func (e *ItemError) Unwrap() error { return e.Err }

func computeItemized(in BillInput) (BillTotals, error) {
	n := len(in.Items)
	items := make([]ItemTotals, n)
	var gross, itemDiscounts, sumShares, positiveNet int64
	for i, it := range in.Items {
		if err := validateItem(it); err != nil {
			return BillTotals{}, &ItemError{Index: i, Err: err}
		}
		net := it.GrossMinor - it.DiscountMinor
		share, err := applySplit(net, it.SplitDivisor, it.MyShareMinor)
		if err != nil {
			return BillTotals{}, &ItemError{Index: i, Err: err}
		}
		items[i] = ItemTotals{NetMinor: net, ShareMinor: share}
		gross += it.GrossMinor
		itemDiscounts += it.DiscountMinor
		sumShares += share
		if net > 0 {
			positiveNet += net
		}
	}
	dB := in.BillDiscountMinor
	if dB > positiveNet {
		return BillTotals{}, fmt.Errorf("bill: %w", ErrDiscountExceedsBase)
	}
	totals := BillTotals{
		GrossMinor:         gross,
		TotalDiscountMinor: dB + itemDiscounts,
		NetMinor:           gross - dB - itemDiscounts,
		Items:              items,
	}
	for _, v := range []int64{totals.GrossMinor, totals.TotalDiscountMinor, totals.NetMinor} {
		if err := money.CheckAmount(v); err != nil {
			return BillTotals{}, err
		}
	}

	if in.hasBillSplit() {
		// No per-item splits here, so e_i == n_i. Spread the coupon over the
		// purchased (positive) lines, then scale every line to E_B.
		netAfterCoupon, err := spreadDiscount(items, dB, func(t ItemTotals) int64 { return t.NetMinor })
		if err != nil {
			return BillTotals{}, err
		}
		eff, err := applySplit(totals.NetMinor, in.SplitDivisor, in.MyShareMinor)
		if err != nil {
			return BillTotals{}, fmt.Errorf("bill: %w", err)
		}
		totals.EffectiveMinor = eff
		scaled := make([]int64, n)
		if totals.NetMinor != 0 {
			if scaled, err = money.AllocateProportional(eff, netAfterCoupon); err != nil {
				return BillTotals{}, err
			}
		} // N_B == 0 forces E_B == 0 (share range check), so every line is 0.
		for i := range items {
			items[i].EffectiveMinor = scaled[i]
		}
	} else {
		// E_B = Σ e_i - d_B. The coupon is borne by the lines the user actually
		// pays for (positive shares); fall back to positive net lines when every
		// line is fully someone else's.
		weightOf := func(t ItemTotals) int64 { return t.ShareMinor }
		if !anyPositive(items, weightOf) {
			weightOf = func(t ItemTotals) int64 { return t.NetMinor }
		}
		eff, err := spreadDiscountFrom(items, dB, weightOf, func(t ItemTotals) int64 { return t.ShareMinor })
		if err != nil {
			return BillTotals{}, err
		}
		for i := range items {
			items[i].EffectiveMinor = eff[i]
		}
		totals.EffectiveMinor = sumShares - dB
	}

	effs := make([]int64, n)
	for i, it := range items {
		effs[i] = it.EffectiveMinor
	}
	baseTotal, baseParts, err := money.ConvertAllToBase(effs, in.CurrencyCode, in.BaseCurrency, in.ExchangeRate)
	if err != nil {
		return BillTotals{}, err
	}
	totals.EffectiveBaseMinor = baseTotal
	for i := range items {
		items[i].EffectiveBaseMinor = baseParts[i]
	}
	return totals, money.CheckAmount(totals.EffectiveMinor)
}

func validateItem(it ItemInput) error {
	if err := money.CheckAmount(it.GrossMinor); err != nil {
		return err
	}
	if it.DiscountMinor < 0 {
		return ErrNegativeDiscount
	}
	if it.DiscountMinor > max(it.GrossMinor, 0) {
		return ErrDiscountExceedsBase
	}
	return checkSplit(it.SplitDivisor, it.MyShareMinor)
}

func checkSplit(k *money.Divisor, s *int64) error {
	if k != nil && s != nil {
		return ErrSplitAndShare
	}
	if k != nil && *k < money.DivisorOne {
		return ErrInvalidDivisor
	}
	return nil
}

// applySplit returns s | round(net / k) | net, validating that s lies between 0
// and net (inclusive, same sign).
func applySplit(net int64, k *money.Divisor, s *int64) (int64, error) {
	switch {
	case s != nil:
		lo, hi := min(0, net), max(0, net)
		if *s < lo || *s > hi {
			return 0, ErrShareOutOfRange
		}
		return *s, nil
	case k != nil:
		// k has 2 decimals: net / (k/100) = net*100 / k (exact rational, one rounding).
		v := new(big.Int).Mul(big.NewInt(net), big.NewInt(int64(money.DivisorOne)))
		q := new(big.Rat).SetFrac(v, big.NewInt(int64(*k)))
		return roundRat(q), nil
	default:
		return net, nil
	}
}

// roundRat rounds half away from zero (same rule as money.DivRound).
func roundRat(r *big.Rat) int64 {
	num, den := r.Num(), r.Denom()
	q, rem := new(big.Int).QuoRem(new(big.Int).Abs(num), den, new(big.Int))
	if new(big.Int).Lsh(rem, 1).Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if num.Sign() < 0 {
		q.Neg(q)
	}
	return q.Int64()
}

func anyPositive(items []ItemTotals, f func(ItemTotals) int64) bool {
	for _, it := range items {
		if f(it) > 0 {
			return true
		}
	}
	return false
}

// spreadDiscount subtracts discount from value(item) proportionally to the
// positive values and returns the adjusted per-item values.
func spreadDiscount(items []ItemTotals, discount int64, value func(ItemTotals) int64) ([]int64, error) {
	return spreadDiscountFrom(items, discount, value, value)
}

// spreadDiscountFrom apportions discount over items weighted by the positive
// part of weight(item) and subtracts each portion from value(item).
func spreadDiscountFrom(items []ItemTotals, discount int64, weight, value func(ItemTotals) int64) ([]int64, error) {
	out := make([]int64, len(items))
	for i, it := range items {
		out[i] = value(it)
	}
	if discount == 0 {
		return out, nil
	}
	weights := make([]int64, len(items))
	for i, it := range items {
		weights[i] = max(weight(it), 0)
	}
	portions, err := money.AllocateProportional(discount, weights)
	if err != nil {
		return nil, fmt.Errorf("bill: %w", ErrDiscountExceedsBase)
	}
	for i := range out {
		out[i] -= portions[i]
	}
	return out, nil
}
