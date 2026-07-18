package domain

import "time"

// ExchangeRate is versioned and looked up per run, then snapshotted onto the
// PayslipSegment rather than re-resolved on read — a later rate correction
// never changes a historical payslip. RateMicros = rate * 1,000,000 so
// conversion stays integer math until the single rounding point in
// Money.ConvertUsing.
type ExchangeRate struct {
	ID            string
	FromCurrency  Currency
	ToCurrency    Currency
	RateMicros    int64
	EffectiveDate time.Time
}
