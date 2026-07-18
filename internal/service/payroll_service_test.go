package service

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"payroll_system/internal/domain"
)

type testServiceFixture struct {
	employeeRepo      *fakeEmployeeRepository
	employmentRepo    *fakeEmploymentRecordRepository
	jurisdictionRepo  *fakeJurisdictionRepository
	exchangeRateRepo  *fakeExchangeRateRepository
	timesheetRepo     *fakeTimesheetRepository
	reimbursementRepo *fakeReimbursementRepository
	arrearsRepo       *fakeArrearsRepository
	payrollRepo       *fakePayrollRepository
	payslipRepo       *fakePayslipRepository
	now               time.Time
	idSeq             int
}

func newTestServiceFixture() *testServiceFixture {
	return &testServiceFixture{
		employeeRepo:      newFakeEmployeeRepository(),
		employmentRepo:    newFakeEmploymentRecordRepository(),
		jurisdictionRepo:  newFakeJurisdictionRepository(),
		exchangeRateRepo:  &fakeExchangeRateRepository{},
		timesheetRepo:     newFakeTimesheetRepository(),
		reimbursementRepo: newFakeReimbursementRepository(),
		arrearsRepo:       newFakeArrearsRepository(),
		payrollRepo:       newFakePayrollRepository(),
		payslipRepo:       newFakePayslipRepository(),
		now:               dateIn(2026, 7, 31),
	}
}

func (f *testServiceFixture) newID() string {
	f.idSeq++
	return fmt.Sprintf("run-%d", f.idSeq)
}

func (f *testServiceFixture) build(strategy domain.SalaryStrategy, pipeline domain.PayComponentPipeline) PayrollService {
	processor := NewPayrollProcessor(
		f.employeeRepo,
		f.employmentRepo,
		f.jurisdictionRepo,
		f.exchangeRateRepo,
		f.timesheetRepo,
		f.reimbursementRepo,
		f.arrearsRepo,
		f.payrollRepo,
		f.payslipRepo,
		singleStrategyMap(strategy),
		pipeline,
		fakeClock{now: f.now},
		func() string { return "unused-processor-id" },
	)
	return NewPayrollService(f.employeeRepo, f.payrollRepo, processor, fakeClock{now: f.now}, f.newID)
}

func entryFor(run *domain.PayrollRun, employeeID string) *domain.PayrollEntry {
	for i := range run.Entries {
		if run.Entries[i].EmployeeID == employeeID {
			return &run.Entries[i]
		}
	}
	return nil
}

// DoD 1: one employee's processing failure does not prevent other employees'
// entries from being saved as Success in the same RunPayroll call.
func TestRunPayroll_OneEmployeeFailureDoesNotAbortBatch(t *testing.T) {
	period := makePeriod(2026, 7)
	fx := newTestServiceFixture()
	ctx := context.Background()

	fx.employeeRepo.Save(ctx, &domain.Employee{ID: "emp-fail", Name: "Fails"})
	fx.employeeRepo.Save(ctx, &domain.Employee{ID: "emp-ok", Name: "Succeeds"})
	fx.jurisdictionRepo.Save(ctx, ptrJurisdiction(usdJurisdiction()))

	// emp-fail: FindOverlapping itself errors, simulating a broken record lookup.
	fx.employmentRepo.findOverlappingErr["emp-fail"] = errors.New("simulated employment lookup failure")

	// emp-ok: a normal, valid employment record.
	fx.employmentRepo.add(domain.EmploymentRecord{
		ID: "er-ok", EmployeeID: "emp-ok", EmpType: domain.FullTimeSalaried,
		Comp:           domain.Compensation{BaseAmount: domain.Money{AmountMinor: 100000, Currency: "USD"}, Basis: domain.AnnualSalary},
		JurisdictionID: usdJurisdictionID, StartDate: dateIn(2026, 7, 1),
	})

	strategy := &fakeSalaryStrategy{defaultGross: domain.Money{AmountMinor: 100000, Currency: "USD"}}
	svc := fx.build(strategy, defaultPipeline(0, 0, 0))

	run, err := svc.RunPayroll(ctx, period)
	if err != nil {
		t.Fatalf("RunPayroll itself must not fail because one employee failed: %v", err)
	}
	if run.Status != domain.RunPartiallyFailed {
		t.Fatalf("expected run status PartiallyFailed, got %s", run.Status)
	}
	if len(run.Entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(run.Entries))
	}

	failEntry := entryFor(run, "emp-fail")
	if failEntry == nil || failEntry.Status != domain.EntryFailed || failEntry.FailureReason == "" {
		t.Fatalf("expected emp-fail entry to be Failed with a reason, got %+v", failEntry)
	}

	okEntry := entryFor(run, "emp-ok")
	if okEntry == nil || okEntry.Status != domain.EntrySuccess || okEntry.Payslip == nil {
		t.Fatalf("expected emp-ok entry to be Success with a payslip, got %+v", okEntry)
	}

	// Durability: each entry saved as it finished.
	if fx.payrollRepo.saveEntryCalls != 2 {
		t.Fatalf("expected 2 SaveEntry calls (one per processed employee), got %d", fx.payrollRepo.saveEntryCalls)
	}
}

