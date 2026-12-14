// Package money implements Folio's exact minor-unit arithmetic.
//
// Invariants:
//   - Monetary amounts are int64 minor units (1992 == 19.92 EUR). Floats are never
//     used for money.
//   - Non-integer factors (FX rates, split divisors, quantities) are fixed-point
//     decimals backed by int64 at a fixed scale, parsed exactly from strings.
//   - Rounding is "round half away from zero" (kaufmännisches Runden) everywhere,
//     mirrored bit-for-bit by packages/shared on the client.
//   - Intermediate products use math/big, so no step can overflow.
package money

// MaxAbsAmountMinor bounds any single stored amount (±100 billion major units at
// exponent 2). It keeps sums of thousands of items far inside int64.
const MaxAbsAmountMinor int64 = 10_000_000_000_000
