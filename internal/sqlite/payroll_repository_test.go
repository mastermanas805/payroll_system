package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"payroll_system/internal/domain"
)

// samplePayslip builds a Payslip with one segment and three line items
// (two deductions, one earning), used across payroll_repository_test.go
// and payslip_repository_test.go as representative round-trip fixture data.
func samplePayslip(employeeID string, period domain.PayPeriod, netMinor int64) *domain.Payslip {
	return &domain.Payslip{
		EmployeeID:  employeeID,
		Period:      period,
		Net:         domain.Money{AmountMinor: netMinor, Currency: "USD"},
		GeneratedAt: time.Date(2026, 7, 31, 12, 0, 0, 0, time.UTC),
		Segments: []domain.PayslipSegment{
			{
				EmploymentRecordID: "er-1",
				DateRange: domain.DateRange{
					Start: time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC),
					End:   time.Date(2026, 7, 31, 0, 0, 0, 0, time.UTC),
				},
				Gross: domain.Money{AmountMinor: 500000, Currency: "USD"},
				LineItems: []domain.PayslipLineItem{
					{Label: "Tax", Amount: domain.Money{AmountMinor: 50000, Currency: "USD"}, Kind: domain.Deduction},
					{Label: "PF", Amount: domain.Money{AmountMinor: 12000, Currency: "USD"}, Kind: domain.Deduction},
					{Label: "Reimbursement", Amount: domain.Money{AmountMinor: 2000, Currency: "USD"}, Kind: domain.Earning},
				},
				SegmentNet:     domain.Money{AmountMinor: netMinor, Currency: "USD"},
				BaseCurrency:   "USD",
				PayoutCurrency: "USD",
				AppliedRate:    1.0,
			},
		},
	}
}

// --- payroll_run_lock semantics (DoD #1) ---

func TestAcquireRunLock_DifferentRunIDBlockedSameRunIDIdempotent(t *testing.T) {
	db := newTestDB(t)
	repo := NewPayrollRepository(db, NewTxManager(db))
	ctx := context.Background()

	if err := repo.AcquireRunLock(ctx, "run-A"); err != nil {
		t.Fatalf("acquire run-A on a free lock: %v", err)
	}

	if err := repo.AcquireRunLock(ctx, "run-B"); !errors.Is(err, domain.ErrPayrollRunInProgress) {
		t.Fatalf("expected ErrPayrollRunInProgress for a different runID while held, got %v", err)
	}

	// Idempotent re-acquire by the SAME runID must succeed (this is the
	// crash/retry recovery path: RetryPayrollRun re-acquires its own run's
	// lock after a crash).
	if err := repo.AcquireRunLock(ctx, "run-A"); err != nil {
		t.Fatalf("re-acquiring the lock with the same runID should succeed, got %v", err)
	}

	if err := repo.ReleaseRunLock(ctx, "run-A"); err != nil {
		t.Fatalf("release run-A: %v", err)
	}

	if err := repo.AcquireRunLock(ctx, "run-B"); err != nil {
		t.Fatalf("run-B should be able to acquire the lock once run-A released it, got %v", err)
	}
}

func TestReleaseRunLock_NoopsIfHeldBySomeoneElse(t *testing.T) {
	db := newTestDB(t)
	repo := NewPayrollRepository(db, NewTxManager(db))
	ctx := context.Background()

	if err := repo.AcquireRunLock(ctx, "run-A"); err != nil {
		t.Fatalf("acquire run-A: %v", err)
	}

	// Releasing with a runID that doesn't hold the lock must silently
	// no-op (not error, and not actually release it).
	if err := repo.ReleaseRunLock(ctx, "run-B"); err != nil {
		t.Fatalf("release with a non-holding runID should not error, got %v", err)
	}

	held, err := repo.IsRunLockHeld(ctx)
	if err != nil {
		t.Fatalf("IsRunLockHeld: %v", err)
	}
	if !held {
		t.Fatal("expected the lock to remain held by run-A since run-B's release didn't match")
	}
}

func TestIsRunLockHeld_FalseWhenFree(t *testing.T) {
	db := newTestDB(t)
	repo := NewPayrollRepository(db, NewTxManager(db))
	ctx := context.Background()

	held, err := repo.IsRunLockHeld(ctx)
	if err != nil {
		t.Fatalf("IsRunLockHeld: %v", err)
	}
	if held {
		t.Fatal("expected the freshly-migrated lock row to start unheld")
	}
}

// --- SaveEntry / LoadRun round-trip (DoD #2, #3) ---