// DoD 3: RunPayroll for a second period while the lock is held by a
// different runID returns domain.ErrPayrollRunInProgress without creating a
// second run or writing any entries.
func TestRunPayroll_LockHeldByDifferentRun_ReturnsErrPayrollRunInProgress(t *testing.T) {
	period := makePeriod(2026, 8)
	fx := newTestServiceFixture()
	ctx := context.Background()
	fx.employeeRepo.Save(ctx, &domain.Employee{ID: "emp-1", Name: "Someone"})

	// Simulate another run already holding the lock.
	fx.payrollRepo.lockHolder = "other-run-in-progress"

	strategy := &fakeSalaryStrategy{defaultGross: domain.Money{AmountMinor: 100000, Currency: "USD"}}
	svc := fx.build(strategy, defaultPipeline(0, 0, 0))

	run, err := svc.RunPayroll(ctx, period)
	if run != nil {
		t.Fatalf("expected nil run when the lock is held by a different runID, got %+v", run)
	}
	if !errors.Is(err, domain.ErrPayrollRunInProgress) {
		t.Fatalf("expected ErrPayrollRunInProgress, got %v", err)
	}

	// No second run created for this period.
	if _, findErr := fx.payrollRepo.FindByPeriod(ctx, period); !errors.Is(findErr, domain.ErrPayrollRunNotFound) {
		t.Fatalf("expected no run to have been created for the period, FindByPeriod err = %v", findErr)
	}
	// No entries written.
	if fx.payrollRepo.saveEntryCalls != 0 {
		t.Fatalf("expected 0 SaveEntry calls, got %d", fx.payrollRepo.saveEntryCalls)
	}
}

// Calling RunPayroll twice for the same period returns the existing run
// rather than creating a second one.
func TestRunPayroll_SecondCallSamePeriod_ReturnsExistingRun(t *testing.T) {
	period := makePeriod(2026, 9)
	fx := newTestServiceFixture()
	ctx := context.Background()
	fx.employeeRepo.Save(ctx, &domain.Employee{ID: "emp-1", Name: "Someone"})
	fx.jurisdictionRepo.Save(ctx, ptrJurisdiction(usdJurisdiction()))
	fx.employmentRepo.add(domain.EmploymentRecord{
		ID: "er-1", EmployeeID: "emp-1", EmpType: domain.FullTimeSalaried,
		Comp:           domain.Compensation{BaseAmount: domain.Money{AmountMinor: 100000, Currency: "USD"}, Basis: domain.AnnualSalary},
		JurisdictionID: usdJurisdictionID, StartDate: dateIn(2026, 9, 1),
	})
	strategy := &fakeSalaryStrategy{defaultGross: domain.Money{AmountMinor: 100000, Currency: "USD"}}
	svc := fx.build(strategy, defaultPipeline(0, 0, 0))

	first, err := svc.RunPayroll(ctx, period)
	if err != nil {
		t.Fatalf("unexpected error on first RunPayroll: %v", err)
	}
	acquiresAfterFirst := fx.payrollRepo.acquireCalls

	second, err := svc.RunPayroll(ctx, period)
	if err != nil {
		t.Fatalf("unexpected error on second RunPayroll: %v", err)
	}
	if second.ID != first.ID {
		t.Fatalf("expected second call to return the same run, got %s vs %s", second.ID, first.ID)
	}
	if fx.payrollRepo.acquireCalls != acquiresAfterFirst {
		t.Fatalf("expected no new lock acquisition on the idempotent second call, acquireCalls went from %d to %d", acquiresAfterFirst, fx.payrollRepo.acquireCalls)
	}
}

