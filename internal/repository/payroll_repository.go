package repository

import (
	"context"

	"payroll_system/internal/domain"
)

// PayrollRepository is the durability boundary for PayrollRun/PayrollEntry
// state: an entry is marked Success only after its write commits here, and
// that commit is what RetryPayrollRun/crash-recovery reload from. It also
// owns the singleton payroll_run_lock row (see AcquireRunLock) that
// enforces "only one PayrollRun InProgress company-wide at a time".
type PayrollRepository interface {
	SaveRun(ctx context.Context, run *domain.PayrollRun) error
	SaveEntry(ctx context.Context, runID string, entry *domain.PayrollEntry) error
	LoadRun(ctx context.Context, runID string) (*domain.PayrollRun, error)
	FindByPeriod(ctx context.Context, period domain.PayPeriod) (*domain.PayrollRun, error)

	// AcquireRunLock takes the singleton payroll_run_lock row via a
	// BEGIN IMMEDIATE transaction for the duration of fn, returning
	// domain.ErrPayrollRunInProgress if it's already held. Mutating
	// EmploymentService calls also probe this lock (without holding it)
	// to fail fast rather than block indefinitely.
	AcquireRunLock(ctx context.Context, fn func(ctx context.Context) error) error
	IsRunLockHeld(ctx context.Context) (bool, error)
}
