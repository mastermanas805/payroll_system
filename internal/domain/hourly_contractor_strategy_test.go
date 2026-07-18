package domain

import (
	"testing"
	"time"
)

func TestHourlyContractorStrategy_NilTimesheet_YieldsZeroGrossNoError(t *testing.T) {
	// No hours submitted for the period (sctx.Timesheet is nil) should be
	// treated as zero hours worked: zero gross pay, no error.
	period := PayPeriod{
		Month: 4,
		Year:  2026,
		Start: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC),
	}
	segment := DateRange{Start: period.Start, End: period.End}

	record := EmploymentRecord{
		ID:             "er-hourly-1",
		EmployeeID:     "contractor-1",
		EmpType:        HourlyContractor,
		JurisdictionID: "jur-us",
		StartDate:      period.Start,
		Comp: Compensation{
			BaseAmount: Money{AmountMinor: 5_000, Currency: "USD"}, // $50.00/hr
			Basis:      HourlyRate,
		},
	}

	sctx := SalaryContext{
		Period:       period,
		Jurisdiction: Jurisdiction{ID: "jur-us", Region: "US", PayoutCurrency: "USD"},
		Rate:         ExchangeRate{FromCurrency: "USD", ToCurrency: "USD", RateMicros: 1_000_000},
		Timesheet:    nil,
	}

	strategy := HourlyContractorStrategy{}
	gross, err := strategy.ComputeGross(record, segment, sctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gross.Amount.AmountMinor != 0 {
		t.Errorf("gross = %d, want 0 for nil timesheet", gross.Amount.AmountMinor)
	}
}

func TestHourlyContractorStrategy_WithTimesheet_YieldsHoursTimesRate(t *testing.T) {
	// 40 hours logged at $50.00/hr should yield exactly $2,000.00, no day
	// proration (hours already reflect actual time worked).
	period := PayPeriod{
		Month: 4,
		Year:  2026,
		Start: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC),
	}
	segment := DateRange{Start: period.Start, End: period.End}

	record := EmploymentRecord{
		ID:             "er-hourly-2",
		EmployeeID:     "contractor-2",
		EmpType:        HourlyContractor,
		JurisdictionID: "jur-us",
		StartDate:      period.Start,
		Comp: Compensation{
			BaseAmount: Money{AmountMinor: 5_000, Currency: "USD"}, // $50.00/hr
			Basis:      HourlyRate,
		},
	}

	sctx := SalaryContext{
		Period:       period,
		Jurisdiction: Jurisdiction{ID: "jur-us", Region: "US", PayoutCurrency: "USD"},
		Rate:         ExchangeRate{FromCurrency: "USD", ToCurrency: "USD", RateMicros: 1_000_000},
		Timesheet:    &Timesheet{EmployeeID: "contractor-2", Period: period, TotalHours: 40},
	}

	strategy := HourlyContractorStrategy{}
	gross, err := strategy.ComputeGross(record, segment, sctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := int64(200_000) // 40 hours * $50.00/hr = $2,000.00
	if gross.Amount.AmountMinor != want {
		t.Errorf("gross = %d, want %d", gross.Amount.AmountMinor, want)
	}
}

func TestHourlyContractorStrategy_CurrencyConversion_USDToINR(t *testing.T) {
	// 40 hours at $50.00/hr = $2,000.00 (USD base), converted to INR at
	// 1 USD = 83 INR (RateMicros = 83,000,000), should yield INR 166,000.00.
	period := PayPeriod{
		Start: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC),
	}
	segment := DateRange{Start: period.Start, End: period.End}

	record := EmploymentRecord{
		EmployeeID: "contractor-3",
		EmpType:    HourlyContractor,
		Comp: Compensation{
			BaseAmount: Money{AmountMinor: 5_000, Currency: "USD"},
			Basis:      HourlyRate,
		},
	}

	sctx := SalaryContext{
		Period:       period,
		Jurisdiction: Jurisdiction{PayoutCurrency: "INR"},
		Rate:         ExchangeRate{FromCurrency: "USD", ToCurrency: "INR", RateMicros: 83_000_000},
		Timesheet:    &Timesheet{EmployeeID: "contractor-3", Period: period, TotalHours: 40},
	}

	strategy := HourlyContractorStrategy{}
	gross, err := strategy.ComputeGross(record, segment, sctx)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := int64(16_600_000) // INR 166,000.00 == $2,000.00 * 83
	if gross.Amount.AmountMinor != want {
		t.Errorf("gross = %d, want %d", gross.Amount.AmountMinor, want)
	}
	if gross.Amount.Currency != "INR" {
		t.Errorf("currency = %s, want INR", gross.Amount.Currency)
	}
}

func TestHourlyContractorStrategy_RejectsMismatchedEmpType(t *testing.T) {
	period := PayPeriod{
		Start: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC),
	}
	segment := DateRange{Start: period.Start, End: period.End}

	record := EmploymentRecord{
		EmployeeID: "contractor-4",
		EmpType:    Intern, // wrong type for this strategy
		Comp: Compensation{
			BaseAmount: Money{AmountMinor: 5_000, Currency: "USD"},
			Basis:      HourlyRate,
		},
	}

	sctx := SalaryContext{
		Period:       period,
		Jurisdiction: Jurisdiction{PayoutCurrency: "USD"},
		Rate:         ExchangeRate{FromCurrency: "USD", ToCurrency: "USD", RateMicros: 1_000_000},
	}

	strategy := HourlyContractorStrategy{}
	_, err := strategy.ComputeGross(record, segment, sctx)
	if err != ErrInvalidCompensation {
		t.Errorf("err = %v, want ErrInvalidCompensation", err)
	}
}

func TestHourlyContractorStrategy_RejectsMismatchedBasis(t *testing.T) {
	period := PayPeriod{
		Start: time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC),
	}
	segment := DateRange{Start: period.Start, End: period.End}

	record := EmploymentRecord{
		EmployeeID: "contractor-5",
		EmpType:    HourlyContractor,
		Comp: Compensation{
			BaseAmount: Money{AmountMinor: 300_000, Currency: "USD"},
			Basis:      Stipend, // wrong basis for this strategy
		},
	}

	sctx := SalaryContext{
		Period:       period,
		Jurisdiction: Jurisdiction{PayoutCurrency: "USD"},
		Rate:         ExchangeRate{FromCurrency: "USD", ToCurrency: "USD", RateMicros: 1_000_000},
	}

	strategy := HourlyContractorStrategy{}
	_, err := strategy.ComputeGross(record, segment, sctx)
	if err != ErrInvalidCompensation {
		t.Errorf("err = %v, want ErrInvalidCompensation", err)
	}
}
