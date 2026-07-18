package domain

import (
	"testing"
	"time"
)

func TestFullTimeSalariedStrategy_FullPeriod_YieldsMonthlyAmount(t *testing.T) {
	// April 2026: a 30-day period. Annual salary $120,000.00 (12,000,000
	// minor units of USD). A full-period segment (segment.Days() ==
	// periodDays) should yield exactly annualSalary/12 = $10,000.00
	// (1,000,000 minor units) — the golden path.
	period := PayPeriod{
		Month: 4,
		Year:  2026,
		Start: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC),
	}
	segment := DateRange{Start: period.Start, End: period.End}
	if segment.Days() != 30 {
		t.Fatalf("test setup error: segment.Days() = %d, want 30", segment.Days())
	}

	record := EmploymentRecord{
		ID:             "er-1",
		EmployeeID:     "emp-1",
		EmpType:        FullTimeSalaried,
		JurisdictionID: "jur-us",
		StartDate:      period.Start,
		Comp: Compensation{
			BaseAmount: Money{AmountMinor: 12_000_000, Currency: "USD"},
			Basis:      AnnualSalary,
		},
	}

	sctx := SalaryContext{
		Period:       period,
		Jurisdiction: Jurisdiction{ID: "jur-us", Region: "US", PayoutCurrency: "USD"},
		Rate:         ExchangeRate{FromCurrency: "USD", ToCurrency: "USD", RateMicros: 1_000_000},
	}

	strategy := FullTimeSalariedStrategy{}
	gross, err := strategy.ComputeGross(record, segment, sctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := int64(1_000_000) // $10,000.00 == $120,000.00/12
	if gross.Amount.AmountMinor != want {
		t.Errorf("gross = %d, want %d", gross.Amount.AmountMinor, want)
	}
	if gross.Amount.Currency != "USD" {
		t.Errorf("currency = %s, want USD", gross.Amount.Currency)
	}
}

func TestFullTimeSalariedStrategy_MidMonthJoiner_YieldsProratedThird(t *testing.T) {
	// Same 30-day April period, but the employee's EmploymentRecord only
	// covers the last 10 days (a mid-month joiner). segment.Days()/periodDays
	// == 10/30 == 1/3, so gross should be ~1/3 of the full monthly amount
	// computed above ($10,000.00/3 ~= $3,333.33) — the mid-month
	// joiner/leaver proration Follow-up.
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
		ID:             "er-2",
		EmployeeID:     "emp-2",
		EmpType:        FullTimeSalaried,
		JurisdictionID: "jur-us",
		StartDate:      segment.Start,
		Comp: Compensation{
			BaseAmount: Money{AmountMinor: 12_000_000, Currency: "USD"},
			Basis:      AnnualSalary,
		},
	}

	sctx := SalaryContext{
		Period:       period,
		Jurisdiction: Jurisdiction{ID: "jur-us", Region: "US", PayoutCurrency: "USD"},
		Rate:         ExchangeRate{FromCurrency: "USD", ToCurrency: "USD", RateMicros: 1_000_000},
	}

	strategy := FullTimeSalariedStrategy{}
	gross, err := strategy.ComputeGross(record, segment, sctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// annualSalary * segmentDays / (12*periodDays) = 12,000,000 * 10/360
	// = 333,333.33... -> rounds to 333,333, ~1/3 of the 1,000,000 monthly
	// amount from the full-period test.
	want := int64(333_333)
	if gross.Amount.AmountMinor != want {
		t.Errorf("gross = %d, want %d (~1/3 of monthly 1,000,000)", gross.Amount.AmountMinor, want)
	}
}

func TestFullTimeSalariedStrategy_CurrencyConversion_USDToINR(t *testing.T) {
	// Full monthly gross of $10,000.00 (USD base), converted to INR at
	// 1 USD = 83 INR (RateMicros = 83,000,000), should yield INR 830,000.00
	// (83,000,000 minor units of paise).
	period := PayPeriod{
		Start: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC),
	}
	segment := DateRange{Start: period.Start, End: period.End}

	record := EmploymentRecord{
		ID:             "er-3",
		EmployeeID:     "emp-3",
		EmpType:        FullTimeSalaried,
		JurisdictionID: "jur-in",
		StartDate:      period.Start,
		Comp: Compensation{
			BaseAmount: Money{AmountMinor: 12_000_000, Currency: "USD"},
			Basis:      AnnualSalary,
		},
	}

	sctx := SalaryContext{
		Period:       period,
		Jurisdiction: Jurisdiction{ID: "jur-in", Region: "IN", PayoutCurrency: "INR"},
		Rate:         ExchangeRate{FromCurrency: "USD", ToCurrency: "INR", RateMicros: 83_000_000},
	}

	strategy := FullTimeSalariedStrategy{}
	gross, err := strategy.ComputeGross(record, segment, sctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := int64(83_000_000) // INR 830,000.00 == $10,000.00 * 83
	if gross.Amount.AmountMinor != want {
		t.Errorf("gross = %d, want %d", gross.Amount.AmountMinor, want)
	}
	if gross.Amount.Currency != "INR" {
		t.Errorf("currency = %s, want INR", gross.Amount.Currency)
	}
}

func TestFullTimeSalariedStrategy_RejectsMismatchedEmpType(t *testing.T) {
	period := PayPeriod{
		Start: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC),
	}
	segment := DateRange{Start: period.Start, End: period.End}

	record := EmploymentRecord{
		EmployeeID: "emp-4",
		EmpType:    HourlyContractor, // wrong type for this strategy
		Comp: Compensation{
			BaseAmount: Money{AmountMinor: 12_000_000, Currency: "USD"},
			Basis:      AnnualSalary,
		},
	}

	sctx := SalaryContext{
		Period:       period,
		Jurisdiction: Jurisdiction{PayoutCurrency: "USD"},
		Rate:         ExchangeRate{FromCurrency: "USD", ToCurrency: "USD", RateMicros: 1_000_000},
	}

	strategy := FullTimeSalariedStrategy{}
	_, err := strategy.ComputeGross(record, segment, sctx)
	if err != ErrInvalidCompensation {
		t.Errorf("err = %v, want ErrInvalidCompensation", err)
	}
}

func TestFullTimeSalariedStrategy_RejectsMismatchedBasis(t *testing.T) {
	period := PayPeriod{
		Start: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC),
	}
	segment := DateRange{Start: period.Start, End: period.End}

	record := EmploymentRecord{
		EmployeeID: "emp-5",
		EmpType:    FullTimeSalaried,
		Comp: Compensation{
			BaseAmount: Money{AmountMinor: 5_000, Currency: "USD"},
			Basis:      HourlyRate, // wrong basis for this strategy
		},
	}

	sctx := SalaryContext{
		Period:       period,
		Jurisdiction: Jurisdiction{PayoutCurrency: "USD"},
		Rate:         ExchangeRate{FromCurrency: "USD", ToCurrency: "USD", RateMicros: 1_000_000},
	}

	strategy := FullTimeSalariedStrategy{}
	_, err := strategy.ComputeGross(record, segment, sctx)
	if err != ErrInvalidCompensation {
		t.Errorf("err = %v, want ErrInvalidCompensation", err)
	}
}
