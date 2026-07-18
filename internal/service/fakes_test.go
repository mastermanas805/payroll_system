package service

// Hand-rolled in-memory fakes of every repository port plus a couple of
// trivial domain.SalaryStrategy / domain.PayComponent implementations, used
// by payroll_processor_test.go, payroll_service_test.go, and
// payslip_service_test.go. None of these touch SQLite -- the concrete
// SalaryStrategy (2b) and PayComponent (2c) implementations don't exist in
// this worktree; only the frozen domain.SalaryStrategy interface and
// domain.PayComponentPipeline type are used here.

import (
	"context"
	"fmt"
	"sort"
	"time"

	"payroll_system/internal/domain"
)

// ---- test helpers ----

func makePeriod(year int, month int) domain.PayPeriod {
	start := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)
	return domain.PayPeriod{Month: month, Year: year, Start: start, End: end}
}

func dateIn(year int, month int, day int) time.Time {
	return time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
}

func timePtr(t time.Time) *time.Time { return &t }

// ---- fakeClock ----

type fakeClock struct {
	now time.Time
}

func (c fakeClock) Now() time.Time { return c.now }

// ---- fakeEmployeeRepository ----

type fakeEmployeeRepository struct {
	employees map[string]domain.Employee
	order     []string
}

func newFakeEmployeeRepository(employees ...domain.Employee) *fakeEmployeeRepository {
	r := &fakeEmployeeRepository{employees: map[string]domain.Employee{}}
	for _, e := range employees {
		r.employees[e.ID] = e
		r.order = append(r.order, e.ID)
	}
	return r
}

func (r *fakeEmployeeRepository) Save(ctx context.Context, employee *domain.Employee) error {
	if _, exists := r.employees[employee.ID]; !exists {
		r.order = append(r.order, employee.ID)
	}
	r.employees[employee.ID] = *employee
	return nil
}

