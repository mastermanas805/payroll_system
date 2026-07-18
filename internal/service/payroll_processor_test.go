package service

import (
	"errors"
	"strings"
	"testing"
	"time"

	"payroll_system/internal/domain"
)

// testProcessorFixture bundles the fakes a PayrollProcessor test typically
// needs, with sensible defaults callers can override before building the
// processor via build().
type testProcessorFixture struct {
	employmentRepo    *fakeEmploymentRecordRepository
	jurisdictionRepo  *fakeJurisdictionRepository
	exchangeRateRepo  *fakeExchangeRateRepository
	timesheetRepo     *fakeTimesheetRepository
	reimbursementRepo *fakeReimbursementRepository
	arrearsRepo       *fakeArrearsRepository
	payslipRepo       *fakePayslipRepository
	now               time.Time
}

func newTestProcessorFixture() *testProcessorFixture {
	return &testProcessorFixture{
		employmentRepo:    newFakeEmploymentRecordRepository(),
		jurisdictionRepo:  newFakeJurisdictionRepository(),
		exchangeRateRepo:  &fakeExchangeRateRepository{},
		timesheetRepo:     newFakeTimesheetRepository(),
		reimbursementRepo: newFakeReimbursementRepository(),
		arrearsRepo:       newFakeArrearsRepository(),
		payslipRepo:       newFakePayslipRepository(),
		now:               dateIn(2026, 7, 31),
	}
}

func (f *testProcessorFixture) build(strategy domain.SalaryStrategy, pipeline domain.PayComponentPipeline) *PayrollProcessor {
	return NewPayrollProcessor(
		newFakeEmployeeRepository(),
		f.employmentRepo,
		f.jurisdictionRepo,
		f.exchangeRateRepo,
		f.timesheetRepo,
		f.reimbursementRepo,
		f.arrearsRepo,
		newFakePayrollRepository(),
		f.payslipRepo,
		singleStrategyMap(strategy),
		pipeline,
		fakeClock{now: f.now},
		func() string { return "unused-id" },
	)
}

const usdJurisdictionID = "jur-us"

func usdJurisdiction() domain.Jurisdiction {
	return domain.Jurisdiction{
		ID:             usdJurisdictionID,
		Region:         "US",
		PayoutCurrency: "USD",
		Tax:            domain.TaxRule{Bps: 1000},
		PF:             domain.PFRule{Bps: 500},
		Insurance:      domain.InsuranceRule{Premium: domain.Money{AmountMinor: 5000, Currency: "USD"}},
	}
}

func TestProcessEmployee_NoOverlappingRecords_ReturnsNilNil(t *testing.T) {
	period := makePeriod(2026, 7)
	fx := newTestProcessorFixture()
	strategy := &fakeSalaryStrategy{defaultGross: domain.Money{AmountMinor: 100000, Currency: "USD"}}
	proc := fx.build(strategy, defaultPipeline(0, 0, 0))

	payslip, err := proc.ProcessEmployee(t.Context(), "run-1", "emp-none", period)
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if payslip != nil {
		t.Fatalf("expected nil payslip when no employment overlaps the period, got %+v", payslip)
	}
	if strategy.calls != 0 {
		t.Fatalf("expected strategy never invoked when no records overlap, got %d calls", strategy.calls)
	}
}

