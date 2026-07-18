package domain

import "math"

// Currency is an ISO 4217 currency code, e.g. "USD", "INR".
type Currency string

// Money is an integer-minor-unit amount in a given Currency (e.g. cents for USD,
// paise for INR). No float ever represents a monetary balance; float64 is used
// only as a transient intermediate for proration/conversion ratios, rounded
// exactly once via math.Round at the point a new Money is constructed.
type Money struct {
	AmountMinor int64
	Currency    Currency
}

// ZeroMoney returns a zero-value Money in the given currency.
func ZeroMoney(currency Currency) Money {
	return Money{AmountMinor: 0, Currency: currency}
}

// Add returns m+other. Both must share a currency.
func (m Money) Add(other Money) (Money, error) {
	if m.Currency != other.Currency {
		return Money{}, ErrCurrencyMismatch
	}
	return Money{AmountMinor: m.AmountMinor + other.AmountMinor, Currency: m.Currency}, nil
}

// Sub returns m-other. Both must share a currency.
func (m Money) Sub(other Money) (Money, error) {
	if m.Currency != other.Currency {
		return Money{}, ErrCurrencyMismatch
	}
	return Money{AmountMinor: m.AmountMinor - other.AmountMinor, Currency: m.Currency}, nil
}

// IsNegative reports whether the amount is below zero.
func (m Money) IsNegative() bool {
	return m.AmountMinor < 0
}

// ApplyBps returns the Money value of m*bps/10000 (1 bps = 0.01%), using pure
// integer division (truncating toward zero) so no float enters the deduction
// path at all.
func (m Money) ApplyBps(bps int64) Money {
	return Money{AmountMinor: m.AmountMinor * bps / 10000, Currency: m.Currency}
}

// MulFraction returns the Money value of m*numerator/denominator (e.g. for
// mid-period proration: daysInSegment/daysInPeriod). This is the one place a
// float64 intermediate is used, rounded exactly once via math.Round back into
// an integer minor-unit amount.
func (m Money) MulFraction(numerator, denominator int64) Money {
	if denominator == 0 {
		return Money{AmountMinor: 0, Currency: m.Currency}
	}
	ratio := float64(numerator) / float64(denominator)
	minor := int64(math.Round(float64(m.AmountMinor) * ratio))
	return Money{AmountMinor: minor, Currency: m.Currency}
}

// ConvertUsing converts m into toCurrency using rate (fromCurrency -> toCurrency),
// rounding exactly once via math.Round into the resulting integer minor units.
func (m Money) ConvertUsing(rateMicros int64, toCurrency Currency) Money {
	minor := int64(math.Round(float64(m.AmountMinor) * float64(rateMicros) / 1_000_000.0))
	return Money{AmountMinor: minor, Currency: toCurrency}
}
