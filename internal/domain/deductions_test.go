package domain_test

import (
	"errors"
	"testing"

	"payroll_system/internal/domain"
)

func usd(minor int64) domain.Money {
	return domain.Money{AmountMinor: minor, Currency: "USD"}
}

func baseJurisdiction() domain.Jurisdiction {
	return domain.Jurisdiction{
		ID:             "jur-us",
		Region:         "US",
		PayoutCurrency: "USD",
		Tax:            domain.TaxRule{Bps: 1000},                 // 10%
		PF:             domain.PFRule{Bps: 1200},                  // 12%
		Insurance:      domain.InsuranceRule{Premium: usd(5_000)}, // $50.00 flat
	}
}

func baseCtx() domain.PayComponentContext {
	return domain.PayComponentContext{
		EmployeeID:   "emp-1",
		Jurisdiction: baseJurisdiction(),
		Gross:        usd(1_000_000), // $10,000.00
	}
}

func TestTaxDeduction_Apply(t *testing.T) {
	ctx := baseCtx()
	newAmount, item, err := domain.TaxDeduction{}.Apply(ctx.Gross, ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantDeduction := usd(100_000) // 10% of 1,000,000
	if item.Label != "Tax" || item.Kind != domain.Deduction || item.Amount != wantDeduction {
		t.Fatalf("got item %+v, want Label=Tax Kind=Deduction Amount=%+v", item, wantDeduction)
	}
	wantAmount := usd(900_000)
	if newAmount != wantAmount {
		t.Fatalf("got newAmount %+v, want %+v", newAmount, wantAmount)
	}
}

func TestPFDeduction_Apply(t *testing.T) {
	ctx := baseCtx()
	newAmount, item, err := domain.PFDeduction{}.Apply(ctx.Gross, ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantDeduction := usd(120_000) // 12% of 1,000,000
	if item.Label != "Provident Fund" || item.Kind != domain.Deduction || item.Amount != wantDeduction {
		t.Fatalf("got item %+v, want Label=Provident Fund Kind=Deduction Amount=%+v", item, wantDeduction)
	}
	wantAmount := usd(880_000)
	if newAmount != wantAmount {
		t.Fatalf("got newAmount %+v, want %+v", newAmount, wantAmount)
	}
}

func TestInsuranceDeduction_Apply(t *testing.T) {
	ctx := baseCtx()
	newAmount, item, err := domain.InsuranceDeduction{}.Apply(ctx.Gross, ctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantDeduction := usd(5_000) // flat premium, not bps-derived
	if item.Label != "Insurance" || item.Kind != domain.Deduction || item.Amount != wantDeduction {
		t.Fatalf("got item %+v, want Label=Insurance Kind=Deduction Amount=%+v", item, wantDeduction)
	}
	wantAmount := usd(995_000)
	if newAmount != wantAmount {
		t.Fatalf("got newAmount %+v, want %+v", newAmount, wantAmount)
	}
}

func TestInsuranceDeduction_Apply_CurrencyMismatchPropagates(t *testing.T) {
	ctx := baseCtx()
	// Insurance premium configured in a different currency than the running
	// amount / gross — a real jurisdiction data-setup bug that must surface,
	// not be swallowed.
	ctx.Jurisdiction.Insurance.Premium = domain.Money{AmountMinor: 5_000, Currency: "INR"}

	_, _, err := domain.InsuranceDeduction{}.Apply(ctx.Gross, ctx)
	if !errors.Is(err, domain.ErrCurrencyMismatch) {
		t.Fatalf("got err %v, want ErrCurrencyMismatch", err)
	}
}

// TestDeductions_ComputeAgainstGrossNotRunningAmount proves that the three
// deduction components compute their amount off ctx.Gross (a fixed value)
// rather than off the `amount` parameter threaded through the pipeline. If
// they computed against the running amount instead, tax/PF would compound —
// this test pins that they don't, by calling Apply with two very different
// running amounts against the *same* ctx.Gross and asserting the resulting
// line item amounts are identical.
func TestDeductions_ComputeAgainstGrossNotRunningAmount(t *testing.T) {
	ctx := baseCtx()

	runningAmountA := ctx.Gross                // 1,000,000 (as if nothing ran before)
	runningAmountB := usd(1_000_000 - 999_000) // 1,000 (as if something else already deducted heavily)

	for _, component := range []domain.PayComponent{
		domain.TaxDeduction{},
		domain.PFDeduction{},
		domain.InsuranceDeduction{},
	} {
		_, itemA, errA := component.Apply(runningAmountA, ctx)
		_, itemB, errB := component.Apply(runningAmountB, ctx)
		if errA != nil || errB != nil {
			t.Fatalf("unexpected errors: %v, %v", errA, errB)
		}
		if itemA.Amount != itemB.Amount {
			t.Fatalf("%s: deduction amount depends on running amount (got %+v vs %+v); it must depend only on ctx.Gross", itemA.Label, itemA.Amount, itemB.Amount)
		}
	}
}
