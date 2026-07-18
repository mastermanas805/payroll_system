package sqlite_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"

	"payroll_system/internal/domain"
	"payroll_system/internal/sqlite"
)

// openTestDB opens a fresh temp-file SQLite database with every migration
// applied, and registers cleanup to close it.
func openTestDB(t *testing.T) *sql.DB {
	t.Helper()

	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	migrationsDir := filepath.Join("..", "..", "migrations")
	if err := sqlite.Migrate(db, migrationsDir); err != nil {
		t.Fatalf("sqlite.Migrate: %v", err)
	}
	return db
}

func testPeriod(year, month int) domain.PayPeriod {
	start := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	return domain.PayPeriod{
		Year:  year,
		Month: month,
		Start: start,
		End:   start.AddDate(0, 1, 0),
	}
}

func TestTimesheetRepository_SaveAndFind_RoundTrip(t *testing.T) {
	db := openTestDB(t)
	repo := sqlite.NewTimesheetRepository(db)
	ctx := context.Background()

	employeeID := uuid.NewString()
	period := testPeriod(2026, 7)
	submittedAt := time.Date(2026, 8, 1, 9, 30, 0, 0, time.UTC)

	ts := &domain.Timesheet{
		ID:          uuid.NewString(),
		EmployeeID:  employeeID,
		Period:      period,
		TotalHours:  160,
		SubmittedAt: submittedAt,
	}
	if err := repo.Save(ctx, ts); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := repo.FindByEmployeeAndPeriod(ctx, employeeID, period)
	if err != nil {
		t.Fatalf("FindByEmployeeAndPeriod: %v", err)
	}
	if got == nil {
		t.Fatal("expected a timesheet, got nil")
	}
	if got.ID != ts.ID {
		t.Errorf("ID = %q, want %q", got.ID, ts.ID)
	}
	if got.EmployeeID != employeeID {
		t.Errorf("EmployeeID = %q, want %q", got.EmployeeID, employeeID)
	}
	if got.TotalHours != 160 {
		t.Errorf("TotalHours = %v, want 160", got.TotalHours)
	}
	if got.Period.Year != 2026 || got.Period.Month != 7 {
		t.Errorf("Period = %+v, want year=2026 month=7", got.Period)
	}
	if !got.SubmittedAt.Equal(submittedAt) {
		t.Errorf("SubmittedAt = %v, want %v", got.SubmittedAt, submittedAt)
	}
}

func TestTimesheetRepository_FindByEmployeeAndPeriod_NotFound(t *testing.T) {
	db := openTestDB(t)
	repo := sqlite.NewTimesheetRepository(db)
	ctx := context.Background()

	_, err := repo.FindByEmployeeAndPeriod(ctx, uuid.NewString(), testPeriod(2026, 1))
	if err != domain.ErrNotFound {
		t.Fatalf("err = %v, want domain.ErrNotFound", err)
	}
}

// TestTimesheetRepository_Save_UpsertReplacesOnSameEmployeePeriod is DoD #1:
// submitting hours twice for the same employee+period replaces the prior
// submission (id, total_hours, submitted_at all take the second call's
// values) rather than creating a duplicate row.
func TestTimesheetRepository_Save_UpsertReplacesOnSameEmployeePeriod(t *testing.T) {
	db := openTestDB(t)
	repo := sqlite.NewTimesheetRepository(db)
	ctx := context.Background()

	employeeID := uuid.NewString()
	period := testPeriod(2026, 3)

	first := &domain.Timesheet{
		ID:          uuid.NewString(),
		EmployeeID:  employeeID,
		Period:      period,
		TotalHours:  100,
		SubmittedAt: time.Date(2026, 4, 1, 8, 0, 0, 0, time.UTC),
	}
	if err := repo.Save(ctx, first); err != nil {
		t.Fatalf("Save(first): %v", err)
	}

	second := &domain.Timesheet{
		ID:          uuid.NewString(),
		EmployeeID:  employeeID,
		Period:      period,
		TotalHours:  173.5,
		SubmittedAt: time.Date(2026, 4, 2, 10, 15, 0, 0, time.UTC),
	}
	if err := repo.Save(ctx, second); err != nil {
		t.Fatalf("Save(second): %v", err)
	}

	// Exactly one row must exist for this employee+period.
	var count int
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(1) FROM timesheets WHERE employee_id = ? AND period_year = ? AND period_month = ?`,
		employeeID, period.Year, period.Month,
	).Scan(&count); err != nil {
		t.Fatalf("count query: %v", err)
	}
	if count != 1 {
		t.Fatalf("row count = %d, want 1", count)
	}

	got, err := repo.FindByEmployeeAndPeriod(ctx, employeeID, period)
	if err != nil {
		t.Fatalf("FindByEmployeeAndPeriod: %v", err)
	}
	if got.ID != second.ID {
		t.Errorf("ID = %q, want the second save's id %q", got.ID, second.ID)
	}
	if got.TotalHours != 173.5 {
		t.Errorf("TotalHours = %v, want 173.5 (second call's value)", got.TotalHours)
	}
	if !got.SubmittedAt.Equal(second.SubmittedAt) {
		t.Errorf("SubmittedAt = %v, want %v (second call's value)", got.SubmittedAt, second.SubmittedAt)
	}
}

func TestTimesheetRepository_Save_DistinctEmployeesAndPeriodsCoexist(t *testing.T) {
	db := openTestDB(t)
	repo := sqlite.NewTimesheetRepository(db)
	ctx := context.Background()

	empA := uuid.NewString()
	empB := uuid.NewString()
	periodJuly := testPeriod(2026, 7)
	periodAugust := testPeriod(2026, 8)

	entries := []*domain.Timesheet{
		{ID: uuid.NewString(), EmployeeID: empA, Period: periodJuly, TotalHours: 10, SubmittedAt: time.Now().UTC()},
		{ID: uuid.NewString(), EmployeeID: empA, Period: periodAugust, TotalHours: 20, SubmittedAt: time.Now().UTC()},
		{ID: uuid.NewString(), EmployeeID: empB, Period: periodJuly, TotalHours: 30, SubmittedAt: time.Now().UTC()},
	}
	for _, e := range entries {
		if err := repo.Save(ctx, e); err != nil {
			t.Fatalf("Save: %v", err)
		}
	}

	gotA, err := repo.FindByEmployeeAndPeriod(ctx, empA, periodJuly)
	if err != nil || gotA.TotalHours != 10 {
		t.Fatalf("empA/july: got %+v, err %v", gotA, err)
	}
	gotAAug, err := repo.FindByEmployeeAndPeriod(ctx, empA, periodAugust)
	if err != nil || gotAAug.TotalHours != 20 {
		t.Fatalf("empA/august: got %+v, err %v", gotAAug, err)
	}
	gotB, err := repo.FindByEmployeeAndPeriod(ctx, empB, periodJuly)
	if err != nil || gotB.TotalHours != 30 {
		t.Fatalf("empB/july: got %+v, err %v", gotB, err)
	}
}
