package service_test

import (
	"context"
	"testing"
	"time"

	"payroll_system/internal/domain"
	"payroll_system/internal/service"
)

// fakeReimbursementRepository is a hand-rolled in-memory fake of
// repository.ReimbursementRepository — no SQLite involved.
type fakeReimbursementRepository struct {
	saved []domain.Reimbursement
}

func (f *fakeReimbursementRepository) Save(ctx context.Context, reimbursement *domain.Reimbursement) error {
	f.saved = append(f.saved, *reimbursement)
	return nil
}

func (f *fakeReimbursementRepository) FindByEmployeeAndPeriod(ctx context.Context, employeeID string, period domain.PayPeriod) ([]domain.Reimbursement, error) {
	var result []domain.Reimbursement
	for _, r := range f.saved {
		if r.EmployeeID == employeeID && r.Period.Key() == period.Key() {
			result = append(result, r)
		}
	}
	return result, nil
}

func testPeriod() domain.PayPeriod {
	start := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	return domain.PayPeriod{Month: 7, Year: 2026, Start: start, End: start.AddDate(0, 1, 0)}
}

func TestReimbursementService_SubmitReimbursement(t *testing.T) {
	repo := &fakeReimbursementRepository{}
	svc := service.NewReimbursementService(repo)

	amount := domain.Money{AmountMinor: 20_000, Currency: "USD"}
	period := testPeriod()

	got, err := svc.SubmitReimbursement(context.Background(), "emp-1", amount, "travel", period)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ID == "" {
		t.Fatalf("expected a generated ID, got empty string")
	}
	if got.EmployeeID != "emp-1" || got.Amount != amount || got.Category != "travel" || got.Period.Key() != period.Key() {
		t.Fatalf("got unexpected reimbursement: %+v", got)
	}

	if len(repo.saved) != 1 {
		t.Fatalf("expected 1 saved reimbursement, got %d", len(repo.saved))
	}
	if repo.saved[0].ID != got.ID {
		t.Fatalf("returned reimbursement ID %q does not match persisted ID %q", got.ID, repo.saved[0].ID)
	}
}

func TestReimbursementService_SubmitReimbursement_UniqueIDsPerCall(t *testing.T) {
	repo := &fakeReimbursementRepository{}
	svc := service.NewReimbursementService(repo)
	amount := domain.Money{AmountMinor: 1_000, Currency: "USD"}
	period := testPeriod()

	first, err := svc.SubmitReimbursement(context.Background(), "emp-1", amount, "meals", period)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	second, err := svc.SubmitReimbursement(context.Background(), "emp-1", amount, "meals", period)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if first.ID == second.ID {
		t.Fatalf("expected distinct IDs for distinct submissions, got %q twice", first.ID)
	}
}

func TestReimbursementService_GetReimbursements(t *testing.T) {
	repo := &fakeReimbursementRepository{}
	svc := service.NewReimbursementService(repo)
	period := testPeriod()
	otherStart := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	otherPeriod := domain.PayPeriod{Month: 8, Year: 2026, Start: otherStart, End: otherStart.AddDate(0, 1, 0)}

	if _, err := svc.SubmitReimbursement(context.Background(), "emp-1", domain.Money{AmountMinor: 1_000, Currency: "USD"}, "travel", period); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := svc.SubmitReimbursement(context.Background(), "emp-1", domain.Money{AmountMinor: 2_000, Currency: "USD"}, "meals", period); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Different employee, same period — must not leak into emp-1's results.
	if _, err := svc.SubmitReimbursement(context.Background(), "emp-2", domain.Money{AmountMinor: 3_000, Currency: "USD"}, "travel", period); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Same employee, different period — must not leak into this period's results.
	if _, err := svc.SubmitReimbursement(context.Background(), "emp-1", domain.Money{AmountMinor: 4_000, Currency: "USD"}, "travel", otherPeriod); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got, err := svc.GetReimbursements(context.Background(), "emp-1", period)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 reimbursements for emp-1/%s, got %d: %+v", period.Key(), len(got), got)
	}
}

func TestReimbursementService_GetReimbursements_Empty(t *testing.T) {
	repo := &fakeReimbursementRepository{}
	svc := service.NewReimbursementService(repo)

	got, err := svc.GetReimbursements(context.Background(), "emp-unknown", testPeriod())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("expected no reimbursements, got %+v", got)
	}
}
