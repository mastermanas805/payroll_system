package sqlite_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"payroll_system/internal/domain"
	"payroll_system/internal/sqlite"
)

// TestReimbursementRepository_SaveAndFind_RoundTripsMultiple is DoD #4:
// several reimbursements for the same employee+period must all round-trip,
// not just the most recent one.
func TestReimbursementRepository_SaveAndFind_RoundTripsMultiple(t *testing.T) {
	db := openTestDB(t)
	repo := sqlite.NewReimbursementRepository(db)
	ctx := context.Background()

	employeeID := uuid.NewString()
	period := testPeriod(2026, 7)

	travel := &domain.Reimbursement{
		ID:         uuid.NewString(),
		EmployeeID: employeeID,
		Amount:     domain.Money{AmountMinor: 12345, Currency: "USD"},
		Category:   "TRAVEL",
		Period:     period,
	}
	meals := &domain.Reimbursement{
		ID:         uuid.NewString(),
		EmployeeID: employeeID,
		Amount:     domain.Money{AmountMinor: 6789, Currency: "USD"},
		Category:   "MEALS",
		Period:     period,
	}
	otherEmployeeReimbursement := &domain.Reimbursement{
		ID:         uuid.NewString(),
		EmployeeID: uuid.NewString(),
		Amount:     domain.Money{AmountMinor: 999, Currency: "USD"},
		Category:   "TRAVEL",
		Period:     period,
	}

	for _, r := range []*domain.Reimbursement{travel, meals, otherEmployeeReimbursement} {
		if err := repo.Save(ctx, r); err != nil {
			t.Fatalf("Save(%s): %v", r.ID, err)
		}
	}

	got, err := repo.FindByEmployeeAndPeriod(ctx, employeeID, period)
	if err != nil {
		t.Fatalf("FindByEmployeeAndPeriod: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len(got) = %d, want 2 (only this employee's reimbursements)", len(got))
	}

	byID := map[string]domain.Reimbursement{}
	for _, r := range got {
		byID[r.ID] = r
	}

	gotTravel, ok := byID[travel.ID]
	if !ok {
		t.Fatalf("travel reimbursement %s missing from results", travel.ID)
	}
	if gotTravel.Amount.AmountMinor != 12345 || gotTravel.Amount.Currency != "USD" || gotTravel.Category != "TRAVEL" {
		t.Errorf("travel reimbursement mismatch: %+v", gotTravel)
	}

	gotMeals, ok := byID[meals.ID]
	if !ok {
		t.Fatalf("meals reimbursement %s missing from results", meals.ID)
	}
	if gotMeals.Amount.AmountMinor != 6789 || gotMeals.Category != "MEALS" {
		t.Errorf("meals reimbursement mismatch: %+v", gotMeals)
	}
}

