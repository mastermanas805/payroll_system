package domain

// InternStrategy computes gross pay for Intern employees. Unlike
// FullTimeSalaried, Compensation.BaseAmount here is already a per-period
// STIPEND (not annual), so gross for a segment is prorated by
// segment.Days() / periodDays:
//
//   - A full-period segment yields the full stipend.
//   - A partial segment (mid-month joiner/leaver) yields the stipend scaled
//     down by the fraction of the period actually worked — the same
//     mid-month joiner/leaver Follow-up FullTimeSalariedStrategy handles,
//     just against a per-period base instead of an annual one.
type InternStrategy struct{}

// ComputeGross implements SalaryStrategy. It rejects any record whose
// EmpType/Basis don't match this strategy with ErrInvalidCompensation — a
// cheap guard against being wired to the wrong EmployeeType by mistake.
func (s InternStrategy) ComputeGross(record EmploymentRecord, segment DateRange, sctx SalaryContext) (GrossPay, error) {
	if record.EmpType != Intern {
		return GrossPay{}, ErrInvalidCompensation
	}
	if record.Comp.Basis != Stipend {
		return GrossPay{}, ErrInvalidCompensation
	}

	periodDays := DateRange{Start: sctx.Period.Start, End: sctx.Period.End}.Days()
	proratedBase := record.Comp.BaseAmount.MulFraction(segment.Days(), periodDays)
	gross := proratedBase.ConvertUsing(sctx.Rate.RateMicros, sctx.Jurisdiction.PayoutCurrency)

	return GrossPay{Amount: gross}, nil
}
