package domain

// Additions run after every deduction in the fixed pipeline order (see
// PayComponentPipeline), so reimbursements and arrears are added on top of
// the post-deduction running amount and never become part of the taxable
// base that Tax/PF/Insurance compute against.

// ReimbursementAddition sums every ctx.Reimbursements[i].Amount into one
// Money total (in ctx.Gross.Currency) and adds it to the running amount.
type ReimbursementAddition struct{}

func (ReimbursementAddition) Apply(amount Money, ctx PayComponentContext) (Money, PayslipLineItem, error) {
	total := ZeroMoney(ctx.Gross.Currency)
	for _, r := range ctx.Reimbursements {
		var err error
		total, err = total.Add(r.Amount)
		if err != nil {
			return Money{}, PayslipLineItem{}, err
		}
	}
	newAmount, err := amount.Add(total)
	if err != nil {
		return Money{}, PayslipLineItem{}, err
	}
	// Deliberate choice: emit the "Reimbursement" line item even when
	// ctx.Reimbursements is empty (total == 0). A payslip's line item shape
	// should be consistent run-to-run — always 5 rows in the same fixed
	// order (Tax, Provident Fund, Insurance, Reimbursement, Arrears
	// Adjustment) — rather than varying based on whether an employee
	// happened to have activity in a given period. Track 2d (PayslipSegment
	// assembly) can rely on this: it never needs to conditionally omit a
	// zero-value addition line item.
	return newAmount, PayslipLineItem{Label: "Reimbursement", Amount: total, Kind: Earning}, nil
}

// ArrearsAdjustmentAddition sums every ctx.ArrearsAdjustments[i].Amount into
// one Money total (in ctx.Gross.Currency) and adds it to the running amount.
//
// IMPORTANT: this component is pure — it only reads ctx.ArrearsAdjustments to
// compute a total. Marking the consumed ArrearsAdjustments as
// domain.ArrearsApplied (with AppliedInRunID set) is a repository side effect
// this component cannot perform, since domain/ has zero external imports and
// no repository access. That responsibility belongs entirely to the
// PayrollProcessor (track 2d), applied after a successful pipeline run —
// never here.
type ArrearsAdjustmentAddition struct{}

func (ArrearsAdjustmentAddition) Apply(amount Money, ctx PayComponentContext) (Money, PayslipLineItem, error) {
	total := ZeroMoney(ctx.Gross.Currency)
	for _, a := range ctx.ArrearsAdjustments {
		var err error
		total, err = total.Add(a.Amount)
		if err != nil {
			return Money{}, PayslipLineItem{}, err
		}
	}
	newAmount, err := amount.Add(total)
	if err != nil {
		return Money{}, PayslipLineItem{}, err
	}
	// Same always-emit choice as ReimbursementAddition, for the same reason:
	// a consistent, always-present payslip line item shape.
	return newAmount, PayslipLineItem{Label: "Arrears Adjustment", Amount: total, Kind: Earning}, nil
}