func TestReimbursementRepository_FindByEmployeeAndPeriod_EmptyWhenNone(t *testing.T) {
	db := openTestDB(t)
	repo := sqlite.NewReimbursementRepository(db)
	ctx := context.Background()

	got, err := repo.FindByEmployeeAndPeriod(ctx, uuid.NewString(), testPeriod(2026, 1))
	if err != nil {
		t.Fatalf("FindByEmployeeAndPeriod: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("len(got) = %d, want 0", len(got))
	}
}

// ---------------------------------------------------------------------
// ArrearsAdjustmentRepository
// ---------------------------------------------------------------------

func newTestArrearsAdjustment(employeeID string, status domain.ArrearsStatus) *domain.ArrearsAdjustment {
	return &domain.ArrearsAdjustment{
		ID:                uuid.NewString(),
		EmployeeID:        employeeID,
		CorrectedRecordID: uuid.NewString(),
		OriginPeriod:      testPeriod(2026, 5),
		Amount:            domain.Money{AmountMinor: 50000, Currency: "USD"},
		Reason:            "retroactive raise",
		Status:            status,
	}
}

// TestArrearsAdjustmentRepository_FindPendingByEmployee_OnlyPending is DoD #2:
// FindPendingByEmployee must never return an Applied row.
func TestArrearsAdjustmentRepository_FindPendingByEmployee_OnlyPending(t *testing.T) {
	db := openTestDB(t)
	repo := sqlite.NewArrearsAdjustmentRepository(db)
	ctx := context.Background()

	employeeID := uuid.NewString()

	pending := newTestArrearsAdjustment(employeeID, domain.ArrearsPending)
	applied := newTestArrearsAdjustment(employeeID, domain.ArrearsApplied)
	runID := uuid.NewString()
	applied.AppliedInRunID = &runID

	if err := repo.Save(ctx, pending); err != nil {
		t.Fatalf("Save(pending): %v", err)
	}
	if err := repo.Save(ctx, applied); err != nil {
		t.Fatalf("Save(applied): %v", err)
	}

	got, err := repo.FindPendingByEmployee(ctx, employeeID)
	if err != nil {
		t.Fatalf("FindPendingByEmployee: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("len(got) = %d, want 1", len(got))
	}
	if got[0].ID != pending.ID {
		t.Errorf("got[0].ID = %q, want the pending adjustment %q", got[0].ID, pending.ID)
	}
	if got[0].Status != domain.ArrearsPending {
		t.Errorf("got[0].Status = %q, want PENDING", got[0].Status)
	}
	if got[0].AppliedInRunID != nil {
		t.Errorf("got[0].AppliedInRunID = %v, want nil", *got[0].AppliedInRunID)
	}
}

// TestArrearsAdjustmentRepository_Update_TransitionsPendingToApplied is DoD
// #3: Update flips Pending -> Applied with applied_in_run_id set, and the
// row must no longer surface from a subsequent FindPendingByEmployee call.
func TestArrearsAdjustmentRepository_Update_TransitionsPendingToApplied(t *testing.T) {
	db := openTestDB(t)
	repo := sqlite.NewArrearsAdjustmentRepository(db)
	ctx := context.Background()

	employeeID := uuid.NewString()
	adjustment := newTestArrearsAdjustment(employeeID, domain.ArrearsPending)
	if err := repo.Save(ctx, adjustment); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// Sanity: it starts out pending.
	pendingBefore, err := repo.FindPendingByEmployee(ctx, employeeID)
	if err != nil {
		t.Fatalf("FindPendingByEmployee (before): %v", err)
	}
	if len(pendingBefore) != 1 {
		t.Fatalf("len(pendingBefore) = %d, want 1", len(pendingBefore))
	}

	runID := uuid.NewString()
	adjustment.Status = domain.ArrearsApplied
	adjustment.AppliedInRunID = &runID
	if err := repo.Update(ctx, adjustment); err != nil {
		t.Fatalf("Update: %v", err)
	}

	pendingAfter, err := repo.FindPendingByEmployee(ctx, employeeID)
	if err != nil {
		t.Fatalf("FindPendingByEmployee (after): %v", err)
	}
	if len(pendingAfter) != 0 {
		t.Fatalf("len(pendingAfter) = %d, want 0 (applied adjustment must not appear as pending)", len(pendingAfter))
	}

	// Verify the persisted row directly, since ArrearsAdjustmentRepository
	// has no FindByID: read the raw columns back.
	var (
		status         string
		appliedInRunID string
	)
	if err := db.QueryRowContext(ctx,
		`SELECT status, applied_in_run_id FROM arrears_adjustments WHERE id = ?`,
		adjustment.ID,
	).Scan(&status, &appliedInRunID); err != nil {
		t.Fatalf("raw select: %v", err)
	}
	if status != string(domain.ArrearsApplied) {
		t.Errorf("status = %q, want APPLIED", status)
	}
	if appliedInRunID != runID {
		t.Errorf("applied_in_run_id = %q, want %q", appliedInRunID, runID)
	}
}

func TestArrearsAdjustmentRepository_Update_NotFound(t *testing.T) {
	db := openTestDB(t)
	repo := sqlite.NewArrearsAdjustmentRepository(db)
	ctx := context.Background()

	adjustment := newTestArrearsAdjustment(uuid.NewString(), domain.ArrearsApplied)
	err := repo.Update(ctx, adjustment)
	if err != domain.ErrNotFound {
		t.Fatalf("err = %v, want domain.ErrNotFound", err)
	}
}
