package domain

import "time"

// DateRange is a half-open [Start, End) window, e.g. a segment within a
// PayPeriod.
type DateRange struct {
	Start time.Time
	End   time.Time
}

// Days returns the whole number of days in [Start, End).
func (d DateRange) Days() int64 {
	return int64(d.End.Sub(d.Start).Hours() / 24)
}

// Intersect returns the overlap of d and other. ok is false if they don't
// overlap at all.
func (d DateRange) Intersect(other DateRange) (result DateRange, ok bool) {
	start := d.Start
	if other.Start.After(start) {
		start = other.Start
	}
	end := d.End
	if other.End.Before(end) {
		end = other.End
	}
	if !start.Before(end) {
		return DateRange{}, false
	}
	return DateRange{Start: start, End: end}, true
}

// GrossPay is the result of a SalaryStrategy computation for one segment,
// already converted into the segment's Jurisdiction payout currency.
type GrossPay struct {
	Amount Money
}

// SalaryContext carries the data a SalaryStrategy needs but cannot fetch
// itself, since domain/ has zero external imports and can't reach a
// repository: the full PayPeriod (segment alone doesn't tell a strategy how
// many days are in the whole period, needed as the proration denominator),
// the resolved Jurisdiction (for payout currency), the ExchangeRate already
// snapshotted by the caller (PayrollProcessor, via ExchangeRateRepository,
// looked up as-of the segment), and — only for HourlyContractorStrategy — the
// employee's Timesheet for the period. Timesheet is nil when irrelevant to
// the strategy (FullTimeSalaried, Intern).
type SalaryContext struct {
	Period       PayPeriod
	Jurisdiction Jurisdiction
	Rate         ExchangeRate
	Timesheet    *Timesheet
}

// SalaryStrategy computes gross pay for one EmploymentRecord over one segment
// of a pay period (Strategy pattern, one implementation per EmployeeType).
// Implementations convert Compensation's base currency into the segment's
// Jurisdiction payout currency via sctx.Rate.
type SalaryStrategy interface {
	ComputeGross(record EmploymentRecord, segment DateRange, sctx SalaryContext) (GrossPay, error)
}