func TestSaveEntry_RoundTripsEntryAndPayslipFaithfully(t *testing.T) {
	db := newTestDB(t)
	repo := NewPayrollRepository(db, NewTxManager(db))
	ctx := context.Background()

	period := periodFromYearMonth(2026, 7)
	run := &domain.PayrollRun{ID: "run-roundtrip", Period: period, Status: domain.RunInProgress, CreatedAt: time.Date(2026, 7, 1, 9, 0, 0, 0, time.UTC)}
	if err := repo.SaveRun(ctx, run); err != nil {
		t.Fatalf("SaveRun: %v", err)
	}

	payslip := samplePayslip("emp-1", period, 440000)
	entry := &domain.PayrollEntry{
		EmployeeID:   "emp-1",
		Status:       domain.EntrySuccess,
		Payslip:      payslip,
		AttemptCount: 1,
	}
	if err := repo.SaveEntry(ctx, run.ID, entry); err != nil {
		t.Fatalf("SaveEntry: %v", err)
	}

	loaded, err := repo.LoadRun(ctx, run.ID)
	if err != nil {
		t.Fatalf("LoadRun: %v", err)
	}
	if loaded.ID != run.ID || loaded.Status != run.Status || loaded.Period.Year != period.Year || loaded.Period.Month != period.Month {
		t.Fatalf("run metadata mismatch: got %+v", loaded)
	}
	if !loaded.CreatedAt.Equal(run.CreatedAt) {
		t.Fatalf("createdAt mismatch: got %v want %v", loaded.CreatedAt, run.CreatedAt)
	}
	if len(loaded.Entries) != 1 {
		t.Fatalf("expected exactly 1 entry, got %d", len(loaded.Entries))
	}

	got := loaded.Entries[0]
	if got.EmployeeID != "emp-1" || got.Status != domain.EntrySuccess || got.AttemptCount != 1 || got.FailureReason != "" {
		t.Fatalf("entry mismatch: got %+v", got)
	}
	if got.Payslip == nil {
		t.Fatal("expected a non-nil Payslip on the round-tripped entry")
	}

	gotPS, wantPS := got.Payslip, payslip
	if gotPS.EmployeeID != wantPS.EmployeeID {
		t.Fatalf("payslip employeeID mismatch: got %s want %s", gotPS.EmployeeID, wantPS.EmployeeID)
	}
	if gotPS.Net != wantPS.Net {
		t.Fatalf("payslip net mismatch: got %+v want %+v", gotPS.Net, wantPS.Net)
	}
	if !gotPS.GeneratedAt.Equal(wantPS.GeneratedAt) {
		t.Fatalf("payslip generatedAt mismatch: got %v want %v", gotPS.GeneratedAt, wantPS.GeneratedAt)
	}
	if len(gotPS.Segments) != len(wantPS.Segments) {
		t.Fatalf("expected %d segments, got %d", len(wantPS.Segments), len(gotPS.Segments))
	}

	gotSeg, wantSeg := gotPS.Segments[0], wantPS.Segments[0]
	if gotSeg.EmploymentRecordID != wantSeg.EmploymentRecordID {
		t.Fatalf("segment employmentRecordID mismatch: got %s want %s", gotSeg.EmploymentRecordID, wantSeg.EmploymentRecordID)
	}
	if !gotSeg.DateRange.Start.Equal(wantSeg.DateRange.Start) || !gotSeg.DateRange.End.Equal(wantSeg.DateRange.End) {
		t.Fatalf("segment date range mismatch: got %+v want %+v", gotSeg.DateRange, wantSeg.DateRange)
	}
	if gotSeg.Gross != wantSeg.Gross || gotSeg.SegmentNet != wantSeg.SegmentNet {
		t.Fatalf("segment gross/net mismatch: got gross=%+v net=%+v want gross=%+v net=%+v", gotSeg.Gross, gotSeg.SegmentNet, wantSeg.Gross, wantSeg.SegmentNet)
	}
	if gotSeg.BaseCurrency != wantSeg.BaseCurrency || gotSeg.PayoutCurrency != wantSeg.PayoutCurrency || gotSeg.AppliedRate != wantSeg.AppliedRate {
		t.Fatalf("segment currency/rate mismatch: got %+v want %+v", gotSeg, wantSeg)
	}
	if len(gotSeg.LineItems) != len(wantSeg.LineItems) {
		t.Fatalf("expected %d line items, got %d", len(wantSeg.LineItems), len(gotSeg.LineItems))
	}
	for i, wantLi := range wantSeg.LineItems {
		if gotSeg.LineItems[i] != wantLi {
			t.Fatalf("line item %d mismatch: got %+v want %+v", i, gotSeg.LineItems[i], wantLi)
		}
	}
}

