package repository

import (
	"context"

	"payroll_system/internal/domain"
)

// TimesheetRepository persists hours logged per employee per period.
// Save upserts: submitting hours twice for the same employee+period replaces
// the prior submission rather than creating a duplicate row.
type TimesheetRepository interface {
	Save(ctx context.Context, timesheet *domain.Timesheet) error
	FindByEmployeeAndPeriod(ctx context.Context, employeeID string, period domain.PayPeriod) (*domain.Timesheet, error)
}
