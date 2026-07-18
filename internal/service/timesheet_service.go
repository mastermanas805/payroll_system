package service

import (
	"context"

	"payroll_system/internal/domain"
	"payroll_system/internal/platform/clock"
	"payroll_system/internal/platform/idgen"
	"payroll_system/internal/repository"
)

// TimesheetService manages hours logged for HourlyContractorStrategy.
// Owned by track 2a.
type TimesheetService interface {
	SubmitHours(ctx context.Context, employeeID string, period domain.PayPeriod, hours float64) error
	GetHours(ctx context.Context, employeeID string, period domain.PayPeriod) (*domain.Timesheet, error)
}

// timesheetService is the concrete TimesheetService implementation. Owned by
// track 2a.
type timesheetService struct {
	timesheets repository.TimesheetRepository
	clk        clock.Clock
}

// NewTimesheetService wires a TimesheetService against its repository port
// and a Clock (used to stamp SubmittedAt).
func NewTimesheetService(timesheets repository.TimesheetRepository, clk clock.Clock) TimesheetService {
	return &timesheetService{timesheets: timesheets, clk: clk}
}

// SubmitHours records the hours logged by employeeID for period. Per the
// TimesheetRepository doc comment, Save is an upsert: a second submission
// for the same employee+period replaces the first rather than creating a
// duplicate row.
func (s *timesheetService) SubmitHours(ctx context.Context, employeeID string, period domain.PayPeriod, hours float64) error {
	timesheet := &domain.Timesheet{
		ID:          idgen.New(),
		EmployeeID:  employeeID,
		Period:      period,
		TotalHours:  hours,
		SubmittedAt: s.clk.Now(),
	}
	return s.timesheets.Save(ctx, timesheet)
}

// GetHours returns the Timesheet for employeeID+period, wrapping a "nothing
// found" repository result into domain.ErrNotFound.
func (s *timesheetService) GetHours(ctx context.Context, employeeID string, period domain.PayPeriod) (*domain.Timesheet, error) {
	timesheet, err := s.timesheets.FindByEmployeeAndPeriod(ctx, employeeID, period)
	if err != nil {
		return nil, err
	}
	if timesheet == nil {
		return nil, domain.ErrNotFound
	}
	return timesheet, nil
}