// DoD 4 (at the RunPayroll level): a multi-segment employee produces exactly
// one PayrollEntry, not one per segment.
func TestRunPayroll_MultiSegmentEmployee_ProducesExactlyOneEntry(t *testing.T) {
	period := makePeriod(2026, 7)
	fx := newTestServiceFixture()
	ctx := context.Background()
	fx.employeeRepo.Save(ctx, &domain.Employee{ID: "emp-multi", Name: "Multi"})
	fx.jurisdictionRepo.Save(ctx, ptrJurisdiction(usdJurisdiction()))
	fx.employmentRepo.add(domain.EmploymentRecord{
		ID: "er-a", EmployeeID: "emp-multi", EmpType: domain.FullTimeSalaried,
		Comp:           domain.Compensation{BaseAmount: domain.Money{AmountMinor: 100000, Currency: "USD"}, Basis: domain.AnnualSalary},
		JurisdictionID: usdJurisdictionID, StartDate: dateIn(2026, 7, 1), EndDate: timePtr(dateIn(2026, 7, 10)),
	})
	fx.employmentRepo.add(domain.EmploymentRecord{
		ID: "er-b", EmployeeID: "emp-multi", EmpType: domain.FullTimeSalaried,
		Comp:           domain.Compensation{BaseAmount: domain.Money{AmountMinor: 100000, Currency: "USD"}, Basis: domain.AnnualSalary},
		JurisdictionID: usdJurisdictionID, StartDate: dateIn(2026, 7, 15),
	})
	strategy := &fakeSalaryStrategy{defaultGross: domain.Money{AmountMinor: 100000, Currency: "USD"}}
	svc := fx.build(strategy, defaultPipeline(0, 0, 0))

	run, err := svc.RunPayroll(ctx, period)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	count := 0
	var multiEntry *domain.PayrollEntry
	for i := range run.Entries {
		if run.Entries[i].EmployeeID == "emp-multi" {
			count++
			multiEntry = &run.Entries[i]
		}
	}
	if count != 1 {
		t.Fatalf("expected exactly 1 PayrollEntry for the multi-segment employee, got %d", count)
	}
	if multiEntry.Status != domain.EntrySuccess {
		t.Fatalf("expected Success, got %s (%s)", multiEntry.Status, multiEntry.FailureReason)
	}
	if len(multiEntry.Payslip.Segments) != 2 {
		t.Fatalf("expected 2 segments in the one payslip, got %d", len(multiEntry.Payslip.Segments))
	}
}

