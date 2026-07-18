package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"payroll_system/internal/domain"
	"payroll_system/internal/platform/clock"
	"payroll_system/internal/platform/idgen"
	"payroll_system/internal/repository"
)

// EmploymentService manages the Employee / EmploymentRecord timeline.
//
// OnboardEmployee is reused for both first hire and re-onboarding after an
// offboard. ReviseCompensation / RelocateJurisdiction close the current
// record and open a new one; if effectiveDate falls inside a period that
// already has a completed PayrollRun, an ArrearsAdjustment is created
// internally. OffboardEmployee, ReviseCompensation, and RelocateJurisdiction
// must all check the payroll_run_lock (via PayrollRepository) and fail fast
// with domain.ErrPayrollRunInProgress if a covering PayrollRun is InProgress.
//
// Owned by track 2a.
type EmploymentService interface {
	CreateEmployee(ctx context.Context, name string, contact domain.ContactInfo) (*domain.Employee, error)
	OnboardEmployee(ctx context.Context, employeeID string, empType domain.EmployeeType, comp domain.Compensation, jurisdictionID string, effectiveDate time.Time) (*domain.EmploymentRecord, error)
	OffboardEmployee(ctx context.Context, employeeID string, effectiveDate time.Time) error
	ReviseCompensation(ctx context.Context, employeeID string, newComp domain.Compensation, effectiveDate time.Time) (*domain.EmploymentRecord, error)
	RelocateJurisdiction(ctx context.Context, employeeID string, jurisdictionID string, effectiveDate time.Time) (*domain.EmploymentRecord, error)
	GetCurrentEmploymentRecord(ctx context.Context, employeeID string) (*domain.EmploymentRecord, error)
	GetEmploymentHistory(ctx context.Context, employeeID string) ([]domain.EmploymentRecord, error)
}

// employmentService is the concrete EmploymentService implementation.
// Owned by track 2a.
type employmentService struct {
	employees   repository.EmployeeRepository
	records     repository.EmploymentRecordRepository
	payrollRepo repository.PayrollRepository
	arrears     repository.ArrearsAdjustmentRepository
	clk         clock.Clock
}

// NewEmploymentService wires an EmploymentService against its repository
// ports plus a Clock (kept for interface symmetry with the other 2a
// services and for any future "now"-based defaulting; every mutating call
// here takes effectiveDate explicitly rather than defaulting to Now()).
func NewEmploymentService(
	employees repository.EmployeeRepository,
	records repository.EmploymentRecordRepository,
	payrollRepo repository.PayrollRepository,
	arrears repository.ArrearsAdjustmentRepository,
	clk clock.Clock,
) EmploymentService {
	return &employmentService{
		employees:   employees,
		records:     records,
		payrollRepo: payrollRepo,
		arrears:     arrears,
		clk:         clk,
	}
}

// CreateEmployee creates a bare identity record. Type/compensation/
// jurisdiction are established separately via OnboardEmployee.
func (s *employmentService) CreateEmployee(ctx context.Context, name string, contact domain.ContactInfo) (*domain.Employee, error) {
	employee := &domain.Employee{
		ID:      idgen.New(),
		Name:    name,
		Contact: contact,
	}
	if err := s.employees.Save(ctx, employee); err != nil {
		return nil, err
	}
	return employee, nil
}

// OnboardEmployee opens a new EmploymentRecord for employeeID. This is the
// single mechanism for both a first hire and re-onboarding after a prior
// offboard — there is nothing employeeID-history-specific here, it just
// opens a new active record starting at effectiveDate.
func (s *employmentService) OnboardEmployee(ctx context.Context, employeeID string, empType domain.EmployeeType, comp domain.Compensation, jurisdictionID string, effectiveDate time.Time) (*domain.EmploymentRecord, error) {
	if err := s.failFastIfRunLocked(ctx); err != nil {
		return nil, err
	}

	record := &domain.EmploymentRecord{
		ID:             idgen.New(),
		EmployeeID:     employeeID,
		EmpType:        empType,
		Comp:           comp,
		JurisdictionID: jurisdictionID,
		StartDate:      effectiveDate,
		EndDate:        nil,
	}
	if err := s.records.Save(ctx, record); err != nil {
		return nil, err
	}
	return record, nil
}

// OffboardEmployee closes the current active EmploymentRecord by setting its
// EndDate to effectiveDate. It never deletes or rewrites any other field.
func (s *employmentService) OffboardEmployee(ctx context.Context, employeeID string, effectiveDate time.Time) error {
	if err := s.failFastIfRunLocked(ctx); err != nil {
		return err
	}

	current, err := s.findCurrentOrNoActiveEmployment(ctx, employeeID)
	if err != nil {
		return err
	}

	end := effectiveDate
	current.EndDate = &end
	return s.records.Update(ctx, current)
}

