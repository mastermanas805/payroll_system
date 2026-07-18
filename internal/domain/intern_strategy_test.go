package domain

import (
	"testing"
	"time"
)

func TestInternStrategy_FullPeriod_YieldsFullStipend(t *testing.T) {
	// April 2026: a 30-day period. Per-period stipend of $3,000.00
	// (300,000 minor units of USD). A full-period segment should yield the
	// full stipend, unmodified.
	period := PayPeriod{
		Month: 4,
		Year:  2026,
		Start: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC),
	}
	segment := DateRange{Start: period.Start, End: period.End}

	record := EmploymentRecord{
		ID:             "er-intern-1",
		EmployeeID:     "intern-1",
		EmpType:        Intern,
		JurisdictionID: "jur-us",
		StartDate:      period.Start,
		Comp: Compensation{
			BaseAmount: Money{AmountMinor: 300_000, Currency: "USD"},
			Basis:      Stipend,
		},
	}

	sctx := SalaryContext{
		Period:       period,
		Jurisdiction: Jurisdiction{ID: "jur-us", Region: "US", PayoutCurrency: "USD"},
		Rate:         ExchangeRate{FromCurrency: "USD", ToCurrency: "USD", RateMicros: 1_000_000},
	}

	strategy := InternStrategy{}
	gross, err := strategy.ComputeGross(record, segment, sctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := int64(300_000)
	if gross.Amount.AmountMinor != want {
		t.Errorf("gross = %d, want %d (full stipend)", gross.Amount.AmountMinor, want)
	}
}

func TestInternStrategy_MidMonthJoiner_YieldsProratedThird(t *testing.T) {
	// Same 30-day April period, but the intern's EmploymentRecord only
	// covers the last 10 days (a mid-month joiner). segment.Days()/periodDays
	// == 10/30 == 1/3, so gross should be exactly 1/3 of the full stipend —
	// the same mid-month joiner/leaver proration Follow-up as
	// FullTimeSalariedStrategy, applied to a per-period base instead of an
	// annual one.
	period := PayPeriod{
		Month: 4,
		Year:  2026,
		Start: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC),
	}
	segment := DateRange{
		Start: time.Date(2026, 4, 21, 0, 0, 0, 0, time.UTC),
		End:   period.End,
	}
	if segment.Days() != 10 {
		t.Fatalf("test setup error: segment.Days() = %d, want 10", segment.Days())
	}

	record := EmploymentRecord{
		ID:             "er-intern-2",
		EmployeeID:     "intern-2",
		EmpType:        Intern,
		JurisdictionID: "jur-us",
		StartDate:      segment.Start,
		Comp: Compensation{
			BaseAmount: Money{AmountMinor: 300_000, Currency: "USD"},
			Basis:      Stipend,
		},
	}

	sctx := SalaryContext{
		Period:       period,
		Jurisdiction: Jurisdiction{ID: "jur-us", Region: "US", PayoutCurrency: "USD"},
		Rate:         ExchangeRate{FromCurrency: "USD", ToCurrency: "USD", RateMicros: 1_000_000},
	}

	strategy := InternStrategy{}
	gross, err := strategy.ComputeGross(record, segment, sctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 300,000 * 10/30 = 100,000 -> exactly 1/3 of the full stipend.
	want := int64(100_000)
	if gross.Amount.AmountMinor != want {
		t.Errorf("gross = %d, want %d (1/3 of full stipend 300,000)", gross.Amount.AmountMinor, want)
	}
}

func TestInternStrategy_CurrencyConversion_USDToINR(t *testing.T) {
	// Full stipend of $3,000.00 (USD base), converted to INR at
	// 1 USD = 83 INR (RateMicros = 83,000,000), should yield INR 249,000.00.
	period := PayPeriod{
		Start: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC),
	}
	segment := DateRange{Start: period.Start, End: period.End}

	record := EmploymentRecord{
		EmployeeID: "intern-3",
		EmpType:    Intern,
		Comp: Compensation{
			BaseAmount: Money{AmountMinor: 300_000, Currency: "USD"},
			Basis:      Stipend,
		},
	}

	sctx := SalaryContext{
		Period:       period,
		Jurisdiction: Jurisdiction{PayoutCurrency: "INR"},
		Rate:         ExchangeRate{FromCurrency: "USD", ToCurrency: "INR", RateMicros: 83_000_000},
	}

	strategy := InternStrategy{}
	gross, err := strategy.ComputeGross(record, segment, sctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := int64(24_900_000) // INR 249,000.00 == $3,000.00 * 83
	if gross.Amount.AmountMinor != want {
		t.Errorf("gross = %d, want %d", gross.Amount.AmountMinor, want)
	}
	if gross.Amount.Currency != "INR" {
		t.Errorf("currency = %s, want INR", gross.Amount.Currency)
	}
}

func TestInternStrategy_RejectsMismatchedEmpType(t *testing.T) {
	period := PayPeriod{
		Start: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC),
	}
	segment := DateRange{Start: period.Start, End: period.End}

	record := EmploymentRecord{
		EmployeeID: "intern-4",
		EmpType:    FullTimeSalaried, // wrong type for this strategy
		Comp: Compensation{
			BaseAmount: Money{AmountMinor: 300_000, Currency: "USD"},
			Basis:      Stipend,
		},
	}

	sctx := SalaryContext{
		Period:       period,
		Jurisdiction: Jurisdiction{PayoutCurrency: "USD"},
		Rate:         ExchangeRate{FromCurrency: "USD", ToCurrency: "USD", RateMicros: 1_000_000},
	}

	strategy := InternStrategy{}
	_, err := strategy.ComputeGross(record, segment, sctx)
	if err != ErrInvalidCompensation {
		t.Errorf("err = %v, want ErrInvalidCompensation", err)
	}
}

func TestInternStrategy_RejectsMismatchedBasis(t *testing.T) {
	period := PayPeriod{
		Start: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC),
	}
	segment := DateRange{Start: period.Start, End: period.End}

	record := EmploymentRecord{
		EmployeeID: "intern-5",
		EmpType:    Intern,
		Comp: Compensation{
			BaseAmount: Money{AmountMinor: 12_000_000, Currency: "USD"},
			Basis:      AnnualSalary, // wrong basis for this strategy
		},
	}

	sctx := SalaryContext{
		Period:       period,
		Jurisdiction: Jurisdiction{PayoutCurrency: "USD"},
		Rate:         ExchangeRate{FromCurrency: "USD", ToCurrency: "USD", RateMicros: 1_000_000},
	}

	strategy := InternStrategy{}
	_, err := strategy.ComputeGross(record, segment, sctx)
	if err != ErrInvalidCompensation {
		t.Errorf("err = %v, want ErrInvalidCompensation", err)
	}
}
