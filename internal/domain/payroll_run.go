package domain

import "time"

// PayPeriod is a single calendar month of payroll.
type PayPeriod struct {
	Month int // 1-12
	Year  int
	Start time.Time
	End   time.Time // exclusive
}

// Key returns a stable string key for map/lookup use, e.g. "2026-07".
func (p PayPeriod) Key() string {
	return p.Start.Format("2006-01")
}

type RunStatus string

const (
	RunPending         RunStatus = "PENDING"
	RunInProgress      RunStatus = "IN_PROGRESS"
	RunCompleted       RunStatus = "COMPLETED"
	RunPartiallyFailed RunStatus = "PARTIALLY_FAILED"
)

type EntryStatus string

const (
	EntryPending EntryStatus = "PENDING"
	EntrySuccess EntryStatus = "SUCCESS"
	EntryFailed  EntryStatus = "FAILED"
)

// PayrollEntry is exactly one entry per employee per run, regardless of how
// many EmploymentRecord segments that employee has in the period.
type PayrollEntry struct {
	EmployeeID    string
	Status        EntryStatus
	Payslip       *Payslip
	FailureReason string
	AttemptCount  int
}

// PayrollRun is a batch entity spanning the whole company for one period,
// across every country/currency; per-employee currency is handled at the
// entry/segment level instead.
type PayrollRun struct {
	ID        string
	Period    PayPeriod
	Status    RunStatus
	Entries   []PayrollEntry
	CreatedAt time.Time
}
