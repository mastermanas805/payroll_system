package domain

import "time"

// Timesheet holds the hours an HourlyContractor logged in one PayPeriod —
// consumed only by HourlyContractorStrategy.
type Timesheet struct {
	ID          string
	EmployeeID  string
	Period      PayPeriod
	TotalHours  float64
	SubmittedAt time.Time
}