// DoD 2 + 5: RetryPayrollRun only reprocesses Failed/Pending entries (Success
// entries are never touched again), and re-acquiring the lock with the same
// runID (simulating resumption after a crash where the lock was never
// released) succeeds.
func TestRetryPayrollRun_OnlyReprocessesFailedAndPending(t *testing.T) {
	period := makePeriod(2026, 7)
	fx := newTestServiceFixture()
	ctx := context.Background()
	runID := "run-crash-1"

	fx.jurisdictionRepo.Save(ctx, ptrJurisdiction(usdJurisdiction()))

	// emp-A already succeeded in a prior attempt -- must not be reprocessed.
	// Deliberately no employment record for emp-A: if RetryPayrollRun
	// mistakenly reprocessed it, findOverlappingCalls would tick up.
	priorPayslip := &domain.Payslip{EmployeeID: "emp-A", Period: period, Net: domain.Money{AmountMinor: 90000, Currency: "USD"}}

	// emp-B previously failed; fixed now (a valid record exists this time).
	fx.employmentRepo.add(domain.EmploymentRecord{
		ID: "er-b", EmployeeID: "emp-B", EmpType: domain.FullTimeSalaried,
		Comp:           domain.Compensation{BaseAmount: domain.Money{AmountMinor: 100000, Currency: "USD"}, Basis: domain.AnnualSalary},
		JurisdictionID: usdJurisdictionID, StartDate: dateIn(2026, 7, 1),
	})
	// emp-C never got a chance to run (Pending, e.g. process crashed first).
	fx.employmentRepo.add(domain.EmploymentRecord{
		ID: "er-c", EmployeeID: "emp-C", EmpType: domain.FullTimeSalaried,
		Comp:           domain.Compensation{BaseAmount: domain.Money{AmountMinor: 100000, Currency: "USD"}, Basis: domain.AnnualSalary},
		JurisdictionID: usdJurisdictionID, StartDate: dateIn(2026, 7, 1),
	})

	run := &domain.PayrollRun{
		ID:     runID,
		Period: period,
		Status: domain.RunInProgress,
		Entries: []domain.PayrollEntry{
			{EmployeeID: "emp-A", Status: domain.EntrySuccess, Payslip: priorPayslip, AttemptCount: 1},
			{EmployeeID: "emp-B", Status: domain.EntryFailed, FailureReason: "boom", AttemptCount: 1},
			{EmployeeID: "emp-C", Status: domain.EntryPending, AttemptCount: 0},
		},
	}
	if err := fx.payrollRepo.SaveRun(ctx, run); err != nil {
		t.Fatalf("failed seeding run: %v", err)
	}
	// Simulate a crash: the lock is still held by this exact runID (nobody
	// released it), the way it would be if the process died mid-run.
	fx.payrollRepo.lockHolder = runID

	strategy := &fakeSalaryStrategy{defaultGross: domain.Money{AmountMinor: 100000, Currency: "USD"}}
	svc := fx.build(strategy, defaultPipeline(0, 0, 0))

	updated, err := svc.RetryPayrollRun(ctx, runID)
	if err != nil {
		t.Fatalf("RetryPayrollRun should re-acquire the same runID's lock cleanly after a crash: %v", err)
	}

	if calls := fx.employmentRepo.findOverlappingCalls["emp-A"]; calls != 0 {
		t.Fatalf("expected emp-A (already Success) to never be reprocessed, but FindOverlapping was called %d times", calls)
	}
	if calls := fx.employmentRepo.findOverlappingCalls["emp-B"]; calls != 1 {
		t.Fatalf("expected emp-B (Failed) to be reprocessed exactly once, got %d calls", calls)
	}
	if calls := fx.employmentRepo.findOverlappingCalls["emp-C"]; calls != 1 {
		t.Fatalf("expected emp-C (Pending) to be reprocessed exactly once, got %d calls", calls)
	}

	aEntry := entryFor(updated, "emp-A")
	if aEntry.Status != domain.EntrySuccess || aEntry.AttemptCount != 1 || aEntry.Payslip != priorPayslip {
		t.Fatalf("expected emp-A entry completely untouched, got %+v", aEntry)
	}
	bEntry := entryFor(updated, "emp-B")
	if bEntry.Status != domain.EntrySuccess || bEntry.AttemptCount != 2 {
		t.Fatalf("expected emp-B to succeed on retry with AttemptCount 2, got %+v", bEntry)
	}
	cEntry := entryFor(updated, "emp-C")
	if cEntry.Status != domain.EntrySuccess || cEntry.AttemptCount != 1 {
		t.Fatalf("expected emp-C to succeed on retry with AttemptCount 1, got %+v", cEntry)
	}

	if updated.Status != domain.RunCompleted {
		t.Fatalf("expected run status Completed once every entry is Success, got %s", updated.Status)
	}
}