func TestProcessEmployee_SingleSegment_Success(t *testing.T) {
	period := makePeriod(2026, 7)
	fx := newTestProcessorFixture()
	fx.jurisdictionRepo.Save(nil, ptrJurisdiction(usdJurisdiction()))
	fx.employmentRepo.add(domain.EmploymentRecord{
		ID:             "er-1",
		EmployeeID:     "emp-1",
		EmpType:        domain.FullTimeSalaried,
		Comp:           domain.Compensation{BaseAmount: domain.Money{AmountMinor: 500000, Currency: "USD"}, Basis: domain.AnnualSalary},
		JurisdictionID: usdJurisdictionID,
		StartDate:      dateIn(2026, 7, 1),
		EndDate:        nil,
	})
	fx.reimbursementRepo.Save(nil, &domain.Reimbursement{ID: "r1", EmployeeID: "emp-1", Amount: domain.Money{AmountMinor: 100000, Currency: "USD"}, Category: "Travel", Period: period})
	fx.arrearsRepo.add(domain.ArrearsAdjustment{ID: "a1", EmployeeID: "emp-1", Amount: domain.Money{AmountMinor: 20000, Currency: "USD"}, Status: domain.ArrearsPending})

	strategy := &fakeSalaryStrategy{defaultGross: domain.Money{AmountMinor: 500000, Currency: "USD"}}
	pipeline := defaultPipeline(50000, 20000, 10000)
	proc := fx.build(strategy, pipeline)

	payslip, err := proc.ProcessEmployee(t.Context(), "run-1", "emp-1", period)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if payslip == nil {
		t.Fatalf("expected a payslip")
	}
	if len(payslip.Segments) != 1 {
		t.Fatalf("expected 1 segment, got %d", len(payslip.Segments))
	}
	seg := payslip.Segments[0]
	// gross 500000 - 50000 - 20000 - 10000 + 100000 (reimbursement) + 20000 (arrears) = 540000
	wantNet := int64(540000)
	if seg.SegmentNet.AmountMinor != wantNet {
		t.Fatalf("segment net = %d, want %d", seg.SegmentNet.AmountMinor, wantNet)
	}
	if payslip.Net.AmountMinor != wantNet {
		t.Fatalf("payslip net = %d, want %d", payslip.Net.AmountMinor, wantNet)
	}
	if seg.BaseCurrency != "USD" || seg.PayoutCurrency != "USD" {
		t.Fatalf("unexpected currencies: base=%s payout=%s", seg.BaseCurrency, seg.PayoutCurrency)
	}
	if seg.AppliedRate != 1.0 {
		t.Fatalf("expected identity AppliedRate 1.0 for same-currency comp/payout, got %f", seg.AppliedRate)
	}
	if len(seg.LineItems) != 5 {
		t.Fatalf("expected 5 line items, got %d", len(seg.LineItems))
	}

	// PayslipRepository is the read-after-write source for PayslipService.
	if fx.payslipRepo.saveCalls != 1 {
		t.Fatalf("expected payslip saved exactly once, got %d saves", fx.payslipRepo.saveCalls)
	}

	// Arrears actually included must be marked Applied with AppliedInRunID set.
	if fx.arrearsRepo.updateCalls != 1 {
		t.Fatalf("expected exactly 1 arrears Update call, got %d", fx.arrearsRepo.updateCalls)
	}
	updated := fx.arrearsRepo.byID["a1"]
	if updated.Status != domain.ArrearsApplied {
		t.Fatalf("expected arrears status Applied, got %s", updated.Status)
	}
	if updated.AppliedInRunID == nil || *updated.AppliedInRunID != "run-1" {
		t.Fatalf("expected AppliedInRunID = run-1, got %v", updated.AppliedInRunID)
	}
}

