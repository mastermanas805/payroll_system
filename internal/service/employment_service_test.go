package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"payroll_system/internal/domain"
)

// ---- shared test doubles ----

type esFakeClock struct {
	now time.Time
}

func (c esFakeClock) Now() time.Time { return c.now }

func utcDate(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// ---- esFakeEmployeeRepository ----

type esFakeEmployeeRepository struct {
	employees map[string]domain.Employee
	saveCalls int
}

func newEsFakeEmployeeRepository() *esFakeEmployeeRepository {
	return &esFakeEmployeeRepository{employees: map[string]domain.Employee{}}
}

func (f *esFakeEmployeeRepository) Save(ctx context.Context, e *domain.Employee) error {
	f.saveCalls++
	f.employees[e.ID] = *e
	return nil
}

func (f *esFakeEmployeeRepository) FindByID(ctx context.Context, employeeID string) (*domain.Employee, error) {
	e, ok := f.employees[employeeID]
	if !ok {
		return nil, nil
	}
	cp := e
	return &cp, nil
}

func (f *esFakeEmployeeRepository) FindAll(ctx context.Context) ([]domain.Employee, error) {
	out := make([]domain.Employee, 0, len(f.employees))
	for _, e := range f.employees {
		out = append(out, e)
	}
	return out, nil
}

func (f *esFakeEmployeeRepository) totalCalls() int { return f.saveCalls }

// ---- esFakeEmploymentRecordRepository ----

type esFakeEmploymentRecordRepository struct {
	records map[string]*domain.EmploymentRecord

	saveCalls           int
	updateCalls         int
	findCurrentCalls    int
	findHistoryCalls    int
	findOverlappingCall int
}

func newEsFakeEmploymentRecordRepository() *esFakeEmploymentRecordRepository {
	return &esFakeEmploymentRecordRepository{records: map[string]*domain.EmploymentRecord{}}
}

func (f *esFakeEmploymentRecordRepository) Save(ctx context.Context, r *domain.EmploymentRecord) error {
	f.saveCalls++
	cp := *r
	f.records[r.ID] = &cp
	return nil
}

func (f *esFakeEmploymentRecordRepository) Update(ctx context.Context, r *domain.EmploymentRecord) error {
	f.updateCalls++
	cp := *r
	f.records[r.ID] = &cp
	return nil
}

func (f *esFakeEmploymentRecordRepository) FindCurrent(ctx context.Context, employeeID string) (*domain.EmploymentRecord, error) {
	f.findCurrentCalls++
	for _, r := range f.records {
		if r.EmployeeID == employeeID && r.IsActive() {
			cp := *r
			return &cp, nil
		}
	}
	return nil, nil
}

func (f *esFakeEmploymentRecordRepository) FindHistory(ctx context.Context, employeeID string) ([]domain.EmploymentRecord, error) {
	f.findHistoryCalls++
	var out []domain.EmploymentRecord
	for _, r := range f.records {
		if r.EmployeeID == employeeID {
			out = append(out, *r)
		}
	}
	return out, nil
}

func (f *esFakeEmploymentRecordRepository) FindOverlapping(ctx context.Context, employeeID string, period domain.PayPeriod) ([]domain.EmploymentRecord, error) {
	f.findOverlappingCall++
	var out []domain.EmploymentRecord
	for _, r := range f.records {
		if r.EmployeeID == employeeID && r.Overlaps(period.Start, period.End) {
			out = append(out, *r)
		}
	}
	return out, nil
}

func (f *esFakeEmploymentRecordRepository) totalCalls() int {
	return f.saveCalls + f.updateCalls + f.findCurrentCalls + f.findHistoryCalls + f.findOverlappingCall
}

// ---- esFakePayrollRepository ----

type esFakePayrollRepository struct {
	lockHeld    bool
	runByPeriod map[string]*domain.PayrollRun

	calls []string
}

func newEsFakePayrollRepository() *esFakePayrollRepository {
	return &esFakePayrollRepository{runByPeriod: map[string]*domain.PayrollRun{}}
}

func (f *esFakePayrollRepository) SaveRun(ctx context.Context, run *domain.PayrollRun) error {
	f.calls = append(f.calls, "SaveRun")
	cp := *run
	f.runByPeriod[run.Period.Key()] = &cp
	return nil
}

func (f *esFakePayrollRepository) SaveEntry(ctx context.Context, runID string, entry *domain.PayrollEntry) error {
	f.calls = append(f.calls, "SaveEntry")
	return nil
}

func (f *esFakePayrollRepository) LoadRun(ctx context.Context, runID string) (*domain.PayrollRun, error) {
	f.calls = append(f.calls, "LoadRun")
	return nil, nil
}

func (f *esFakePayrollRepository) FindByPeriod(ctx context.Context, period domain.PayPeriod) (*domain.PayrollRun, error) {
	f.calls = append(f.calls, "FindByPeriod")
	run, ok := f.runByPeriod[period.Key()]
	if !ok {
		return nil, nil
	}
	return run, nil
}

func (f *esFakePayrollRepository) AcquireRunLock(ctx context.Context, runID string) error {
	f.calls = append(f.calls, "AcquireRunLock")
	return nil
}

func (f *esFakePayrollRepository) ReleaseRunLock(ctx context.Context, runID string) error {
	f.calls = append(f.calls, "ReleaseRunLock")
	return nil
}

func (f *esFakePayrollRepository) IsRunLockHeld(ctx context.Context) (bool, error) {
	f.calls = append(f.calls, "IsRunLockHeld")
	return f.lockHeld, nil
}

// ---- fakeArrearsAdjustmentRepository ----

type fakeArrearsAdjustmentRepository struct {
	saved       []domain.ArrearsAdjustment
	saveCalls   int
	updateCalls int
}

func (f *fakeArrearsAdjustmentRepository) Save(ctx context.Context, a *domain.ArrearsAdjustment) error {
	f.saveCalls++
	f.saved = append(f.saved, *a)
	return nil
}

func (f *fakeArrearsAdjustmentRepository) Update(ctx context.Context, a *domain.ArrearsAdjustment) error {
	f.updateCalls++
	return nil
}

func (f *fakeArrearsAdjustmentRepository) FindPendingByEmployee(ctx context.Context, employeeID string) ([]domain.ArrearsAdjustment, error) {
	var out []domain.ArrearsAdjustment
	for _, a := range f.saved {
		if a.EmployeeID == employeeID && a.Status == domain.ArrearsPending {
			out = append(out, a)
		}
	}
	return out, nil
}

func (f *fakeArrearsAdjustmentRepository) totalCalls() int {
	return f.saveCalls + f.updateCalls
}

// ---- test harness ----

type employmentHarness struct {
	svc       EmploymentService
	employees *esFakeEmployeeRepository
	records   *esFakeEmploymentRecordRepository
	payroll   *esFakePayrollRepository
	arrears   *fakeArrearsAdjustmentRepository
}

func newEmploymentHarness() *employmentHarness {
	employees := newEsFakeEmployeeRepository()
	records := newEsFakeEmploymentRecordRepository()
	payroll := newEsFakePayrollRepository()
	arrears := &fakeArrearsAdjustmentRepository{}
	clk := esFakeClock{now: utcDate(2026, 7, 18)}
	svc := NewEmploymentService(employees, records, payroll, arrears, clk)
	return &employmentHarness{svc: svc, employees: employees, records: records, payroll: payroll, arrears: arrears}
}

func usd(minor int64) domain.Money {
	return domain.Money{AmountMinor: minor, Currency: "USD"}
}

// seedActiveRecord inserts an active EmploymentRecord directly into the fake
// repository (bypassing the service), simulating a prior OnboardEmployee.
func (h *employmentHarness) seedActiveRecord(employeeID string, comp domain.Compensation, jurisdictionID string, start time.Time) *domain.EmploymentRecord {
	record := &domain.EmploymentRecord{
		ID:             "seed-" + employeeID,
		EmployeeID:     employeeID,
		EmpType:        domain.FullTimeSalaried,
		Comp:           comp,
		JurisdictionID: jurisdictionID,
		StartDate:      start,
		EndDate:        nil,
	}
	h.records.records[record.ID] = record
	return record
}

// ---- DoD 1: lock check fails fast, no other repository calls ----

func TestOffboardEmployee_FailsFastWhenRunLockHeld(t *testing.T) {
	h := newEmploymentHarness()
	h.payroll.lockHeld = true

	err := h.svc.OffboardEmployee(context.Background(), "emp-1", utcDate(2026, 7, 20))

	if !errors.Is(err, domain.ErrPayrollRunInProgress) {
		t.Fatalf("expected ErrPayrollRunInProgress, got %v", err)
	}
	if h.records.totalCalls() != 0 {
		t.Fatalf("expected zero EmploymentRecordRepository calls, got %d", h.records.totalCalls())
	}
	if len(h.payroll.calls) != 1 || h.payroll.calls[0] != "IsRunLockHeld" {
		t.Fatalf("expected exactly one IsRunLockHeld call, got %v", h.payroll.calls)
	}
}

func TestReviseCompensation_FailsFastWhenRunLockHeld(t *testing.T) {
	h := newEmploymentHarness()
	h.payroll.lockHeld = true

	rec, err := h.svc.ReviseCompensation(context.Background(), "emp-1", domain.Compensation{BaseAmount: usd(1000), Basis: domain.AnnualSalary}, utcDate(2026, 7, 20))

	if rec != nil {
		t.Fatalf("expected nil record, got %+v", rec)
	}
	if !errors.Is(err, domain.ErrPayrollRunInProgress) {
		t.Fatalf("expected ErrPayrollRunInProgress, got %v", err)
	}
	if h.records.totalCalls() != 0 {
		t.Fatalf("expected zero EmploymentRecordRepository calls, got %d", h.records.totalCalls())
	}
	if h.arrears.totalCalls() != 0 {
		t.Fatalf("expected zero ArrearsAdjustmentRepository calls, got %d", h.arrears.totalCalls())
	}
	if len(h.payroll.calls) != 1 || h.payroll.calls[0] != "IsRunLockHeld" {
		t.Fatalf("expected exactly one IsRunLockHeld call, got %v", h.payroll.calls)
	}
}

func TestRelocateJurisdiction_FailsFastWhenRunLockHeld(t *testing.T) {
	h := newEmploymentHarness()
	h.payroll.lockHeld = true

	rec, err := h.svc.RelocateJurisdiction(context.Background(), "emp-1", "jur-2", utcDate(2026, 7, 20))

	if rec != nil {
		t.Fatalf("expected nil record, got %+v", rec)
	}
	if !errors.Is(err, domain.ErrPayrollRunInProgress) {
		t.Fatalf("expected ErrPayrollRunInProgress, got %v", err)
	}
	if h.records.totalCalls() != 0 {
		t.Fatalf("expected zero EmploymentRecordRepository calls, got %d", h.records.totalCalls())
	}
	if len(h.payroll.calls) != 1 || h.payroll.calls[0] != "IsRunLockHeld" {
		t.Fatalf("expected exactly one IsRunLockHeld call, got %v", h.payroll.calls)
	}
}

func TestOnboardEmployee_FailsFastWhenRunLockHeld(t *testing.T) {
	h := newEmploymentHarness()
	h.payroll.lockHeld = true

	rec, err := h.svc.OnboardEmployee(context.Background(), "emp-1", domain.FullTimeSalaried, domain.Compensation{BaseAmount: usd(1000), Basis: domain.AnnualSalary}, "jur-1", utcDate(2026, 7, 20))

	if rec != nil {
		t.Fatalf("expected nil record, got %+v", rec)
	}
	if !errors.Is(err, domain.ErrPayrollRunInProgress) {
		t.Fatalf("expected ErrPayrollRunInProgress, got %v", err)
	}
	if h.records.totalCalls() != 0 {
		t.Fatalf("expected zero EmploymentRecordRepository calls, got %d", h.records.totalCalls())
	}
	if len(h.payroll.calls) != 1 || h.payroll.calls[0] != "IsRunLockHeld" {
		t.Fatalf("expected exactly one IsRunLockHeld call, got %v", h.payroll.calls)
	}
}

// ---- DoD 2 & 3: ArrearsAdjustment creation on retroactive revision ----

func TestReviseCompensation_CreatesProratedArrearsWhenPeriodRunCompleted(t *testing.T) {
	h := newEmploymentHarness()

	oldComp := domain.Compensation{BaseAmount: usd(100000), Basis: domain.AnnualSalary}
	newComp := domain.Compensation{BaseAmount: usd(130000), Basis: domain.AnnualSalary}
	oldRecord := h.seedActiveRecord("emp-1", oldComp, "jur-1", utcDate(2026, 1, 1))

	period := domain.PayPeriod{
		Month: 7,
		Year:  2026,
		Start: utcDate(2026, 7, 1),
		End:   utcDate(2026, 8, 1),
	}
	h.payroll.runByPeriod[period.Key()] = &domain.PayrollRun{
		ID:     "run-jul",
		Period: period,
		Status: domain.RunCompleted,
	}

	effectiveDate := utcDate(2026, 7, 16)
	newRecord, err := h.svc.ReviseCompensation(context.Background(), "emp-1", newComp, effectiveDate)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if newRecord == nil {
		t.Fatal("expected a new EmploymentRecord")
	}
	if newRecord.Comp != newComp {
		t.Fatalf("expected new record to carry newComp, got %+v", newRecord.Comp)
	}
	if !newRecord.StartDate.Equal(effectiveDate) {
		t.Fatalf("expected new record StartDate == effectiveDate, got %v", newRecord.StartDate)
	}
	if newRecord.EndDate != nil {
		t.Fatalf("expected new record to be active (nil EndDate), got %v", newRecord.EndDate)
	}

	// The OLD record must only have EndDate set; every other field is untouched.
	closedOld, ok := h.records.records[oldRecord.ID]
	if !ok {
		t.Fatal("expected old record still present")
	}
	if closedOld.EndDate == nil || !closedOld.EndDate.Equal(effectiveDate) {
		t.Fatalf("expected old record EndDate == effectiveDate, got %v", closedOld.EndDate)
	}
	if !closedOld.StartDate.Equal(oldRecord.StartDate) {
		t.Fatalf("old record StartDate must be unchanged, got %v", closedOld.StartDate)
	}
	if closedOld.EmpType != oldRecord.EmpType {
		t.Fatalf("old record EmpType must be unchanged, got %v", closedOld.EmpType)
	}
	if closedOld.JurisdictionID != oldRecord.JurisdictionID {
		t.Fatalf("old record JurisdictionID must be unchanged, got %v", closedOld.JurisdictionID)
	}
	if closedOld.Comp != oldComp {
		t.Fatalf("old record Comp must be unchanged, got %+v", closedOld.Comp)
	}

	// Exactly one ArrearsAdjustment, Pending, with the expected prorated amount.
	if len(h.arrears.saved) != 1 {
		t.Fatalf("expected exactly one ArrearsAdjustment, got %d", len(h.arrears.saved))
	}
	adj := h.arrears.saved[0]
	if adj.Status != domain.ArrearsPending {
		t.Fatalf("expected ArrearsPending, got %v", adj.Status)
	}
	if adj.EmployeeID != "emp-1" {
		t.Fatalf("expected EmployeeID emp-1, got %v", adj.EmployeeID)
	}
	if adj.CorrectedRecordID != oldRecord.ID {
		t.Fatalf("expected CorrectedRecordID %v, got %v", oldRecord.ID, adj.CorrectedRecordID)
	}
	if adj.OriginPeriod.Key() != period.Key() {
		t.Fatalf("expected OriginPeriod %v, got %v", period.Key(), adj.OriginPeriod.Key())
	}

	// Amount formula, computed by hand (AnnualSalary basis, so the delta is
	// prorated against 12*periodDays, matching FullTimeSalariedStrategy's
	// own MulFraction(segmentDays, 12*periodDays) convention):
	//   delta = 130000 - 100000 = 30000 (minor units, annual)
	//   periodDays    = Days(2026-07-01, 2026-08-01) = 31
	//   remainingDays = Days(2026-07-16, 2026-08-01) = 16
	//   arrears = round(30000 * 16 / (12*31)) = round(1290.32...) = 1290
	wantAmount := usd(1290)
	if adj.Amount != wantAmount {
		t.Fatalf("expected arrears amount %+v, got %+v", wantAmount, adj.Amount)
	}
}

func TestReviseCompensation_NoArrearsWhenNoRunExistsForPeriod(t *testing.T) {
	h := newEmploymentHarness()
	oldComp := domain.Compensation{BaseAmount: usd(100000), Basis: domain.AnnualSalary}
	newComp := domain.Compensation{BaseAmount: usd(130000), Basis: domain.AnnualSalary}
	h.seedActiveRecord("emp-1", oldComp, "jur-1", utcDate(2026, 1, 1))

	_, err := h.svc.ReviseCompensation(context.Background(), "emp-1", newComp, utcDate(2026, 7, 16))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(h.arrears.saved) != 0 {
		t.Fatalf("expected no ArrearsAdjustment, got %d", len(h.arrears.saved))
	}
}

func TestReviseCompensation_NoArrearsWhenPeriodRunPendingOrInProgress(t *testing.T) {
	for _, status := range []domain.RunStatus{domain.RunPending, domain.RunInProgress, domain.RunPartiallyFailed} {
		t.Run(string(status), func(t *testing.T) {
			h := newEmploymentHarness()
			oldComp := domain.Compensation{BaseAmount: usd(100000), Basis: domain.AnnualSalary}
			newComp := domain.Compensation{BaseAmount: usd(130000), Basis: domain.AnnualSalary}
			h.seedActiveRecord("emp-1", oldComp, "jur-1", utcDate(2026, 1, 1))

			period := domain.PayPeriod{Month: 7, Year: 2026, Start: utcDate(2026, 7, 1), End: utcDate(2026, 8, 1)}
			h.payroll.runByPeriod[period.Key()] = &domain.PayrollRun{ID: "run-jul", Period: period, Status: status}

			_, err := h.svc.ReviseCompensation(context.Background(), "emp-1", newComp, utcDate(2026, 7, 16))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(h.arrears.saved) != 0 {
				t.Fatalf("expected no ArrearsAdjustment for status %v, got %d", status, len(h.arrears.saved))
			}
		})
	}
}

func TestReviseCompensation_CurrencyMismatchSurfaced(t *testing.T) {
	h := newEmploymentHarness()
	oldComp := domain.Compensation{BaseAmount: usd(100000), Basis: domain.AnnualSalary}
	newComp := domain.Compensation{BaseAmount: domain.Money{AmountMinor: 130000, Currency: "INR"}, Basis: domain.AnnualSalary}
	h.seedActiveRecord("emp-1", oldComp, "jur-1", utcDate(2026, 1, 1))

	period := domain.PayPeriod{Month: 7, Year: 2026, Start: utcDate(2026, 7, 1), End: utcDate(2026, 8, 1)}
	h.payroll.runByPeriod[period.Key()] = &domain.PayrollRun{ID: "run-jul", Period: period, Status: domain.RunCompleted}

	_, err := h.svc.ReviseCompensation(context.Background(), "emp-1", newComp, utcDate(2026, 7, 16))
	if !errors.Is(err, domain.ErrCurrencyMismatch) {
		t.Fatalf("expected ErrCurrencyMismatch, got %v", err)
	}
}

// ---- RelocateJurisdiction: no arrears, only JurisdictionID changes ----

func TestRelocateJurisdiction_OnlyJurisdictionChangesNoArrears(t *testing.T) {
	h := newEmploymentHarness()
	comp := domain.Compensation{BaseAmount: usd(100000), Basis: domain.AnnualSalary}
	oldRecord := h.seedActiveRecord("emp-1", comp, "jur-1", utcDate(2026, 1, 1))

	// Even with a Completed run for the period, relocation must not create arrears.
	period := domain.PayPeriod{Month: 7, Year: 2026, Start: utcDate(2026, 7, 1), End: utcDate(2026, 8, 1)}
	h.payroll.runByPeriod[period.Key()] = &domain.PayrollRun{ID: "run-jul", Period: period, Status: domain.RunCompleted}

	effectiveDate := utcDate(2026, 7, 16)
	newRecord, err := h.svc.RelocateJurisdiction(context.Background(), "emp-1", "jur-2", effectiveDate)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if newRecord.JurisdictionID != "jur-2" {
		t.Fatalf("expected new JurisdictionID jur-2, got %v", newRecord.JurisdictionID)
	}
	if newRecord.Comp != comp {
		t.Fatalf("expected Comp unchanged, got %+v", newRecord.Comp)
	}
	if newRecord.EmpType != oldRecord.EmpType {
		t.Fatalf("expected EmpType unchanged, got %v", newRecord.EmpType)
	}
	if len(h.arrears.saved) != 0 {
		t.Fatalf("expected no ArrearsAdjustment from a relocation, got %d", len(h.arrears.saved))
	}

	closedOld := h.records.records[oldRecord.ID]
	if closedOld.EndDate == nil || !closedOld.EndDate.Equal(effectiveDate) {
		t.Fatalf("expected old record closed at effectiveDate, got %v", closedOld.EndDate)
	}
	if closedOld.JurisdictionID != "jur-1" {
		t.Fatalf("old record JurisdictionID must be unchanged, got %v", closedOld.JurisdictionID)
	}
}

// ---- DoD 4: OnboardEmployee is the same code path for first hire and re-onboard ----

func TestOnboardEmployee_SameCodePathForFirstHireAndReOnboard(t *testing.T) {
	h := newEmploymentHarness()
	comp := domain.Compensation{BaseAmount: usd(100000), Basis: domain.AnnualSalary}

	// First hire.
	first, err := h.svc.OnboardEmployee(context.Background(), "emp-1", domain.FullTimeSalaried, comp, "jur-1", utcDate(2026, 1, 1))
	if err != nil {
		t.Fatalf("unexpected error on first hire: %v", err)
	}
	if !first.IsActive() {
		t.Fatal("expected first hire record to be active")
	}

	// Offboard.
	if err := h.svc.OffboardEmployee(context.Background(), "emp-1", utcDate(2026, 6, 1)); err != nil {
		t.Fatalf("unexpected error offboarding: %v", err)
	}

	// Re-onboard: must succeed via the exact same OnboardEmployee call, no
	// special-casing required by the caller.
	second, err := h.svc.OnboardEmployee(context.Background(), "emp-1", domain.HourlyContractor, comp, "jur-2", utcDate(2026, 7, 1))
	if err != nil {
		t.Fatalf("unexpected error on re-onboard: %v", err)
	}
	if !second.IsActive() {
		t.Fatal("expected re-onboarded record to be active")
	}
	if second.ID == first.ID {
		t.Fatal("expected a brand-new record ID for re-onboard")
	}

	current, err := h.svc.GetCurrentEmploymentRecord(context.Background(), "emp-1")
	if err != nil {
		t.Fatalf("unexpected error getting current record: %v", err)
	}
	if current.ID != second.ID {
		t.Fatalf("expected current record to be the re-onboarded one, got %v", current.ID)
	}

	history, err := h.svc.GetEmploymentHistory(context.Background(), "emp-1")
	if err != nil {
		t.Fatalf("unexpected error getting history: %v", err)
	}
	if len(history) != 2 {
		t.Fatalf("expected 2 records in history (closed first hire + active re-onboard), got %d", len(history))
	}
}

// ---- CreateEmployee / GetCurrentEmploymentRecord / GetEmploymentHistory basics ----

func TestCreateEmployee(t *testing.T) {
	h := newEmploymentHarness()
	emp, err := h.svc.CreateEmployee(context.Background(), "Ada Lovelace", domain.ContactInfo{Email: "ada@example.com"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if emp.ID == "" {
		t.Fatal("expected a generated ID")
	}
	if emp.Name != "Ada Lovelace" {
		t.Fatalf("expected name to be set, got %v", emp.Name)
	}
	if h.employees.saveCalls != 1 {
		t.Fatalf("expected exactly one Save call, got %d", h.employees.saveCalls)
	}
}

func TestGetCurrentEmploymentRecord_NotFound(t *testing.T) {
	h := newEmploymentHarness()
	_, err := h.svc.GetCurrentEmploymentRecord(context.Background(), "no-such-employee")
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestGetEmploymentHistory_NotFound(t *testing.T) {
	h := newEmploymentHarness()
	_, err := h.svc.GetEmploymentHistory(context.Background(), "no-such-employee")
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestOffboardEmployee_NoActiveEmployment(t *testing.T) {
	h := newEmploymentHarness()
	err := h.svc.OffboardEmployee(context.Background(), "no-such-employee", utcDate(2026, 7, 1))
	if !errors.Is(err, domain.ErrNoActiveEmployment) {
		t.Fatalf("expected ErrNoActiveEmployment, got %v", err)
	}
}
