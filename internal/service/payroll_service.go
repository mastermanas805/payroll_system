package service

import (
	"context"

	"payroll_system/internal/domain"
)

// PayrollService is the batch run. RunPayroll is synchronous (blocks until
// the batch completes), iterates every employee's active EmploymentRecord(s)
// for the period, and isolates per-employee errors into a Failed
// PayrollEntry rather than aborting the batch. RetryPayrollRun re-walks the
// same run's entries and only reprocesses ones still Failed/Pending — the
// idempotency guarantee is implicit in entry status.
//
// Owned by track 2d.
type PayrollService interface {
	RunPayroll(ctx context.Context, period domain.PayPeriod) (*domain.PayrollRun, error)
	RetryPayrollRun(ctx context.Context, runID string) (*domain.PayrollRun, error)
	GetPayrollRun(ctx context.Context, runID string) (*domain.PayrollRun, error)
	GetPayrollRunByPeriod(ctx context.Context, period domain.PayPeriod) (*domain.PayrollRun, error)
	GetEntryStatus(ctx context.Context, runID string, employeeID string) (*domain.PayrollEntry, error)
}