func TestProcessEmployee_MultiSegment_ReimbursementsAndArrearsOnlyOnLastSegment(t *testing.T) {
	period := makePeriod(2026, 7)
	fx := newTestProcessorFixture()
	fx.jurisdictionRepo.Save(nil, ptrJurisdiction(usdJurisdiction()))

	// Offboarded on the 10th, re-onboarded on the 15th -- two overlapping
	// EmploymentRecords for the same employee in the same period.
	fx.employmentRepo.add(domain.EmploymentRecord{
		ID:             "er-2a",
		EmployeeID:     "emp-2",
		EmpType:        domain.FullTimeSalaried,
		Comp:           domain.Compensation{BaseAmount: domain.Money{AmountMinor: 300000, Currency: "USD"}, Basis: domain.AnnualSalary},
		JurisdictionID: usdJurisdictionID,
		StartDate:      dateIn(2026, 7, 1),
		EndDate:        timePtr(dateIn(2026, 7, 10)),
	})
	fx.employmentRepo.add(domain.EmploymentRecord{
		ID:             "er-2b",
		EmployeeID:     "emp-2",
		EmpType:        domain.FullTimeSalaried,
		Comp:           domain.Compensation{BaseAmount: domain.Money{AmountMinor: 300000, Currency: "USD"}, Basis: domain.AnnualSalary},
		JurisdictionID: usdJurisdictionID,
		StartDate:      dateIn(2026, 7, 15),
		EndDate:        nil,
	})
	fx.reimbursementRepo.Save(nil, &domain.Reimbursement{ID: "r2", EmployeeID: "emp-2", Amount: domain.Money{AmountMinor: 100000, Currency: "USD"}, Category: "Travel", Period: period})
	fx.arrearsRepo.add(domain.ArrearsAdjustment{ID: "a2", EmployeeID: "emp-2", Amount: domain.Money{AmountMinor: 20000, Currency: "USD"}, Status: domain.ArrearsPending})

	strategy := &fakeSalaryStrategy{defaultGross: domain.Money{AmountMinor: 100000, Currency: "USD"}}
	pipeline := defaultPipeline(0, 0, 0)
	proc := fx.build(strategy, pipeline)

	payslip, err := proc.ProcessEmployee(t.Context(), "run-2", "emp-2", period)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if payslip == nil {
		t.Fatalf("expected a payslip")
	}
	if len(payslip.Segments) != 2 {
		t.Fatalf("expected 2 segments (one payslip, two segments), got %d", len(payslip.Segments))
	}
	if payslip.Segments[0].EmploymentRecordID != "er-2a" || payslip.Segments[1].EmploymentRecordID != "er-2b" {
		t.Fatalf("expected segments ordered by StartDate ascending, got %s then %s",
			payslip.Segments[0].EmploymentRecordID, payslip.Segments[1].EmploymentRecordID)
	}

	firstSegReimbursement := findLineItem(payslip.Segments[0].LineItems, "Reimbursement")
	firstSegArrears := findLineItem(payslip.Segments[0].LineItems, "Arrears")
	if firstSegReimbursement.Amount.AmountMinor != 0 {
		t.Fatalf("expected no reimbursement amount on the non-last segment, got %d", firstSegReimbursement.Amount.AmountMinor)
	}
	if firstSegArrears.Amount.AmountMinor != 0 {
		t.Fatalf("expected no arrears amount on the non-last segment, got %d", firstSegArrears.Amount.AmountMinor)
	}

	lastSegReimbursement := findLineItem(payslip.Segments[1].LineItems, "Reimbursement")
	lastSegArrears := findLineItem(payslip.Segments[1].LineItems, "Arrears")
	if lastSegReimbursement.Amount.AmountMinor != 100000 {
		t.Fatalf("expected reimbursement amount 100000 on the last (latest StartDate) segment, got %d", lastSegReimbursement.Amount.AmountMinor)
	}
	if lastSegArrears.Amount.AmountMinor != 20000 {
		t.Fatalf("expected arrears amount 20000 on the last (latest StartDate) segment, got %d", lastSegArrears.Amount.AmountMinor)
	}

	// Arrears must be marked applied exactly once (not once per segment).
	if fx.arrearsRepo.updateCalls != 1 {
		t.Fatalf("expected exactly 1 arrears Update call across both segments, got %d", fx.arrearsRepo.updateCalls)
	}

	// Only one payslip produced (one Save call), regardless of segment count.
	if fx.payslipRepo.saveCalls != 1 {
		t.Fatalf("expected exactly 1 payslip saved, got %d", fx.payslipRepo.saveCalls)
	}
}

func TestProcessEmployee_JurisdictionNotFound_ReturnsError(t *testing.T) {
	period := makePeriod(2026, 7)
	fx := newTestProcessorFixture()
	// Deliberately do not Save any jurisdiction.
	fx.employmentRepo.add(domain.EmploymentRecord{
		ID:             "er-3",
		EmployeeID:     "emp-3",
		EmpType:        domain.FullTimeSalaried,
		Comp:           domain.Compensation{BaseAmount: domain.Money{AmountMinor: 100000, Currency: "USD"}, Basis: domain.AnnualSalary},
		JurisdictionID: "does-not-exist",
		StartDate:      dateIn(2026, 7, 1),
	})
	strategy := &fakeSalaryStrategy{defaultGross: domain.Money{AmountMinor: 100000, Currency: "USD"}}
	proc := fx.build(strategy, defaultPipeline(0, 0, 0))

	payslip, err := proc.ProcessEmployee(t.Context(), "run-1", "emp-3", period)
	if err == nil {
		t.Fatalf("expected an error when jurisdiction can't be resolved")
	}
	if payslip != nil {
		t.Fatalf("expected nil payslip on error")
	}
	if !errors.Is(err, domain.ErrJurisdictionNotFound) {
		t.Fatalf("expected error to wrap ErrJurisdictionNotFound, got %v", err)
	}
}

