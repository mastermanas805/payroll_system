package service

import (
	"context"
	"errors"
	"fmt"

	"payroll_system/internal/domain"
	"payroll_system/internal/platform/clock"
	"payroll_system/internal/repository"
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

// payrollService is the concrete PayrollService, backed by a PayrollProcessor
// for per-employee work and PayrollRepository for run/lock bookkeeping and
// durability.
//
// Design choice: RunPayroll treats "a run already exists for this period" as
// idempotent - calling it twice for the same period returns the existing run
// rather than creating a second one. A PayrollRun is always the whole
// company for one period (see readme "Key design decisions"), so there is no
// meaningful second run to create; a caller that wants to reprocess
// Failed/Pending entries should call RetryPayrollRun instead.
type payrollService struct {
	employeeRepo repository.EmployeeRepository
	payrollRepo  repository.PayrollRepository
	processor    *PayrollProcessor
	clk          clock.Clock
	newID        IDGenerator
}

// NewPayrollService builds the concrete PayrollService.
func NewPayrollService(
	employeeRepo repository.EmployeeRepository,
	payrollRepo repository.PayrollRepository,
	processor *PayrollProcessor,
	clk clock.Clock,
	newID IDGenerator,
) PayrollService {
	return &payrollService{
		employeeRepo: employeeRepo,
		payrollRepo:  payrollRepo,
		processor:    processor,
		clk:          clk,
		newID:        newID,
	}
}

// RunPayroll implements PayrollService.
func (s *payrollService) RunPayroll(ctx context.Context, period domain.PayPeriod) (*domain.PayrollRun, error) {
	existing, err := s.payrollRepo.FindByPeriod(ctx, period)
	if err != nil && !errors.Is(err, domain.ErrPayrollRunNotFound) && !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}
	if existing != nil {
		// Idempotent: don't create a second run for the same period.
		return existing, nil
	}

	runID := s.newID()
	if err := s.payrollRepo.AcquireRunLock(ctx, runID); err != nil {
		// errors.Is(err, domain.ErrPayrollRunInProgress) when a different run
		// already holds the lock - surfaced to the caller as-is.
		return nil, err
	}

	run := domain.PayrollRun{
		ID:        runID,
		Period:    period,
		Status:    domain.RunInProgress,
		CreatedAt: s.clk.Now(),
	}
	if err := s.payrollRepo.SaveRun(ctx, &run); err != nil {
		_ = s.payrollRepo.ReleaseRunLock(ctx, runID)
		return nil, err
	}

	employees, _ := s.employeeRepo.FindAll(ctx)
	allSuccess := true
	for _, e := range employees {
		entry, ok := s.processOneEmployee(ctx, runID, e.ID, period)
		if !ok {
			// ProcessEmployee reported no employment overlapping this
			// period for this employee - skip entirely, no entry appended.
			continue
		}
		if entry.Status != domain.EntrySuccess {
			allSuccess = false
		}
		// Durability commit point: an entry counts as Success only after
		// this write commits.
		if err := s.payrollRepo.SaveEntry(ctx, runID, &entry); err != nil {
			allSuccess = false
		}
		run.Entries = append(run.Entries, entry)
	}

	if allSuccess {
		run.Status = domain.RunCompleted
	} else {
		run.Status = domain.RunPartiallyFailed
	}
	if err := s.payrollRepo.SaveRun(ctx, &run); err != nil {
		_ = s.payrollRepo.ReleaseRunLock(ctx, runID)
		return nil, err
	}

	// Release only once the run has reached a terminal status - only an
	// actual process crash should leave the lock held.
	if err := s.payrollRepo.ReleaseRunLock(ctx, runID); err != nil {
		return nil, err
	}

	return s.payrollRepo.LoadRun(ctx, runID)
}

