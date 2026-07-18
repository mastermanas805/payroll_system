package domain

// Reimbursement is consumed as already-approved; this system does not own an
// approval workflow.
type Reimbursement struct {
	ID         string
	EmployeeID string
	Amount     Money
	Category   string
	Period     PayPeriod
}
