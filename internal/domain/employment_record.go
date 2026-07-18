package domain

import "time"

// EmployeeType selects which SalaryStrategy computes gross pay.
type EmployeeType string

const (
	FullTimeSalaried EmployeeType = "FULL_TIME_SALARIED"
	HourlyContractor EmployeeType = "HOURLY_CONTRACTOR"
	Intern           EmployeeType = "INTERN"
)

// CompensationBasis says how Compensation.BaseAmount is denominated; which one
// applies depends on EmployeeType.
type CompensationBasis string

const (
	AnnualSalary CompensationBasis = "ANNUAL_SALARY"
	HourlyRate   CompensationBasis = "HOURLY_RATE"
	Stipend      CompensationBasis = "STIPEND"
)

// Compensation is a value object: an amount in the company-wide base currency
// (e.g. a USD comp band) plus how that amount should be interpreted.
type Compensation struct {
	BaseAmount Money
	Basis      CompensationBasis
}

// EmploymentRecord is one segment of an employee's append-only employment
// timeline. Any change to type, compensation, or jurisdiction closes the
// current record (sets EndDate) and opens a new one — history is never
// rewritten in place.
type EmploymentRecord struct {
	ID             string
	EmployeeID     string
	EmpType        EmployeeType
	Comp           Compensation
	JurisdictionID string
	StartDate      time.Time
	EndDate        *time.Time // nil = currently active
}

// IsActive reports whether this record has no end date.
func (r EmploymentRecord) IsActive() bool {
	return r.EndDate == nil
}

// Overlaps reports whether this record's [StartDate, EndDate) window overlaps
// the given [start, end) window at all.
func (r EmploymentRecord) Overlaps(start, end time.Time) bool {
	if !r.StartDate.Before(end) {
		return false
	}
	if r.EndDate != nil && !r.EndDate.After(start) {
		return false
	}
	return true
}