// RetryPayrollRun implements PayrollService. It re-walks runID's entries and
// only reprocesses ones still Failed/Pending; Success entries are left
// completely untouched - this IS the idempotency guarantee, no separate
// idempotency key needed. The same AcquireRunLock(ctx, runID) call used by
// RunPayroll re-acquires cleanly here even after a simulated crash, since the
// lock is keyed by runID.
func (s *payrollService) RetryPayrollRun(ctx context.Context, runID string) (*domain.PayrollRun, error) {
	run, err := s.payrollRepo.LoadRun(ctx, runID)
	if err != nil {
		return nil, err
	}
	if run == nil {
		return nil, domain.ErrPayrollRunNotFound
	}

	if err := s.payrollRepo.AcquireRunLock(ctx, runID); err != nil {
		return nil, err
	}

	allSuccess := true
	for i := range run.Entries {
		prior := run.Entries[i]
		if prior.Status != domain.EntryPending && prior.Status != domain.EntryFailed {
			if prior.Status != domain.EntrySuccess {
				allSuccess = false
			}
			continue
		}

		entry, ok := s.processOneEmployee(ctx, runID, prior.EmployeeID, run.Period)
		if !ok {
			// No longer any employment overlapping this period for this
			// employee - leave the prior entry exactly as it was.
			if prior.Status != domain.EntrySuccess {
				allSuccess = false
			}
			continue
		}
		entry.AttemptCount = prior.AttemptCount + 1
		if entry.Status != domain.EntrySuccess {
			allSuccess = false
		}
		if err := s.payrollRepo.SaveEntry(ctx, runID, &entry); err != nil {
			allSuccess = false
		}
		run.Entries[i] = entry
	}

	if allSuccess {
		run.Status = domain.RunCompleted
	} else {
		run.Status = domain.RunPartiallyFailed
	}
	if err := s.payrollRepo.SaveRun(ctx, run); err != nil {
		_ = s.payrollRepo.ReleaseRunLock(ctx, runID)
		return nil, err
	}

	if err := s.payrollRepo.ReleaseRunLock(ctx, runID); err != nil {
		return nil, err
	}

	return s.payrollRepo.LoadRun(ctx, runID)
}

// GetPayrollRun implements PayrollService.
func (s *payrollService) GetPayrollRun(ctx context.Context, runID string) (*domain.PayrollRun, error) {
	return s.payrollRepo.LoadRun(ctx, runID)
}

// GetPayrollRunByPeriod implements PayrollService.
func (s *payrollService) GetPayrollRunByPeriod(ctx context.Context, period domain.PayPeriod) (*domain.PayrollRun, error) {
	return s.payrollRepo.FindByPeriod(ctx, period)
}

// GetEntryStatus implements PayrollService.
func (s *payrollService) GetEntryStatus(ctx context.Context, runID string, employeeID string) (*domain.PayrollEntry, error) {
	run, err := s.payrollRepo.LoadRun(ctx, runID)
	if err != nil {
		return nil, err
	}
	if run == nil {
		return nil, domain.ErrPayrollRunNotFound
	}
	for i := range run.Entries {
		if run.Entries[i].EmployeeID == employeeID {
			return &run.Entries[i], nil
		}
	}
	return nil, domain.ErrPayrollEntryNotFound
}

// processOneEmployee runs PayrollProcessor.ProcessEmployee for one employee
// inside its own panic boundary, translating the (payslip, err) result into a
// PayrollEntry. ok is false only when ProcessEmployee reports "no employment
// overlapping this period" (nil, nil) - the signal to skip this employee
// entirely rather than record any entry for them. This, plus
// PayrollProcessor.ProcessEmployee's own internal recover(), is what
// guarantees one employee's panic or error never aborts the batch.
func (s *payrollService) processOneEmployee(ctx context.Context, runID string, employeeID string, period domain.PayPeriod) (entry domain.PayrollEntry, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			entry = domain.PayrollEntry{
				EmployeeID:    employeeID,
				Status:        domain.EntryFailed,
				FailureReason: fmt.Sprint(r),
				AttemptCount:  1,
			}
			ok = true
		}
	}()

	payslip, err := s.processor.ProcessEmployee(ctx, runID, employeeID, period)
	switch {
	case err != nil:
		entry = domain.PayrollEntry{EmployeeID: employeeID, Status: domain.EntryFailed, FailureReason: err.Error(), AttemptCount: 1}
		ok = true
	case payslip != nil:
		entry = domain.PayrollEntry{EmployeeID: employeeID, Status: domain.EntrySuccess, Payslip: payslip, AttemptCount: 1}
		ok = true
	default:
		ok = false
	}
	return
}
