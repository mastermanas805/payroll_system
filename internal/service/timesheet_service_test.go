package service

import (
	"context"
	"errors"
	"testing"

	"payroll_system/internal/domain"
)

// esFakeTimesheetRepository models the "Save is an upsert" contract from the
// TimesheetRepository doc comment: a second Save for the same
// employee+period key replaces the first rather than adding a new row.
type esFakeTimesheetRepository struct {
	byKey     map[string]*domain.Timesheet
	saveCalls int
}

func newEsFakeTimesheetRepository() *esFakeTimesheetRepository {
	return &esFakeTimesheetRepository{byKey: map[string]*domain.Timesheet{}}
}

func esTimesheetKey(employeeID string, period domain.PayPeriod) string {
	return employeeID + "|" + period.Key()
}

func (f *esFakeTimesheetRepository) Save(ctx context.Context, ts *domain.Timesheet) error {
	f.saveCalls++
	cp := *ts
	f.byKey[esTimesheetKey(ts.EmployeeID, ts.Period)] = &cp
	return nil
}

func (f *esFakeTimesheetRepository) FindByEmployeeAndPeriod(ctx context.Context, employeeID string, period domain.PayPeriod) (*domain.Timesheet, error) {
	ts, ok := f.byKey[esTimesheetKey(employeeID, period)]
	if !ok {
		return nil, nil
	}
	cp := *ts
	return &cp, nil
}

func TestSubmitHours_BuildsAndSavesTimesheet(t *testing.T) {
	timesheets := newEsFakeTimesheetRepository()
	clk := esFakeClock{now: utcDate(2026, 7, 18)}
	svc := NewTimesheetService(timesheets, clk)

	period := domain.PayPeriod{Month: 7, Year: 2026, Start: utcDate(2026, 7, 1), End: utcDate(2026, 8, 1)}
	if err := svc.SubmitHours(context.Background(), "emp-1", period, 160.5); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got, err := svc.GetHours(context.Background(), "emp-1", period)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.EmployeeID != "emp-1" {
		t.Fatalf("expected EmployeeID emp-1, got %v", got.EmployeeID)
	}
	if got.TotalHours != 160.5 {
		t.Fatalf("expected TotalHours 160.5, got %v", got.TotalHours)
	}
	if !got.SubmittedAt.Equal(clk.now) {
		t.Fatalf("expected SubmittedAt from Clock.Now(), got %v", got.SubmittedAt)
	}
	if got.ID == "" {
		t.Fatal("expected a generated ID")
	}
}

func TestSubmitHours_SecondSubmissionReplacesFirst(t *testing.T) {
	timesheets := newEsFakeTimesheetRepository()
	clk := esFakeClock{now: utcDate(2026, 7, 18)}
	svc := NewTimesheetService(timesheets, clk)
	period := domain.PayPeriod{Month: 7, Year: 2026, Start: utcDate(2026, 7, 1), End: utcDate(2026, 8, 1)}

	if err := svc.SubmitHours(context.Background(), "emp-1", period, 100); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := svc.SubmitHours(context.Background(), "emp-1", period, 175); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if timesheets.saveCalls != 2 {
		t.Fatalf("expected 2 Save calls, got %d", timesheets.saveCalls)
	}
	if len(timesheets.byKey) != 1 {
		t.Fatalf("expected exactly one stored row (upsert), got %d", len(timesheets.byKey))
	}

	got, err := svc.GetHours(context.Background(), "emp-1", period)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.TotalHours != 175 {
		t.Fatalf("expected the latest submission (175) to win, got %v", got.TotalHours)
	}
}

func TestGetHours_NotFound(t *testing.T) {
	timesheets := newEsFakeTimesheetRepository()
	svc := NewTimesheetService(timesheets, esFakeClock{now: utcDate(2026, 7, 18)})
	period := domain.PayPeriod{Month: 7, Year: 2026, Start: utcDate(2026, 7, 1), End: utcDate(2026, 8, 1)}

	_, err := svc.GetHours(context.Background(), "no-such-employee", period)
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
