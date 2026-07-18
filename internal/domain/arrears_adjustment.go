package domain

type ArrearsStatus string

const (
	ArrearsPending ArrearsStatus = "PENDING"
	ArrearsApplied ArrearsStatus = "APPLIED"
)

// ArrearsAdjustment captures a retroactive salary correction without ever
// touching the closed EmploymentRecord or the historical Payslip it
// originated from; it gets paid out as an addition in the next open run.
type ArrearsAdjustment struct {
	ID                string
	EmployeeID        string
	CorrectedRecordID string
	OriginPeriod      PayPeriod
	Amount            Money
	Reason            string
	Status            ArrearsStatus
	AppliedInRunID    *string
}