func TestSaveEntry_RetryReplacesRatherThanDuplicatesPayslipData(t *testing.T) {
	db := newTestDB(t)
	repo := NewPayrollRepository(db, NewTxManager(db))
	ctx := context.Background()

	period := periodFromYearMonth(2026, 7)
	run := &domain.PayrollRun{ID: "run-retry", Period: period, Status: domain.RunInProgress, CreatedAt: time.Now().UTC()}
	if err := repo.SaveRun(ctx, run); err != nil {
		t.Fatalf("SaveRun: %v", err)
	}

	// First attempt: 1 segment / 3 line items, but marked Failed (as if a
	// downstream step failed after the payslip was tentatively computed).
	firstAttempt := &domain.PayrollEntry{
		EmployeeID:    "emp-1",
		Status:        domain.EntryFailed,
		Payslip:       samplePayslip("emp-1", period, 440000),
		FailureReason: "transient error",
		AttemptCount:  1,
	}
	if err := repo.SaveEntry(ctx, run.ID, firstAttempt); err != nil {
		t.Fatalf("SaveEntry (attempt 1): %v", err)
	}

	// Retry: recomputed payslip now has 2 segments (e.g. offboard/re-onboard
	// mid-period), 1 line item each = 2 total, and succeeds.
	retryPayslip := &domain.Payslip{
		EmployeeID:  "emp-1",
		Period:      period,
		Net:         domain.Money{AmountMinor: 315000, Currency: "USD"},
		GeneratedAt: time.Date(2026, 7, 31, 13, 0, 0, 0, time.UTC),
		Segments: []domain.PayslipSegment{
			{
				EmploymentRecordID: "er-1",
				DateRange:          domain.DateRange{Start: time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC), End: time.Date(2026, 7, 16, 0, 0, 0, 0, time.UTC)},
				Gross:              domain.Money{AmountMinor: 200000, Currency: "USD"},
				LineItems:          []domain.PayslipLineItem{{Label: "Tax", Amount: domain.Money{AmountMinor: 20000, Currency: "USD"}, Kind: domain.Deduction}},
				SegmentNet:         domain.Money{AmountMinor: 180000, Currency: "USD"},
				BaseCurrency:       "USD",
				PayoutCurrency:     "USD",
				AppliedRate:        1.0,
			},
			{
				EmploymentRecordID: "er-2",
				DateRange:          domain.DateRange{Start: time.Date(2026, 7, 16, 0, 0, 0, 0, time.UTC), End: time.Date(2026, 7, 31, 0, 0, 0, 0, time.UTC)},
				Gross:              domain.Money{AmountMinor: 150000, Currency: "USD"},
				LineItems:          []domain.PayslipLineItem{{Label: "Tax", Amount: domain.Money{AmountMinor: 15000, Currency: "USD"}, Kind: domain.Deduction}},
				SegmentNet:         domain.Money{AmountMinor: 135000, Currency: "USD"},
				BaseCurrency:       "USD",
				PayoutCurrency:     "USD",
				AppliedRate:        1.0,
			},
		},
	}
	retryEntry := &domain.PayrollEntry{
		EmployeeID:   "emp-1",
		Status:       domain.EntrySuccess,
		Payslip:      retryPayslip,
		AttemptCount: 2,
	}
	if err := repo.SaveEntry(ctx, run.ID, retryEntry); err != nil {
		t.Fatalf("SaveEntry (retry): %v", err)
	}

	var segCount int
	if err := db.QueryRow(`
		SELECT COUNT(1) FROM payslip_segments WHERE employee_id = ? AND period_year = ? AND period_month = ?
	`, "emp-1", period.Year, period.Month).Scan(&segCount); err != nil {
		t.Fatalf("count segments: %v", err)
	}
	if segCount != 2 {
		t.Fatalf("expected exactly 2 segments after the retry replaced the payslip (not 1+2=3 duplicated), got %d", segCount)
	}

	var liCount int
	if err := db.QueryRow(`
		SELECT COUNT(1) FROM payslip_line_items WHERE segment_id IN (
			SELECT id FROM payslip_segments WHERE employee_id = ? AND period_year = ? AND period_month = ?
		)
	`, "emp-1", period.Year, period.Month).Scan(&liCount); err != nil {
		t.Fatalf("count line items: %v", err)
	}
	if liCount != 2 {
		t.Fatalf("expected exactly 2 line items after the retry replaced the payslip (not 3+2=5 duplicated), got %d", liCount)
	}

	var entryCount int
	if err := db.QueryRow(`SELECT COUNT(1) FROM payroll_entries WHERE run_id = ? AND employee_id = ?`, run.ID, "emp-1").Scan(&entryCount); err != nil {
		t.Fatalf("count entries: %v", err)
	}
	if entryCount != 1 {
		t.Fatalf("expected exactly 1 entry row (upsert, not duplicated) for run+employee, got %d", entryCount)
	}

	loaded, err := repo.LoadRun(ctx, run.ID)
	if err != nil {
		t.Fatalf("LoadRun: %v", err)
	}
	if len(loaded.Entries) != 1 {
		t.Fatalf("expected exactly 1 entry via LoadRun, got %d", len(loaded.Entries))
	}
	if loaded.Entries[0].AttemptCount != 2 || loaded.Entries[0].Status != domain.EntrySuccess {
		t.Fatalf("expected the entry to reflect the retry's final state, got %+v", loaded.Entries[0])
	}
	if len(loaded.Entries[0].Payslip.Segments) != 2 {
		t.Fatalf("expected the round-tripped payslip to have 2 segments after retry, got %d", len(loaded.Entries[0].Payslip.Segments))
	}
}