// ReviseCompensation closes the current EmploymentRecord and opens a new one
// with newComp effective at effectiveDate. If effectiveDate falls inside a
// pay period that already has a Completed PayrollRun, it additionally files
// a Pending ArrearsAdjustment prorating the compensation delta over the
// remaining days of that period (see maybeCreateArrears for the exact
// formula). The old record is only ever closed (EndDate set) — its
// StartDate/EmpType/JurisdictionID/Comp are never touched, and no historical
// Payslip is ever touched either.
func (s *employmentService) ReviseCompensation(ctx context.Context, employeeID string, newComp domain.Compensation, effectiveDate time.Time) (*domain.EmploymentRecord, error) {
	if err := s.failFastIfRunLocked(ctx); err != nil {
		return nil, err
	}

	oldRecord, err := s.findCurrentOrNoActiveEmployment(ctx, employeeID)
	if err != nil {
		return nil, err
	}

	end := effectiveDate
	oldRecord.EndDate = &end
	if err := s.records.Update(ctx, oldRecord); err != nil {
		return nil, err
	}

	newRecord := &domain.EmploymentRecord{
		ID:             idgen.New(),
		EmployeeID:     employeeID,
		EmpType:        oldRecord.EmpType,
		Comp:           newComp,
		JurisdictionID: oldRecord.JurisdictionID,
		StartDate:      effectiveDate,
		EndDate:        nil,
	}
	if err := s.records.Save(ctx, newRecord); err != nil {
		return nil, err
	}

	if err := s.maybeCreateArrears(ctx, employeeID, oldRecord, newComp, effectiveDate); err != nil {
		return nil, err
	}

	return newRecord, nil
}

// RelocateJurisdiction closes the current EmploymentRecord and opens a new
// one with jurisdictionID effective at effectiveDate. Unlike
// ReviseCompensation, a relocation never files an ArrearsAdjustment — it
// only ever affects future jurisdiction/currency, never past pay.
func (s *employmentService) RelocateJurisdiction(ctx context.Context, employeeID string, jurisdictionID string, effectiveDate time.Time) (*domain.EmploymentRecord, error) {
	if err := s.failFastIfRunLocked(ctx); err != nil {
		return nil, err
	}

	oldRecord, err := s.findCurrentOrNoActiveEmployment(ctx, employeeID)
	if err != nil {
		return nil, err
	}

	end := effectiveDate
	oldRecord.EndDate = &end
	if err := s.records.Update(ctx, oldRecord); err != nil {
		return nil, err
	}

	newRecord := &domain.EmploymentRecord{
		ID:             idgen.New(),
		EmployeeID:     employeeID,
		EmpType:        oldRecord.EmpType,
		Comp:           oldRecord.Comp,
		JurisdictionID: jurisdictionID,
		StartDate:      effectiveDate,
		EndDate:        nil,
	}
	if err := s.records.Save(ctx, newRecord); err != nil {
		return nil, err
	}
	return newRecord, nil
}

// GetCurrentEmploymentRecord returns the employee's active EmploymentRecord,
// wrapping a "nothing found" repository result into domain.ErrNotFound.
func (s *employmentService) GetCurrentEmploymentRecord(ctx context.Context, employeeID string) (*domain.EmploymentRecord, error) {
	record, err := s.records.FindCurrent(ctx, employeeID)
	if err != nil {
		return nil, err
	}
	if record == nil {
		return nil, domain.ErrNotFound
	}
	return record, nil
}

// GetEmploymentHistory returns every EmploymentRecord (open and closed) for
// employeeID, wrapping an empty result into domain.ErrNotFound.
func (s *employmentService) GetEmploymentHistory(ctx context.Context, employeeID string) ([]domain.EmploymentRecord, error) {
	history, err := s.records.FindHistory(ctx, employeeID)
	if err != nil {
		return nil, err
	}
	if len(history) == 0 {
		return nil, domain.ErrNotFound
	}
	return history, nil
}

// failFastIfRunLocked probes (without acquiring) the payroll_run_lock and
// fails fast with domain.ErrPayrollRunInProgress if any PayrollRun is
// currently InProgress company-wide. Per the Consistency & concurrency
// control NFR, this check must happen FIRST, before any other repository
// call, so a revision can never land half-applied mid-run and a caller can
// never observe partial side effects from a rejected mutation.
func (s *employmentService) failFastIfRunLocked(ctx context.Context) error {
	held, err := s.payrollRepo.IsRunLockHeld(ctx)
	if err != nil {
		return err
	}
	if held {
		return domain.ErrPayrollRunInProgress
	}
	return nil
}

