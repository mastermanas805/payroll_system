package domain

import "math"

// HourlyContractorStrategy computes gross pay for HourlyContractor employees.
// Compensation.BaseAmount.AmountMinor is the per-hour rate in minor units
// (not a period amount), so gross is simply hours * rate — there is
// deliberately no day-proration here, since sctx.Timesheet.TotalHours already
// reflects actual time worked in the period; prorating by days on top of
// actual hours would double-count partial attendance.
//
// If sctx.Timesheet is nil (no hours submitted for the period), this is
// treated as zero hours worked, producing zero gross pay and no error —
// a contractor who hasn't logged hours simply isn't owed anything yet,
// rather than the run failing.
//
// Known, accepted limitation: Timesheet carries one TotalHours for the whole
// PayPeriod, not split per EmploymentRecord segment. In the rare case an
// hourly contractor has multiple segments within one period (e.g. a
// mid-period jurisdiction or compensation change), this strategy attributes
// the full TotalHours to whichever segment is being computed — it does not
// attempt to split hours proportionally across segments. Callers that need
// exact per-segment hour splitting for hourly contractors would need a
// richer Timesheet model (e.g. hours logged per EmploymentRecord); that's
// out of scope here.
type HourlyContractorStrategy struct{}

// ComputeGross implements SalaryStrategy. It rejects any record whose
// EmpType/Basis don't match this strategy with ErrInvalidCompensation — a
// cheap guard against being wired to the wrong EmployeeType by mistake.
func (s HourlyContractorStrategy) ComputeGross(record EmploymentRecord, segment DateRange, sctx SalaryContext) (GrossPay, error) {
	if record.EmpType != HourlyContractor {
		return GrossPay{}, ErrInvalidCompensation
	}
	if record.Comp.Basis != HourlyRate {
		return GrossPay{}, ErrInvalidCompensation
	}

	hours := 0.0
	if sctx.Timesheet != nil {
		hours = sctx.Timesheet.TotalHours
	}

	baseMinor := int64(math.Round(float64(record.Comp.BaseAmount.AmountMinor) * hours))
	proratedBase := Money{AmountMinor: baseMinor, Currency: record.Comp.BaseAmount.Currency}
	gross := proratedBase.ConvertUsing(sctx.Rate.RateMicros, sctx.Jurisdiction.PayoutCurrency)

	return GrossPay{Amount: gross}, nil
}
