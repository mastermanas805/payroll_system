package service

import (
	"context"

	"payroll_system/internal/domain"
)

// TimesheetService manages hours logged for HourlyContractorStrategy.
// Owned by track 2a.
type TimesheetService interface {
	SubmitHours(ctx context.Context, employeeID string, period domain.PayPeriod, hours float64) error
	GetHours(ctx context.Context, employeeID string, period domain.PayPeriod) (*domain.Timesheet, error)
}