// findCurrentOrNoActiveEmployment looks up the employee's current active
// EmploymentRecord, translating "nothing active" (either a nil record or a
// domain.ErrNotFound from the repository) into the more specific
// domain.ErrNoActiveEmployment sentinel.
func (s *employmentService) findCurrentOrNoActiveEmployment(ctx context.Context, employeeID string) (*domain.EmploymentRecord, error) {
	current, err := s.records.FindCurrent(ctx, employeeID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.ErrNoActiveEmployment
		}
		return nil, err
	}
	if current == nil {
		return nil, domain.ErrNoActiveEmployment
	}
	return current, nil
}

// payPeriodContaining returns the calendar-month PayPeriod containing t:
// Start is the first instant of t's month (UTC), End is exclusive (the
// first instant of the following month).
func payPeriodContaining(t time.Time) domain.PayPeriod {
	t = t.UTC()
	start := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)
	return domain.PayPeriod{
		Month: int(t.Month()),
		Year:  t.Year(),
		Start: start,
		End:   end,
	}
}

// maybeCreateArrears implements the "retroactive salary revision" Follow-up:
// if effectiveDate falls inside a PayPeriod that already has a Completed
// PayrollRun, the compensation change would otherwise silently under/over-pay
// that already-closed period, since the new EmploymentRecord only takes
// effect for *future* runs. Instead of rewriting history, this files an
// additive, Pending ArrearsAdjustment against the OLD (just-closed) record,
// to be paid out as an addition in a later run.
//
// Amount formula (integer math except one intentional rounding point, per
// Money.MulFraction):
//
//	remainingDays := DateRange{Start: effectiveDate, End: period.End}.Days()
//	periodDays    := DateRange{Start: period.Start,  End: period.End}.Days()
//	delta         := newComp.BaseAmount - oldComp.BaseAmount   (Money.Sub; same currency required)
//	arrearsAmount := delta.MulFraction(remainingDays, periodDays)
//
// i.e. the full-period compensation delta, prorated down to only the
// fraction of the period from effectiveDate through the period's end — the
// days already paid out under the old compensation before effectiveDate are
// left alone. If newComp/oldComp are denominated in different currencies,
// the Money.Sub error is surfaced as-is rather than silently converted.
//
// If no PayrollRun exists yet for that period, or one exists but isn't yet
// Completed (Pending/InProgress/PartiallyFailed), no ArrearsAdjustment is
// created — the ordinary un-run-yet payroll for that period will simply
// pick up the new EmploymentRecord's compensation for the segment it
// applies to.
func (s *employmentService) maybeCreateArrears(ctx context.Context, employeeID string, oldRecord *domain.EmploymentRecord, newComp domain.Compensation, effectiveDate time.Time) error {
	period := payPeriodContaining(effectiveDate)

	run, err := s.payrollRepo.FindByPeriod(ctx, period)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) || errors.Is(err, domain.ErrPayrollRunNotFound) {
			return nil
		}
		return err
	}
	if run == nil || run.Status != domain.RunCompleted {
		return nil
	}

	remainingDays := domain.DateRange{Start: effectiveDate, End: period.End}.Days()
	periodDays := domain.DateRange{Start: period.Start, End: period.End}.Days()

	delta, err := newComp.BaseAmount.Sub(oldRecord.Comp.BaseAmount)
	if err != nil {
		return err
	}

	// AnnualSalary is denominated per year, not per period — mirror
	// FullTimeSalariedStrategy's exact MulFraction(segmentDays, 12*periodDays)
	// pattern so a $X/year raise prorates against the remaining days of
	// *one month* of that year, not against the whole annual delta directly
	// (which would overstate the arrears by roughly 12x). Stipend is already
	// denominated per period, so the plain remainingDays/periodDays fraction
	// applies as-is. HourlyRate arrears are an approximation here: a true
	// hourly retroactive true-up would need actual hours worked in the
	// remaining days, which isn't tracked at this granularity.
	var arrearsAmount domain.Money
	if newComp.Basis == domain.AnnualSalary {
		arrearsAmount = delta.MulFraction(remainingDays, 12*periodDays)
	} else {
		arrearsAmount = delta.MulFraction(remainingDays, periodDays)
	}

	adjustment := &domain.ArrearsAdjustment{
		ID:                idgen.New(),
		EmployeeID:        employeeID,
		CorrectedRecordID: oldRecord.ID,
		OriginPeriod:      period,
		Amount:            arrearsAmount,
		Reason:            fmt.Sprintf("compensation revision effective %s retroactively applied to an already-completed pay period", effectiveDate.Format("2006-01-02")),
		Status:            domain.ArrearsPending,
	}
	return s.arrears.Save(ctx, adjustment)
}