func TestProcessEmployee_PanicIsRecovered(t *testing.T) {
	period := makePeriod(2026, 7)
	fx := newTestProcessorFixture()
	fx.jurisdictionRepo.Save(nil, ptrJurisdiction(usdJurisdiction()))
	fx.employmentRepo.add(domain.EmploymentRecord{
		ID:             "er-4",
		EmployeeID:     "emp-4",
		EmpType:        domain.FullTimeSalaried,
		Comp:           domain.Compensation{BaseAmount: domain.Money{AmountMinor: 100000, Currency: "USD"}, Basis: domain.AnnualSalary},
		JurisdictionID: usdJurisdictionID,
		StartDate:      dateIn(2026, 7, 1),
	})
	proc := fx.build(fakePanicStrategy{}, defaultPipeline(0, 0, 0))

	payslip, err := proc.ProcessEmployee(t.Context(), "run-1", "emp-4", period)
	if err == nil {
		t.Fatalf("expected panic to surface as an error, not escape")
	}
	if payslip != nil {
		t.Fatalf("expected nil payslip when the strategy panics")
	}
	if !strings.Contains(err.Error(), "panic") {
		t.Fatalf("expected error to mention panic, got %v", err)
	}
}

func TestProcessEmployee_NonIdentityExchangeRate_IsResolvedAndApplied(t *testing.T) {
	period := makePeriod(2026, 7)
	fx := newTestProcessorFixture()
	fx.jurisdictionRepo.Save(nil, ptrJurisdiction(usdJurisdiction()))
	fx.exchangeRateRepo.rates = append(fx.exchangeRateRepo.rates, domain.ExchangeRate{
		ID: "rate-1", FromCurrency: "INR", ToCurrency: "USD", RateMicros: 12000, EffectiveDate: dateIn(2026, 1, 1),
	})
	fx.employmentRepo.add(domain.EmploymentRecord{
		ID:             "er-5",
		EmployeeID:     "emp-5",
		EmpType:        domain.FullTimeSalaried,
		Comp:           domain.Compensation{BaseAmount: domain.Money{AmountMinor: 100000, Currency: "INR"}, Basis: domain.AnnualSalary},
		JurisdictionID: usdJurisdictionID,
		StartDate:      dateIn(2026, 7, 1),
	})
	proc := fx.build(&fakeConvertingStrategy{}, defaultPipeline(0, 0, 0))

	payslip, err := proc.ProcessEmployee(t.Context(), "run-1", "emp-5", period)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	seg := payslip.Segments[0]
	// 100000 minor INR * 12000 micros / 1e6 = 1200 minor USD.
	if seg.Gross.AmountMinor != 1200 || seg.Gross.Currency != "USD" {
		t.Fatalf("expected gross converted to 1200 USD minor units, got %d %s", seg.Gross.AmountMinor, seg.Gross.Currency)
	}
	if seg.BaseCurrency != "INR" || seg.PayoutCurrency != "USD" {
		t.Fatalf("unexpected currencies: base=%s payout=%s", seg.BaseCurrency, seg.PayoutCurrency)
	}
	if diff := seg.AppliedRate - 0.012; diff > 1e-9 || diff < -1e-9 {
		t.Fatalf("expected AppliedRate ~0.012, got %f", seg.AppliedRate)
	}
}

func findLineItem(items []domain.PayslipLineItem, label string) domain.PayslipLineItem {
	for _, item := range items {
		if item.Label == label {
			return item
		}
	}
	return domain.PayslipLineItem{}
}

func ptrJurisdiction(j domain.Jurisdiction) *domain.Jurisdiction { return &j }