func TestRetryPayrollRun_UnknownRunID_ReturnsErrPayrollRunNotFound(t *testing.T) {
	fx := newTestServiceFixture()
	svc := fx.build(&fakeSalaryStrategy{}, defaultPipeline(0, 0, 0))

	_, err := svc.RetryPayrollRun(context.Background(), "does-not-exist")
	if !errors.Is(err, domain.ErrPayrollRunNotFound) {
		t.Fatalf("expected ErrPayrollRunNotFound, got %v", err)
	}
}

func TestGetEntryStatus_UnknownEmployee_ReturnsErrPayrollEntryNotFound(t *testing.T) {
	period := makePeriod(2026, 10)
	fx := newTestServiceFixture()
	ctx := context.Background()
	fx.employeeRepo.Save(ctx, &domain.Employee{ID: "emp-1", Name: "Someone"})
	fx.jurisdictionRepo.Save(ctx, ptrJurisdiction(usdJurisdiction()))
	fx.employmentRepo.add(domain.EmploymentRecord{
		ID: "er-1", EmployeeID: "emp-1", EmpType: domain.FullTimeSalaried,
		Comp:           domain.Compensation{BaseAmount: domain.Money{AmountMinor: 100000, Currency: "USD"}, Basis: domain.AnnualSalary},
		JurisdictionID: usdJurisdictionID, StartDate: dateIn(2026, 10, 1),
	})
	strategy := &fakeSalaryStrategy{defaultGross: domain.Money{AmountMinor: 100000, Currency: "USD"}}
	svc := fx.build(strategy, defaultPipeline(0, 0, 0))

	run, err := svc.RunPayroll(ctx, period)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if _, err := svc.GetEntryStatus(ctx, run.ID, "no-such-employee"); !errors.Is(err, domain.ErrPayrollEntryNotFound) {
		t.Fatalf("expected ErrPayrollEntryNotFound, got %v", err)
	}

	entry, err := svc.GetEntryStatus(ctx, run.ID, "emp-1")
	if err != nil || entry == nil || entry.Status != domain.EntrySuccess {
		t.Fatalf("expected a Success entry for emp-1, got %+v, err=%v", entry, err)
	}
}

func TestGetPayrollRunByPeriod_ReturnsSameRunAsRunPayroll(t *testing.T) {
	period := makePeriod(2026, 11)
	fx := newTestServiceFixture()
	ctx := context.Background()
	svc := fx.build(&fakeSalaryStrategy{}, defaultPipeline(0, 0, 0))

	created, err := svc.RunPayroll(ctx, period)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	byPeriod, err := svc.GetPayrollRunByPeriod(ctx, period)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if byPeriod.ID != created.ID {
		t.Fatalf("expected GetPayrollRunByPeriod to return the same run, got %s vs %s", byPeriod.ID, created.ID)
	}
}

// Direct test of the fake's lock semantics (DoD 5), matching the documented
// PayrollRepository contract this fake stands in for: same runID re-acquires
// cleanly; a different runID is rejected while held.
func TestFakePayrollRepository_AcquireRunLock_SameRunIDTwice_Succeeds(t *testing.T) {
	repo := newFakePayrollRepository()
	ctx := context.Background()
	if err := repo.AcquireRunLock(ctx, "run-x"); err != nil {
		t.Fatalf("first acquire: %v", err)
	}
	if err := repo.AcquireRunLock(ctx, "run-x"); err != nil {
		t.Fatalf("second acquire with the same runID should succeed (crash-recovery re-entry), got %v", err)
	}
	if err := repo.AcquireRunLock(ctx, "run-y"); !errors.Is(err, domain.ErrPayrollRunInProgress) {
		t.Fatalf("expected a different runID to be rejected with ErrPayrollRunInProgress, got %v", err)
	}
}
