package domain

// FullTimeSalariedStrategy computes gross pay for FullTimeSalaried employees.
// Compensation.BaseAmount is interpreted as an ANNUAL salary in the
// compensation's base currency. Gross for a segment is prorated by
// segment.Days() / (12 * periodDays):
//
//   - A full-period segment (segment.Days() == periodDays, i.e. the employee
//     was active for the entire pay period) reduces to
//     annualSalary * periodDays / (12*periodDays) == annualSalary/12 —
//     exactly one month's pay.
//   - A partial segment (mid-month joiner/leaver, or a mid-period
//     compensation/jurisdiction change that closes one EmploymentRecord and
//     opens another) prorates the same monthly amount down by the fraction
//     of the period actually worked under this record.
//
// One formula covers both the golden path and the mid-month joiner/leaver
// Follow-up; the caller (PayrollProcessor) doesn't need special-case logic
// for either.
type FullTimeSalariedStrategy struct{}

// ComputeGross implements SalaryStrategy. It rejects any record whose
// EmpType/Basis don't match this strategy with ErrInvalidCompensation — a
// cheap guard against being wired to the wrong EmployeeType by mistake.
func (s FullTimeSalariedStrategy) ComputeGross(record EmploymentRecord, segment DateRange, sctx SalaryContext) (GrossPay, error) {
	if record.EmpType != FullTimeSalaried {
		return GrossPay{}, ErrInvalidCompensation
	}
	if record.Comp.Basis != AnnualSalary {
		return GrossPay{}, ErrInvalidCompensation
	}

	periodDays := DateRange{Start: sctx.Period.Start, End: sctx.Period.End}.Days()
	proratedBase := record.Comp.BaseAmount.MulFraction(segment.Days(), 12*periodDays)
	gross := proratedBase.ConvertUsing(sctx.Rate.RateMicros, sctx.Jurisdiction.PayoutCurrency)

	return GrossPay{Amount: gross}, nil
}
