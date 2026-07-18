package domain_test

import (
	"errors"
	"testing"

	"payroll_system/internal/domain"
)

func TestReimbursementAddition_Apply(t *testing.T) {
	ctx := baseCtx()
	ctx.Reimbursements = []domain.Reimbursement{
		{ID: "r1", EmployeeID: "emp-1", Amount: usd(15_000), Category: "travel"},
		{ID: "r2", EmployeeID: "emp-1", Amount: usd(5_000), Category: "meals"},
	}

	runningAmount := usd(775_000)
	newAmount, item, err := domain.ReimbursementAddition{}.Apply(runningAmount, ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantTotal := usd(20_000)
	if item.Label != "Reimbursement" || item.Kind != domain.Earning || item.Amount != wantTotal {
		t.Fatalf("got item %+v, want Label=Reimbursement Kind=Earning Amount=%+v", item, wantTotal)
	}
	wantAmount := usd(795_000)
	if newAmount != wantAmount {
		t.Fatalf("got newAmount %+v, want %+v", newAmount, wantAmount)
	}
}

// TestReimbursementAddition_Apply_EmptySlice pins the deliberate choice to
// always emit a "Reimbursement" line item, even at zero, for a consistent
// payslip line item shape (see the comment in additions.go).
func TestReimbursementAddition_Apply_EmptySlice(t *testing.T) {
	ctx := baseCtx()
	ctx.Reimbursements = nil

	runningAmount := usd(775_000)
	newAmount, item, err := domain.ReimbursementAddition{}.Apply(runningAmount, ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if item.Label != "Reimbursement" || item.Kind != domain.Earning || item.Amount != usd(0) {
		t.Fatalf("got item %+v, want zero-value Reimbursement line item to still be emitted", item)
	}
	if newAmount != runningAmount {
		t.Fatalf("got newAmount %+v, want unchanged %+v", newAmount, runningAmount)
	}
}

func TestReimbursementAddition_Apply_CurrencyMismatchPropagates(t *testing.T) {
	ctx := baseCtx()
	ctx.Reimbursements = []domain.Reimbursement{
		{ID: "r1", EmployeeID: "emp-1", Amount: domain.Money{AmountMinor: 1_000, Currency: "INR"}},
	}

	_, _, err := domain.ReimbursementAddition{}.Apply(ctx.Gross, ctx)
	if !errors.Is(err, domain.ErrCurrencyMismatch) {
		t.Fatalf("got err %v, want ErrCurrencyMismatch", err)
	}
}

func TestArrearsAdjustmentAddition_Apply(t *testing.T) {
	ctx := baseCtx()
	ctx.ArrearsAdjustments = []domain.ArrearsAdjustment{
		{ID: "a1", EmployeeID: "emp-1", Amount: usd(10_000), Status: domain.ArrearsPending},
		{ID: "a2", EmployeeID: "emp-1", Amount: usd(5_000), Status: domain.ArrearsPending},
	}

	runningAmount := usd(795_000)
	newAmount, item, err := domain.ArrearsAdjustmentAddition{}.Apply(runningAmount, ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantTotal := usd(15_000)
	if item.Label != "Arrears Adjustment" || item.Kind != domain.Earning || item.Amount != wantTotal {
		t.Fatalf("got item %+v, want Label=Arrears Adjustment Kind=Earning Amount=%+v", item, wantTotal)
	}
	wantAmount := usd(810_000)
	if newAmount != wantAmount {
		t.Fatalf("got newAmount %+v, want %+v", newAmount, wantAmount)
	}

	// This component must not mutate the ArrearsAdjustment records or their
	// Status — that's the PayrollProcessor's job, after a successful run.
	for _, a := range ctx.ArrearsAdjustments {
		if a.Status != domain.ArrearsPending || a.AppliedInRunID != nil {
			t.Fatalf("ArrearsAdjustmentAddition must not mark adjustments applied; got %+v", a)
		}
	}
}

func TestArrearsAdjustmentAddition_Apply_EmptySlice(t *testing.T) {
	ctx := baseCtx()
	ctx.ArrearsAdjustments = nil

	runningAmount := usd(795_000)
	newAmount, item, err := domain.ArrearsAdjustmentAddition{}.Apply(runningAmount, ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if item.Label != "Arrears Adjustment" || item.Kind != domain.Earning || item.Amount != usd(0) {
		t.Fatalf("got item %+v, want zero-value Arrears Adjustment line item to still be emitted", item)
	}
	if newAmount != runningAmount {
		t.Fatalf("got newAmount %+v, want unchanged %+v", newAmount, runningAmount)
	}
}

func TestArrearsAdjustmentAddition_Apply_CurrencyMismatchPropagates(t *testing.T) {
	ctx := baseCtx()
	ctx.ArrearsAdjustments = []domain.ArrearsAdjustment{
		{ID: "a1", EmployeeID: "emp-1", Amount: domain.Money{AmountMinor: 1_000, Currency: "INR"}},
	}

	_, _, err := domain.ArrearsAdjustmentAddition{}.Apply(ctx.Gross, ctx)
	if !errors.Is(err, domain.ErrCurrencyMismatch) {
		t.Fatalf("got err %v, want ErrCurrencyMismatch", err)
	}
}

// fullPipeline assembles the fixed, ordered PayComponentPipeline exactly as
// specified: deductions first (tax, PF, insurance), then additions
// (reimbursement, arrears adjustment).
func fullPipeline() domain.PayComponentPipeline {
	return domain.PayComponentPipeline{
		Components: []domain.PayComponent{
			domain.TaxDeduction{},
			domain.PFDeduction{},
			domain.InsuranceDeduction{},
			domain.ReimbursementAddition{},
			domain.ArrearsAdjustmentAddition{},
		},
	}
}

// TestFullPipeline_OrderedRun is DoD item 1: run the full ordered pipeline
// against a concrete numeric example and assert the exact final net amount
// and the exact 5 line items in order.
//
// Gross = $10,000.00 (1,000,000 minor)
// Tax: 10% of gross      = $1,000.00 (100,000)
// PF: 12% of gross       = $1,200.00 (120,000)
// Insurance: flat        =    $50.00 (5,000)
// Reimbursement          =   $200.00 (20,000)
// Arrears Adjustment     =   $150.00 (15,000)
//
// Net = 1,000,000 - 100,000 - 120,000 - 5,000 + 20,000 + 15,000 = 810,000
func TestFullPipeline_OrderedRun(t *testing.T) {
	ctx := baseCtx()
	ctx.Reimbursements = []domain.Reimbursement{
		{ID: "r1", EmployeeID: "emp-1", Amount: usd(20_000), Category: "travel"},
	}
	ctx.ArrearsAdjustments = []domain.ArrearsAdjustment{
		{ID: "a1", EmployeeID: "emp-1", Amount: usd(15_000), Status: domain.ArrearsPending},
	}

	net, items, err := fullPipeline().Run(ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	wantNet := usd(810_000)
	if net != wantNet {
		t.Fatalf("got net %+v, want %+v", net, wantNet)
	}

	wantItems := []domain.PayslipLineItem{
		{Label: "Tax", Amount: usd(100_000), Kind: domain.Deduction},
		{Label: "Provident Fund", Amount: usd(120_000), Kind: domain.Deduction},
		{Label: "Insurance", Amount: usd(5_000), Kind: domain.Deduction},
		{Label: "Reimbursement", Amount: usd(20_000), Kind: domain.Earning},
		{Label: "Arrears Adjustment", Amount: usd(15_000), Kind: domain.Earning},
	}
	if len(items) != len(wantItems) {
		t.Fatalf("got %d line items, want %d: %+v", len(items), len(wantItems), items)
	}
	for i := range wantItems {
		if items[i] != wantItems[i] {
			t.Fatalf("line item %d: got %+v, want %+v", i, items[i], wantItems[i])
		}
	}
}

// TestFullPipeline_DeductionsIndependentOfAdditions is DoD item 2: changing
// ctx.Reimbursements/ctx.ArrearsAdjustments between two otherwise-identical
// runs must not change the Tax/PF/Insurance line item amounts, because those
// are computed off ctx.Gross (a fixed value), never off the running total
// that additions later modify.
func TestFullPipeline_DeductionsIndependentOfAdditions(t *testing.T) {
	pipeline := fullPipeline()

	ctxNoAdditions := baseCtx()
	// ctx.Reimbursements / ctx.ArrearsAdjustments left nil.

	ctxWithAdditions := baseCtx()
	ctxWithAdditions.Reimbursements = []domain.Reimbursement{
		{ID: "r1", EmployeeID: "emp-1", Amount: usd(500_000), Category: "relocation"},
	}
	ctxWithAdditions.ArrearsAdjustments = []domain.ArrearsAdjustment{
		{ID: "a1", EmployeeID: "emp-1", Amount: usd(300_000), Status: domain.ArrearsPending},
	}

	_, itemsNoAdditions, err := pipeline.Run(ctxNoAdditions)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	_, itemsWithAdditions, err := pipeline.Run(ctxWithAdditions)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Tax, PF, Insurance are indices 0,1,2 in the fixed pipeline order.
	for i, label := range []string{"Tax", "Provident Fund", "Insurance"} {
		a := itemsNoAdditions[i]
		b := itemsWithAdditions[i]
		if a.Label != label || b.Label != label {
			t.Fatalf("expected index %d to be %s, got %s / %s", i, label, a.Label, b.Label)
		}
		if a.Amount != b.Amount {
			t.Fatalf("%s amount changed when additions changed: %+v vs %+v — deductions must be pinned to ctx.Gross", label, a.Amount, b.Amount)
		}
	}

	// Sanity: the additions did in fact differ, and net differs as a result.
	if itemsNoAdditions[3].Amount == itemsWithAdditions[3].Amount {
		t.Fatalf("expected Reimbursement totals to differ between the two runs")
	}
	if itemsNoAdditions[4].Amount == itemsWithAdditions[4].Amount {
		t.Fatalf("expected Arrears Adjustment totals to differ between the two runs")
	}
}

// TestFullPipeline_CurrencyMismatchPropagates is DoD item 3: a currency
// mismatch anywhere in the pipeline (e.g. a Reimbursement denominated in a
// different currency than ctx.Gross) surfaces domain.ErrCurrencyMismatch
// from PayComponentPipeline.Run rather than panicking or silently
// miscalculating.
func TestFullPipeline_CurrencyMismatchPropagates(t *testing.T) {
	ctx := baseCtx()
	ctx.Reimbursements = []domain.Reimbursement{
		{ID: "r1", EmployeeID: "emp-1", Amount: domain.Money{AmountMinor: 1_000, Currency: "INR"}},
	}

	net, items, err := fullPipeline().Run(ctx)
	if !errors.Is(err, domain.ErrCurrencyMismatch) {
		t.Fatalf("got err %v, want ErrCurrencyMismatch", err)
	}
	if net != (domain.Money{}) || items != nil {
		t.Fatalf("expected zero-value results alongside the error, got net=%+v items=%+v", net, items)
	}
}
