package repository

import (
	"context"

	"payroll_system/internal/domain"
)

// PayrollRepository is the durability boundary for PayrollRun/PayrollEntry
// state: an entry is marked Success only after its write commits here, and
// that commit is what RetryPayrollRun/crash-recovery reload from. It also
// owns the singleton payroll_run_lock row that enforces "only one PayrollRun
// InProgress company-wide at a time".
//
// The lock is keyed by runID rather than a plain acquire/release-callback
// pair, because the NFR requires it to survive a process crash mid-run: if
// AcquireRunLock released on any error (including a crash), a crash would
// either leave it stuck held forever (nobody left to release it) or release
// it prematurely (letting a second run start while the first is only
// partially applied). Keying by runID lets RetryPayrollRun re-acquire the
// *same* run's lock after a crash (same runID -> allowed, resumes cleanly)
// while a fresh RunPayroll for a different period is rejected with
// domain.ErrPayrollRunInProgress (different runID, lock still held). The
// lock is released only once that runID's run reaches a terminal status
// (Completed / PartiallyFailed).
type PayrollRepository interface {
	SaveRun(ctx context.Context, run *domain.PayrollRun) error
	SaveEntry(ctx context.Context, runID string, entry *domain.PayrollEntry) error
	LoadRun(ctx context.Context, runID string) (*domain.PayrollRun, error)
	FindByPeriod(ctx context.Context, period domain.PayPeriod) (*domain.PayrollRun, error)

	// AcquireRunLock takes the singleton payroll_run_lock row via a
	// BEGIN IMMEDIATE transaction: succeeds immediately if the row is free
	// or already held by this same runID (idempotent re-acquire after a
	// crash/retry); returns domain.ErrPayrollRunInProgress if held by a
	// different runID.
	AcquireRunLock(ctx context.Context, runID string) error
	// ReleaseRunLock clears the lock, but only if it's currently held by
	// this runID (a no-op otherwise) — called once RunPayroll/RetryPayrollRun
	// reaches a terminal run status.
	ReleaseRunLock(ctx context.Context, runID string) error
	// IsRunLockHeld reports whether the lock is held by any run at all,
	// regardless of runID. Mutating EmploymentService calls probe this
	// (without acquiring) to fail fast rather than block indefinitely.
	IsRunLockHeld(ctx context.Context) (bool, error)
}