// --- SaveRun / FindByPeriod ---

func TestFindByPeriod(t *testing.T) {
	db := newTestDB(t)
	repo := NewPayrollRepository(db, NewTxManager(db))
	ctx := context.Background()

	period := periodFromYearMonth(2026, 9)
	run := &domain.PayrollRun{ID: "run-period", Period: period, Status: domain.RunCompleted, CreatedAt: time.Now().UTC()}
	if err := repo.SaveRun(ctx, run); err != nil {
		t.Fatalf("SaveRun: %v", err)
	}

	found, err := repo.FindByPeriod(ctx, period)
	if err != nil {
		t.Fatalf("FindByPeriod: %v", err)
	}
	if found.ID != run.ID {
		t.Fatalf("expected id %s, got %s", run.ID, found.ID)
	}

	if _, err := repo.FindByPeriod(ctx, periodFromYearMonth(2026, 10)); !errors.Is(err, domain.ErrPayrollRunNotFound) {
		t.Fatalf("expected ErrPayrollRunNotFound for a period with no run, got %v", err)
	}
}

func TestSaveRun_DuplicatePeriodDifferentIDIsRejected(t *testing.T) {
	db := newTestDB(t)
	repo := NewPayrollRepository(db, NewTxManager(db))
	ctx := context.Background()
	period := periodFromYearMonth(2026, 11)

	run1 := &domain.PayrollRun{ID: "run-dup-1", Period: period, Status: domain.RunPending, CreatedAt: time.Now().UTC()}
	if err := repo.SaveRun(ctx, run1); err != nil {
		t.Fatalf("SaveRun #1: %v", err)
	}

	run2 := &domain.PayrollRun{ID: "run-dup-2", Period: period, Status: domain.RunPending, CreatedAt: time.Now().UTC()}
	if err := repo.SaveRun(ctx, run2); !errors.Is(err, domain.ErrAlreadyExists) {
		t.Fatalf("expected ErrAlreadyExists inserting a second run for an already-taken period, got %v", err)
	}
}

func TestSaveRun_SameIDUpsertsStatusOnly(t *testing.T) {
	db := newTestDB(t)
	repo := NewPayrollRepository(db, NewTxManager(db))
	ctx := context.Background()
	period := periodFromYearMonth(2026, 12)

	run := &domain.PayrollRun{ID: "run-upsert", Period: period, Status: domain.RunPending, CreatedAt: time.Now().UTC()}
	if err := repo.SaveRun(ctx, run); err != nil {
		t.Fatalf("SaveRun (initial): %v", err)
	}

	run.Status = domain.RunCompleted
	if err := repo.SaveRun(ctx, run); err != nil {
		t.Fatalf("SaveRun (status update): %v", err)
	}

	loaded, err := repo.LoadRun(ctx, run.ID)
	if err != nil {
		t.Fatalf("LoadRun: %v", err)
	}
	if loaded.Status != domain.RunCompleted {
		t.Fatalf("expected status to be updated to Completed, got %s", loaded.Status)
	}
}

func TestLoadRun_NotFound(t *testing.T) {
	db := newTestDB(t)
	repo := NewPayrollRepository(db, NewTxManager(db))
	ctx := context.Background()

	if _, err := repo.LoadRun(ctx, "does-not-exist"); !errors.Is(err, domain.ErrPayrollRunNotFound) {
		t.Fatalf("expected ErrPayrollRunNotFound, got %v", err)
	}
}