func (r *fakeEmployeeRepository) FindByID(ctx context.Context, employeeID string) (*domain.Employee, error) {
	e, ok := r.employees[employeeID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return &e, nil
}

func (r *fakeEmployeeRepository) FindAll(ctx context.Context) ([]domain.Employee, error) {
	out := make([]domain.Employee, 0, len(r.order))
	for _, id := range r.order {
		out = append(out, r.employees[id])
	}
	return out, nil
}

// ---- fakeEmploymentRecordRepository ----

type fakeEmploymentRecordRepository struct {
	records              map[string][]domain.EmploymentRecord // employeeID -> records
	findOverlappingErr   map[string]error
	findOverlappingCalls map[string]int
}

func newFakeEmploymentRecordRepository() *fakeEmploymentRecordRepository {
	return &fakeEmploymentRecordRepository{
		records:              map[string][]domain.EmploymentRecord{},
		findOverlappingErr:   map[string]error{},
		findOverlappingCalls: map[string]int{},
	}
}

func (r *fakeEmploymentRecordRepository) add(rec domain.EmploymentRecord) {
	r.records[rec.EmployeeID] = append(r.records[rec.EmployeeID], rec)
}

func (r *fakeEmploymentRecordRepository) Save(ctx context.Context, record *domain.EmploymentRecord) error {
	r.records[record.EmployeeID] = append(r.records[record.EmployeeID], *record)
	return nil
}

func (r *fakeEmploymentRecordRepository) Update(ctx context.Context, record *domain.EmploymentRecord) error {
	recs := r.records[record.EmployeeID]
	for i := range recs {
		if recs[i].ID == record.ID {
			recs[i] = *record
			return nil
		}
	}
	return domain.ErrNotFound
}

func (r *fakeEmploymentRecordRepository) FindCurrent(ctx context.Context, employeeID string) (*domain.EmploymentRecord, error) {
	recs := r.records[employeeID]
	for i := range recs {
		if recs[i].IsActive() {
			rec := recs[i]
			return &rec, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (r *fakeEmploymentRecordRepository) FindHistory(ctx context.Context, employeeID string) ([]domain.EmploymentRecord, error) {
	return append([]domain.EmploymentRecord{}, r.records[employeeID]...), nil
}

func (r *fakeEmploymentRecordRepository) FindOverlapping(ctx context.Context, employeeID string, period domain.PayPeriod) ([]domain.EmploymentRecord, error) {
	r.findOverlappingCalls[employeeID]++
	if err, ok := r.findOverlappingErr[employeeID]; ok {
		return nil, err
	}
	var out []domain.EmploymentRecord
	for _, rec := range r.records[employeeID] {
		if rec.Overlaps(period.Start, period.End) {
			out = append(out, rec)
		}
	}
	return out, nil
}

// ---- fakeJurisdictionRepository ----

type fakeJurisdictionRepository struct {
	jurisdictions map[string]domain.Jurisdiction
}

func newFakeJurisdictionRepository(js ...domain.Jurisdiction) *fakeJurisdictionRepository {
	r := &fakeJurisdictionRepository{jurisdictions: map[string]domain.Jurisdiction{}}
	for _, j := range js {
		r.jurisdictions[j.ID] = j
	}
	return r
}

func (r *fakeJurisdictionRepository) Save(ctx context.Context, jurisdiction *domain.Jurisdiction) error {
	r.jurisdictions[jurisdiction.ID] = *jurisdiction
	return nil
}

func (r *fakeJurisdictionRepository) Update(ctx context.Context, jurisdiction *domain.Jurisdiction) error {
	r.jurisdictions[jurisdiction.ID] = *jurisdiction
	return nil
}

func (r *fakeJurisdictionRepository) FindByID(ctx context.Context, jurisdictionID string) (*domain.Jurisdiction, error) {
	j, ok := r.jurisdictions[jurisdictionID]
	if !ok {
		return nil, domain.ErrJurisdictionNotFound
	}
	return &j, nil
}

// ---- fakeExchangeRateRepository ----

type fakeExchangeRateRepository struct {
	rates []domain.ExchangeRate
}

func (r *fakeExchangeRateRepository) Save(ctx context.Context, rate *domain.ExchangeRate) error {
	r.rates = append(r.rates, *rate)
	return nil
}

func (r *fakeExchangeRateRepository) FindRate(ctx context.Context, from, to domain.Currency, asOf time.Time) (*domain.ExchangeRate, error) {
	var best *domain.ExchangeRate
	for i := range r.rates {
		rate := r.rates[i]
		if rate.FromCurrency != from || rate.ToCurrency != to {
			continue
		}
		if rate.EffectiveDate.After(asOf) {
			continue
		}
		if best == nil || rate.EffectiveDate.After(best.EffectiveDate) {
			rateCopy := rate
			best = &rateCopy
		}
	}
	if best == nil {
		return nil, domain.ErrExchangeRateNotFound
	}
	return best, nil
}

// ---- fakeTimesheetRepository ----

type fakeTimesheetRepository struct {
	timesheets map[string]domain.Timesheet
}

func newFakeTimesheetRepository() *fakeTimesheetRepository {
	return &fakeTimesheetRepository{timesheets: map[string]domain.Timesheet{}}
}

func timesheetKey(employeeID string, period domain.PayPeriod) string {
	return employeeID + "|" + period.Key()
}

func (r *fakeTimesheetRepository) Save(ctx context.Context, timesheet *domain.Timesheet) error {
	r.timesheets[timesheetKey(timesheet.EmployeeID, timesheet.Period)] = *timesheet
	return nil
}

func (r *fakeTimesheetRepository) FindByEmployeeAndPeriod(ctx context.Context, employeeID string, period domain.PayPeriod) (*domain.Timesheet, error) {
	t, ok := r.timesheets[timesheetKey(employeeID, period)]
	if !ok {
		return nil, nil
	}
	return &t, nil
}

// ---- fakeReimbursementRepository ----

type fakeReimbursementRepository struct {
	byEmployee map[string][]domain.Reimbursement
}

func newFakeReimbursementRepository() *fakeReimbursementRepository {
	return &fakeReimbursementRepository{byEmployee: map[string][]domain.Reimbursement{}}
}

func (r *fakeReimbursementRepository) Save(ctx context.Context, reimbursement *domain.Reimbursement) error {
	r.byEmployee[reimbursement.EmployeeID] = append(r.byEmployee[reimbursement.EmployeeID], *reimbursement)
	return nil
}

func (r *fakeReimbursementRepository) FindByEmployeeAndPeriod(ctx context.Context, employeeID string, period domain.PayPeriod) ([]domain.Reimbursement, error) {
	var out []domain.Reimbursement
	for _, re := range r.byEmployee[employeeID] {
		if re.Period.Key() == period.Key() {
			out = append(out, re)
		}
	}
	return out, nil
}

// ---- fakeArrearsRepository ----

type fakeArrearsRepository struct {
	byID        map[string]domain.ArrearsAdjustment
	updateCalls int
}

func newFakeArrearsRepository() *fakeArrearsRepository {
	return &fakeArrearsRepository{byID: map[string]domain.ArrearsAdjustment{}}
}

func (r *fakeArrearsRepository) add(a domain.ArrearsAdjustment) {
	r.byID[a.ID] = a
}

func (r *fakeArrearsRepository) Save(ctx context.Context, adjustment *domain.ArrearsAdjustment) error {
	r.byID[adjustment.ID] = *adjustment
	return nil
}

func (r *fakeArrearsRepository) Update(ctx context.Context, adjustment *domain.ArrearsAdjustment) error {
	r.updateCalls++
	r.byID[adjustment.ID] = *adjustment
	return nil
}

func (r *fakeArrearsRepository) FindPendingByEmployee(ctx context.Context, employeeID string) ([]domain.ArrearsAdjustment, error) {
	var out []domain.ArrearsAdjustment
	for _, a := range r.byID {
		if a.EmployeeID == employeeID && a.Status == domain.ArrearsPending {
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// ---- fakePayslipRepository ----

type fakePayslipRepository struct {
	byKey     map[string]domain.Payslip
	saveCalls int
}

func newFakePayslipRepository() *fakePayslipRepository {
	return &fakePayslipRepository{byKey: map[string]domain.Payslip{}}
}

func payslipKey(employeeID string, period domain.PayPeriod) string {
	return employeeID + "|" + period.Key()
}

func (r *fakePayslipRepository) Save(ctx context.Context, payslip *domain.Payslip) error {
	r.saveCalls++
	r.byKey[payslipKey(payslip.EmployeeID, payslip.Period)] = *payslip
	return nil
}

func (r *fakePayslipRepository) FindByEmployeeAndPeriod(ctx context.Context, employeeID string, period domain.PayPeriod) (*domain.Payslip, error) {
	p, ok := r.byKey[payslipKey(employeeID, period)]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return &p, nil
}

func (r *fakePayslipRepository) FindAllByEmployee(ctx context.Context, employeeID string) ([]domain.Payslip, error) {
	var out []domain.Payslip
	for _, p := range r.byKey {
		if p.EmployeeID == employeeID {
			out = append(out, p)
		}
	}
	return out, nil
}

// ---- fakePayrollRepository ----

type fakePayrollRepository struct {
	runs           map[string]*domain.PayrollRun
	byPeriod       map[string]string // period key -> runID
	lockHolder     string            // empty = free
	saveRunCalls   int
	saveEntryCalls int
	acquireCalls   int
}

func newFakePayrollRepository() *fakePayrollRepository {
	return &fakePayrollRepository{
		runs:     map[string]*domain.PayrollRun{},
		byPeriod: map[string]string{},
	}
}

func cloneRun(run *domain.PayrollRun) *domain.PayrollRun {
	c := *run
	c.Entries = append([]domain.PayrollEntry{}, run.Entries...)
	return &c
}

func (r *fakePayrollRepository) SaveRun(ctx context.Context, run *domain.PayrollRun) error {
	r.saveRunCalls++
	r.runs[run.ID] = cloneRun(run)
	r.byPeriod[run.Period.Key()] = run.ID
	return nil
}

func (r *fakePayrollRepository) SaveEntry(ctx context.Context, runID string, entry *domain.PayrollEntry) error {
	r.saveEntryCalls++
	run, ok := r.runs[runID]
	if !ok {
		return domain.ErrPayrollRunNotFound
	}
	for i := range run.Entries {
		if run.Entries[i].EmployeeID == entry.EmployeeID {
			run.Entries[i] = *entry
			return nil
		}
	}
	run.Entries = append(run.Entries, *entry)
	return nil
}

func (r *fakePayrollRepository) LoadRun(ctx context.Context, runID string) (*domain.PayrollRun, error) {
	run, ok := r.runs[runID]
	if !ok {
		return nil, domain.ErrPayrollRunNotFound
	}
	return cloneRun(run), nil
}

func (r *fakePayrollRepository) FindByPeriod(ctx context.Context, period domain.PayPeriod) (*domain.PayrollRun, error) {
	runID, ok := r.byPeriod[period.Key()]
	if !ok {
		return nil, domain.ErrPayrollRunNotFound
	}
	return r.LoadRun(ctx, runID)
}

func (r *fakePayrollRepository) AcquireRunLock(ctx context.Context, runID string) error {
	r.acquireCalls++
	if r.lockHolder == "" || r.lockHolder == runID {
		r.lockHolder = runID
		return nil
	}
	return domain.ErrPayrollRunInProgress
}

func (r *fakePayrollRepository) ReleaseRunLock(ctx context.Context, runID string) error {
	if r.lockHolder == runID {
		r.lockHolder = ""
	}
	return nil
}

func (r *fakePayrollRepository) IsRunLockHeld(ctx context.Context) (bool, error) {
	return r.lockHolder != "", nil
}

// ---- fake domain.SalaryStrategy ----

// fakeSalaryStrategy returns a canned GrossPay (optionally overridden per
// employee, or forced to error per employee) instead of a real 2b strategy
// implementation.
type fakeSalaryStrategy struct {
	defaultGross    domain.Money
	grossByEmployee map[string]domain.Money
	errByEmployee   map[string]error
	calls           int
}

func (s *fakeSalaryStrategy) ComputeGross(record domain.EmploymentRecord, segment domain.DateRange, sctx domain.SalaryContext) (domain.GrossPay, error) {
	s.calls++
	if s.errByEmployee != nil {
		if err, ok := s.errByEmployee[record.EmployeeID]; ok {
			return domain.GrossPay{}, err
		}
	}
	if s.grossByEmployee != nil {
		if g, ok := s.grossByEmployee[record.EmployeeID]; ok {
			return domain.GrossPay{Amount: g}, nil
		}
	}
	return domain.GrossPay{Amount: s.defaultGross}, nil
}

// ---- fake domain.PayComponent implementations ----

// fakeFlatComponent applies a flat delta (positive = addition, negative =
// deduction) to the running amount, standing in for TaxDeduction/PFDeduction/
// InsuranceDeduction (2c, not present in this worktree).
type fakeFlatComponent struct {
	label string
	kind  domain.LineItemKind
	delta int64
	calls int
}

func (c *fakeFlatComponent) Apply(amount domain.Money, ctx domain.PayComponentContext) (domain.Money, domain.PayslipLineItem, error) {
	c.calls++
	newAmount := domain.Money{AmountMinor: amount.AmountMinor + c.delta, Currency: amount.Currency}
	item := domain.PayslipLineItem{Label: c.label, Amount: domain.Money{AmountMinor: c.delta, Currency: amount.Currency}, Kind: c.kind}
	return newAmount, item, nil
}

// fakeReimbursementComponent adds ctx.Reimbursements to the running amount,
// standing in for ReimbursementAddition (2c).
type fakeReimbursementComponent struct {
	calls int
}

func (c *fakeReimbursementComponent) Apply(amount domain.Money, ctx domain.PayComponentContext) (domain.Money, domain.PayslipLineItem, error) {
	c.calls++
	total := int64(0)
	for _, re := range ctx.Reimbursements {
		total += re.Amount.AmountMinor
	}
	newAmount := domain.Money{AmountMinor: amount.AmountMinor + total, Currency: amount.Currency}
	item := domain.PayslipLineItem{Label: "Reimbursement", Amount: domain.Money{AmountMinor: total, Currency: amount.Currency}, Kind: domain.Earning}
	return newAmount, item, nil
}

// fakeArrearsComponent adds ctx.ArrearsAdjustments to the running amount,
// standing in for ArrearsAdjustmentAddition (2c).
type fakeArrearsComponent struct {
	calls int
}

func (c *fakeArrearsComponent) Apply(amount domain.Money, ctx domain.PayComponentContext) (domain.Money, domain.PayslipLineItem, error) {
	c.calls++
	total := int64(0)
	for _, a := range ctx.ArrearsAdjustments {
		total += a.Amount.AmountMinor
	}
	newAmount := domain.Money{AmountMinor: amount.AmountMinor + total, Currency: amount.Currency}
	item := domain.PayslipLineItem{Label: "Arrears", Amount: domain.Money{AmountMinor: total, Currency: amount.Currency}, Kind: domain.Earning}
	return newAmount, item, nil
}

// fakePanicStrategy panics unconditionally, used to prove ProcessEmployee's
// recover() boundary works.
type fakePanicStrategy struct{}

func (fakePanicStrategy) ComputeGross(record domain.EmploymentRecord, segment domain.DateRange, sctx domain.SalaryContext) (domain.GrossPay, error) {
	panic(fmt.Sprintf("simulated panic computing gross for %s", record.EmployeeID))
}

// errFakeSalaryStrategy is a canned error returned by fakeSalaryStrategy.errByEmployee.
var errFakeStrategyFailure = fmt.Errorf("fake: simulated salary strategy failure")

// fakeConvertingStrategy actually applies sctx.Rate (unlike fakeSalaryStrategy's
// canned amount), used to prove the processor resolves and threads a
// non-identity ExchangeRate through to the strategy correctly.
type fakeConvertingStrategy struct{ calls int }

func (s *fakeConvertingStrategy) ComputeGross(record domain.EmploymentRecord, segment domain.DateRange, sctx domain.SalaryContext) (domain.GrossPay, error) {
	s.calls++
	converted := record.Comp.BaseAmount.ConvertUsing(sctx.Rate.RateMicros, sctx.Jurisdiction.PayoutCurrency)
	return domain.GrossPay{Amount: converted}, nil
}

// defaultPipeline builds a small PayComponentPipeline standing in for the
// real 2c deductions/additions: three flat deductions (tax/PF/insurance)
// followed by reimbursement and arrears additions, matching the fixed
// deductions-then-additions order the real pipeline enforces.
func defaultPipeline(taxAmount, pfAmount, insuranceAmount int64) domain.PayComponentPipeline {
	return domain.PayComponentPipeline{Components: []domain.PayComponent{
		&fakeFlatComponent{label: "Tax", kind: domain.Deduction, delta: -taxAmount},
		&fakeFlatComponent{label: "PF", kind: domain.Deduction, delta: -pfAmount},
		&fakeFlatComponent{label: "Insurance", kind: domain.Deduction, delta: -insuranceAmount},
		&fakeReimbursementComponent{},
		&fakeArrearsComponent{},
	}}
}

// singleStrategyMap builds a strategies map pointing every EmployeeType at
// the same fake domain.SalaryStrategy, enough for tests that don't care
// about per-type differences.
func singleStrategyMap(strategy domain.SalaryStrategy) map[domain.EmployeeType]domain.SalaryStrategy {
	return map[domain.EmployeeType]domain.SalaryStrategy{
		domain.FullTimeSalaried: strategy,
		domain.HourlyContractor: strategy,
		domain.Intern:           strategy,
	}
}
