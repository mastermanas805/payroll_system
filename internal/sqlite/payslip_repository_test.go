package sqlite

import (
	"context"
	"errors"
	"testing"

	"payroll_system/internal/domain"
)

func TestPayslipRepository_SaveAndFindByEmployeeAndPeriod(t *testing.T) {
	db := newTestDB(t)
	repo := NewPayslipRepository(db, NewTxManager(db))
	ctx := context.Background()

	period := periodFromYearMonth(2026, 7)
	payslip := samplePayslip("emp-9", period, 100000)
	if err := repo.Save(ctx, payslip); err != nil {
		t.Fatalf("Save: %v", err)
	}

	found, err := repo.FindByEmployeeAndPeriod(ctx, "emp-9", period)
	if err != nil {
		t.Fatalf("FindByEmployeeAndPeriod: %v", err)
	}
	if found.Net != payslip.Net {
		t.Fatalf("net mismatch: got %+v want %+v", found.Net, payslip.Net)
	}
	if len(found.Segments) != 1 {
		t.Fatalf("expected 1 segment, got %d", len(found.Segments))
	}
	if len(found.Segments[0].LineItems) != 3 {
		t.Fatalf("expected 3 line items, got %d", len(found.Segments[0].LineItems))
	}
}

func TestPayslipRepository_Save_ReplacesOnRepeatedSave(t *testing.T) {
	db := newTestDB(t)
	repo := NewPayslipRepository(db, NewTxManager(db))
	ctx := context.Background()

	period := periodFromYearMonth(2026, 7)
	if err := repo.Save(ctx, samplePayslip("emp-9", period, 100000)); err != nil {
		t.Fatalf("Save #1: %v", err)
	}
	// Re-saving the same employee+period must replace, not duplicate.
	if err := repo.Save(ctx, samplePayslip("emp-9", period, 250000)); err != nil {
		t.Fatalf("Save #2: %v", err)
	}

	found, err := repo.FindByEmployeeAndPeriod(ctx, "emp-9", period)
	if err != nil {
		t.Fatalf("FindByEmployeeAndPeriod: %v", err)
	}
	if found.Net.AmountMinor != 250000 {
		t.Fatalf("expected the second Save to win, got net=%d", found.Net.AmountMinor)
	}
	if len(found.Segments) != 1 {
		t.Fatalf("expected exactly 1 segment after the repeat Save replaced it, got %d", len(found.Segments))
	}
}

func TestPayslipRepository_FindByEmployeeAndPeriod_NotFound(t *testing.T) {
	db := newTestDB(t)
	repo := NewPayslipRepository(db, NewTxManager(db))
	ctx := context.Background()

	if _, err := repo.FindByEmployeeAndPeriod(ctx, "nobody", periodFromYearMonth(2026, 1)); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestPayslipRepository_FindAllByEmployee(t *testing.T) {
	db := newTestDB(t)
	repo := NewPayslipRepository(db, NewTxManager(db))
	ctx := context.Background()

	p1 := periodFromYearMonth(2026, 6)
	p2 := periodFromYearMonth(2026, 7)
	if err := repo.Save(ctx, samplePayslip("emp-10", p1, 100000)); err != nil {
		t.Fatalf("save p1: %v", err)
	}
	if err := repo.Save(ctx, samplePayslip("emp-10", p2, 200000)); err != nil {
		t.Fatalf("save p2: %v", err)
	}
	// A different employee's payslip must not leak into emp-10's results.
	if err := repo.Save(ctx, samplePayslip("emp-11", p1, 999)); err != nil {
		t.Fatalf("save other employee: %v", err)
	}

	all, err := repo.FindAllByEmployee(ctx, "emp-10")
	if err != nil {
		t.Fatalf("FindAllByEmployee: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("expected 2 payslips for emp-10, got %d", len(all))
	}
	if all[0].Period.Month != 6 || all[1].Period.Month != 7 {
		t.Fatalf("expected results ordered by period, got months %d then %d", all[0].Period.Month, all[1].Period.Month)
	}
	for _, ps := range all {
		if ps.EmployeeID != "emp-10" {
			t.Fatalf("leaked another employee's payslip: %+v", ps)
		}
	}
}

func TestPayslipRepository_FindAllByEmployee_Empty(t *testing.T) {
	db := newTestDB(t)
	repo := NewPayslipRepository(db, NewTxManager(db))
	ctx := context.Background()

	all, err := repo.FindAllByEmployee(ctx, "nobody")
	if err != nil {
		t.Fatalf("FindAllByEmployee: %v", err)
	}
	if len(all) != 0 {
		t.Fatalf("expected an empty slice, got %d entries", len(all))
	}
}
