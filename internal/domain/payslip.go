package domain

import "time"

type LineItemKind string

const (
	Earning   LineItemKind = "EARNING"
	Deduction LineItemKind = "DEDUCTION"
)

// PayslipLineItem is one row of a payslip segment: a labeled earning or
// deduction amount.
type PayslipLineItem struct {
	Label  string
	Amount Money
	Kind   LineItemKind
}

// PayslipSegment covers one EmploymentRecord's date-range slice of the pay
// period. AppliedRate is copied in as a plain numeric value (rather than a
// reference to the ExchangeRate record) for audit immutability — it must
// never change even if the ExchangeRate row is later corrected.
type PayslipSegment struct {
	EmploymentRecordID string
	DateRange          DateRange
	Gross              Money
	LineItems          []PayslipLineItem
	SegmentNet         Money
	BaseCurrency       Currency
	PayoutCurrency     Currency
	AppliedRate        float64
}

// Payslip covers one employee's one pay period. Multiple segments let one
// payslip cover, e.g., an employee offboarded mid-month and re-onboarded
// under a new EmploymentRecord in the same period.
type Payslip struct {
	EmployeeID  string
	Period      PayPeriod
	Segments    []PayslipSegment
	Net         Money
	GeneratedAt time.Time
}
