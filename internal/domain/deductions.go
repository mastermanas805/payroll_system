package domain

// Deductions always compute their amount against ctx.Gross — the segment's
// fixed gross pay — never against the running `amount` parameter threaded
// through the pipeline. This is deliberate: if TaxDeduction computed its
// amount off the value left over after PFDeduction ran, deductions would
// compound on each other and the effective rate would depend on pipeline
// order. Computing against the fixed ctx.Gross instead means every deduction
// sees the same taxable base, regardless of where it sits in the pipeline.

// TaxDeduction subtracts ctx.Jurisdiction.Tax.Bps of ctx.Gross from the
// running amount.
type TaxDeduction struct{}

func (TaxDeduction) Apply(amount Money, ctx PayComponentContext) (Money, PayslipLineItem, error) {
	deduction := ctx.Gross.ApplyBps(ctx.Jurisdiction.Tax.Bps)
	newAmount, err := amount.Sub(deduction)
	if err != nil {
		return Money{}, PayslipLineItem{}, err
	}
	return newAmount, PayslipLineItem{Label: "Tax", Amount: deduction, Kind: Deduction}, nil
}

// PFDeduction subtracts ctx.Jurisdiction.PF.Bps of ctx.Gross from the running
// amount.
type PFDeduction struct{}

func (PFDeduction) Apply(amount Money, ctx PayComponentContext) (Money, PayslipLineItem, error) {
	deduction := ctx.Gross.ApplyBps(ctx.Jurisdiction.PF.Bps)
	newAmount, err := amount.Sub(deduction)
	if err != nil {
		return Money{}, PayslipLineItem{}, err
	}
	return newAmount, PayslipLineItem{Label: "Provident Fund", Amount: deduction, Kind: Deduction}, nil
}

// InsuranceDeduction subtracts the jurisdiction's flat per-period insurance
// premium from the running amount. Unlike Tax/PF, this is not bps-derived —
// InsuranceRule.Premium is already a Money value. This assumes
// ctx.Jurisdiction.Insurance.Premium.Currency matches ctx.Gross.Currency; if
// it doesn't, amount.Sub returns ErrCurrencyMismatch, which is propagated
// rather than swallowed — a mismatch here is a real jurisdiction data-setup
// bug (insurance premium configured in the wrong currency) that the caller
// needs to see, not something this pipeline component should paper over.
type InsuranceDeduction struct{}

func (InsuranceDeduction) Apply(amount Money, ctx PayComponentContext) (Money, PayslipLineItem, error) {
	deduction := ctx.Jurisdiction.Insurance.Premium
	newAmount, err := amount.Sub(deduction)
	if err != nil {
		return Money{}, PayslipLineItem{}, err
	}
	return newAmount, PayslipLineItem{Label: "Insurance", Amount: deduction, Kind: Deduction}, nil
}
