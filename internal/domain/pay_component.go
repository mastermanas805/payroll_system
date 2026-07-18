package domain

// PayComponentContext carries everything a PayComponent needs to compute its
// line item without reaching back out to a repository mid-pipeline. Gross is
// the segment's fixed gross pay — deduction components (tax/PF/insurance)
// compute their rate against Gross, not against the running `amount` passed
// into Apply, since deductions are always computed against gross alone and
// must never compound on each other.
type PayComponentContext struct {
	EmployeeID         string
	Period             PayPeriod
	Jurisdiction       Jurisdiction
	Gross              Money
	Reimbursements     []Reimbursement
	ArrearsAdjustments []ArrearsAdjustment
}

// PayComponent is one step of the deduction/addition pipeline (Decorator-style):
// it takes the running amount and returns the new running amount plus the
// PayslipLineItem describing what it did.
type PayComponent interface {
	Apply(amount Money, ctx PayComponentContext) (Money, PayslipLineItem, error)
}

// PayComponentPipeline runs an ordered, fixed sequence of PayComponents:
// deductions first (against ctx.Gross), then additions — so reimbursements
// and arrears never become part of the taxable base.
type PayComponentPipeline struct {
	Components []PayComponent
}

// Run threads ctx.Gross through every component in order, returning the final
// net amount and the ordered list of line items for the PayslipSegment.
func (p PayComponentPipeline) Run(ctx PayComponentContext) (Money, []PayslipLineItem, error) {
	amount := ctx.Gross
	items := make([]PayslipLineItem, 0, len(p.Components))
	for _, c := range p.Components {
		newAmount, item, err := c.Apply(amount, ctx)
		if err != nil {
			return Money{}, nil, err
		}
		amount = newAmount
		items = append(items, item)
	}
	return amount, items, nil
}
