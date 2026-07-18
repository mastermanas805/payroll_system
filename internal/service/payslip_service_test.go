package service

import (
	"context"
	"errors"
	"testing"

	"payroll_system/internal/domain"
)

func TestPayslipService_GetPayslip_ReturnsSavedPayslip(t *testing.T) {
	ctx := context.Background()
	period := makePeriod(2026, 7)
	repo := newFakePayslipRepository()
	want := &domain.Payslip{EmployeeID: "emp-1", Period: period, Net: domain.Money{AmountMinor: 42, Currency: "USD"}}
	if err := repo.Save(ctx, want); err != nil {
		t.Fatalf("seed save failed: %v", err)
	}

	svc := NewPayslipService(repo)
	got, err := svc.GetPayslip(ctx, "emp-1", period)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Net.AmountMinor != 42 {
		t.Fatalf("expected net 42, got %d", got.Net.AmountMinor)
	}
}

func TestPayslipService_GetPayslip_NotFound(t *testing.T) {
	ctx := context.Background()
	period := makePeriod(2026, 7)
	repo := newFakePayslipRepository()
	svc := NewPayslipService(repo)

	_, err := svc.GetPayslip(ctx, "no-such-employee", period)
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestPayslipService_ListPayslips_ReturnsAllForEmployee(t *testing.T) {
	ctx := context.Background()
	repo := newFakePayslipRepository()
	repo.Save(ctx, &domain.Payslip{EmployeeID: "emp-1", Period: makePeriod(2026, 6)})
	repo.Save(ctx, &domain.Payslip{EmployeeID: "emp-1", Period: makePeriod(2026, 7)})
	repo.Save(ctx, &domain.Payslip{EmployeeID: "emp-2", Period: makePeriod(2026, 7)})

	svc := NewPayslipService(repo)
	got, err := svc.ListPayslips(ctx, "emp-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 payslips for emp-1, got %d", len(got))
	}
}
