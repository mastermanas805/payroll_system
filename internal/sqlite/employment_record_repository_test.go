package sqlite_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"payroll_system/internal/domain"
	"payroll_system/internal/sqlite"
)

// seedEmployeeAndJurisdiction inserts the minimal rows employment_records'
// foreign keys point at (employees.id, jurisdictions.id) — PRAGMA
// foreign_keys is ON (see sqlite.Open), so these must exist first.
func seedEmployeeAndJurisdiction(t *testing.T, db *sql.DB, employeeID, jurisdictionID string) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO employees (id, name, email, phone) VALUES (?, ?, ?, ?)`,
		employeeID, "Test Employee", "", ""); err != nil {
		t.Fatalf("seed employee: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO jurisdictions
		(id, region, payout_currency, tax_bps, pf_bps, insurance_premium_minor, insurance_currency)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		jurisdictionID, "IN", "INR", 1000, 1200, 5000, "INR"); err != nil {
		t.Fatalf("seed jurisdiction: %v", err)
	}
}

func openAndMigrate(t *testing.T) *sql.DB {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := sqlite.Open(dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	if err := sqlite.Migrate(db, "../../migrations"); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return db
}

func TestEmploymentRecordRepository_SaveFindCurrentFindHistory(t *testing.T) {
	db := openAndMigrate(t)
	seedEmployeeAndJurisdiction(t, db, "emp-1", "jur-1")

	repo := sqlite.NewEmploymentRecordRepository(db)
	ctx := context.Background()

	rec1 := &domain.EmploymentRecord{
		ID:         "er-1",
		EmployeeID: "emp-1",
		EmpType:    domain.FullTimeSalaried,
		Comp: domain.Compensation{
			BaseAmount: domain.Money{AmountMinor: 1200000, Currency: "USD"},
			Basis:      domain.AnnualSalary,
		},
		JurisdictionID: "jur-1",
		StartDate:      time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
		EndDate:        timePtr(time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)),
	}
	rec2 := &domain.EmploymentRecord{
		ID:         "er-2",
		EmployeeID: "emp-1",
		EmpType:    domain.FullTimeSalaried,
		Comp: domain.Compensation{
			BaseAmount: domain.Money{AmountMinor: 1500000, Currency: "USD"},
			Basis:      domain.AnnualSalary,
		},
		JurisdictionID: "jur-1",
		StartDate:      time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC),
		EndDate:        nil,
	}

	if err := repo.Save(ctx, rec1); err != nil {
		t.Fatalf("Save(rec1): %v", err)
	}
	if err := repo.Save(ctx, rec2); err != nil {
		t.Fatalf("Save(rec2): %v", err)
	}

	current, err := repo.FindCurrent(ctx, "emp-1")
	if err != nil {
		t.Fatalf("FindCurrent: %v", err)
	}
	assertRecordEqual(t, current, rec2)

	history, err := repo.FindHistory(ctx, "emp-1")
	if err != nil {
		t.Fatalf("FindHistory: %v", err)
	}
	if len(history) != 2 {
		t.Fatalf("FindHistory returned %d records, want 2", len(history))
	}
	assertRecordEqual(t, &history[0], rec1)
	assertRecordEqual(t, &history[1], rec2)
}

func TestEmploymentRecordRepository_FindCurrent_NoActiveRecord(t *testing.T) {
	db := openAndMigrate(t)
	seedEmployeeAndJurisdiction(t, db, "emp-2", "jur-1")

	repo := sqlite.NewEmploymentRecordRepository(db)
	if _, err := repo.FindCurrent(context.Background(), "emp-2"); err != domain.ErrNoActiveEmployment {
		t.Fatalf("FindCurrent error = %v, want ErrNoActiveEmployment", err)
	}
}

// TestEmploymentRecordRepository_Update_OnlyTouchesEndDate is the DoD's most
// pointed assertion: Update must set end_date and leave every other column
// byte-identical.
func TestEmploymentRecordRepository_Update_OnlyTouchesEndDate(t *testing.T) {
	db := openAndMigrate(t)
	seedEmployeeAndJurisdiction(t, db, "emp-3", "jur-1")

	repo := sqlite.NewEmploymentRecordRepository(db)
	ctx := context.Background()

	original := &domain.EmploymentRecord{
		ID:         "er-3",
		EmployeeID: "emp-3",
		EmpType:    domain.HourlyContractor,
		Comp: domain.Compensation{
			BaseAmount: domain.Money{AmountMinor: 5000, Currency: "USD"},
			Basis:      domain.HourlyRate,
		},
		JurisdictionID: "jur-1",
		StartDate:      time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC),
		EndDate:        nil,
	}
	if err := repo.Save(ctx, original); err != nil {
		t.Fatalf("Save: %v", err)
	}

	before, err := repo.FindCurrent(ctx, "emp-3")
	if err != nil {
		t.Fatalf("FindCurrent before Update: %v", err)
	}

	closeDate := time.Date(2025, 9, 1, 0, 0, 0, 0, time.UTC)
	toUpdate := *before
	toUpdate.EndDate = &closeDate
	if err := repo.Update(ctx, &toUpdate); err != nil {
		t.Fatalf("Update: %v", err)
	}

	history, err := repo.FindHistory(ctx, "emp-3")
	if err != nil {
		t.Fatalf("FindHistory after Update: %v", err)
	}
	if len(history) != 1 {
		t.Fatalf("FindHistory returned %d records, want 1", len(history))
	}
	after := &history[0]

	if after.EndDate == nil || !after.EndDate.Equal(closeDate) {
		t.Fatalf("after.EndDate = %v, want %v", after.EndDate, closeDate)
	}
	// Every other field must be byte-identical to before Update.
	if after.ID != before.ID ||
		after.EmployeeID != before.EmployeeID ||
		after.EmpType != before.EmpType ||
		after.Comp != before.Comp ||
		after.JurisdictionID != before.JurisdictionID ||
		!after.StartDate.Equal(before.StartDate) {
		t.Fatalf("Update touched a field other than EndDate:\n before %+v\n after  %+v", before, after)
	}
}

func TestEmploymentRecordRepository_Update_NotFound(t *testing.T) {
	db := openAndMigrate(t)
	repo := sqlite.NewEmploymentRecordRepository(db)
	err := repo.Update(context.Background(), &domain.EmploymentRecord{ID: "no-such-id"})
	if err != domain.ErrNotFound {
		t.Fatalf("Update error = %v, want ErrNotFound", err)
	}
}

func TestEmploymentRecordRepository_FindOverlapping(t *testing.T) {
	db := openAndMigrate(t)
	seedEmployeeAndJurisdiction(t, db, "emp-4", "jur-1")

	repo := sqlite.NewEmploymentRecordRepository(db)
	ctx := context.Background()

	// Segment A: Jan 1 - Apr 1 2025 (closed)
	segA := &domain.EmploymentRecord{
		ID:             "er-a",
		EmployeeID:     "emp-4",
		EmpType:        domain.FullTimeSalaried,
		Comp:           domain.Compensation{BaseAmount: domain.Money{AmountMinor: 1000000, Currency: "USD"}, Basis: domain.AnnualSalary},
		JurisdictionID: "jur-1",
		StartDate:      time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
		EndDate:        timePtr(time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC)),
	}
	// Segment B: Apr 1 2025 - open (currently active)
	segB := &domain.EmploymentRecord{
		ID:             "er-b",
		EmployeeID:     "emp-4",
		EmpType:        domain.FullTimeSalaried,
		Comp:           domain.Compensation{BaseAmount: domain.Money{AmountMinor: 1100000, Currency: "USD"}, Basis: domain.AnnualSalary},
		JurisdictionID: "jur-1",
		StartDate:      time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC),
		EndDate:        nil,
	}
	if err := repo.Save(ctx, segA); err != nil {
		t.Fatalf("Save(segA): %v", err)
	}
	if err := repo.Save(ctx, segB); err != nil {
		t.Fatalf("Save(segB): %v", err)
	}

	// March 2025 period overlaps only segment A.
	marchPeriod := domain.PayPeriod{
		Month: 3, Year: 2025,
		Start: time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC),
	}
	overlapMarch, err := repo.FindOverlapping(ctx, "emp-4", marchPeriod)
	if err != nil {
		t.Fatalf("FindOverlapping(march): %v", err)
	}
	if len(overlapMarch) != 1 || overlapMarch[0].ID != "er-a" {
		t.Fatalf("FindOverlapping(march) = %+v, want only er-a", overlapMarch)
	}

	// May 2025 period overlaps only segment B (open-ended).
	mayPeriod := domain.PayPeriod{
		Month: 5, Year: 2025,
		Start: time.Date(2025, 5, 1, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC),
	}
	overlapMay, err := repo.FindOverlapping(ctx, "emp-4", mayPeriod)
	if err != nil {
		t.Fatalf("FindOverlapping(may): %v", err)
	}
	if len(overlapMay) != 1 || overlapMay[0].ID != "er-b" {
		t.Fatalf("FindOverlapping(may) = %+v, want only er-b", overlapMay)
	}

	// A period entirely before segment A starts overlaps nothing.
	priorPeriod := domain.PayPeriod{
		Month: 11, Year: 2024,
		Start: time.Date(2024, 11, 1, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2024, 12, 1, 0, 0, 0, 0, time.UTC),
	}
	overlapPrior, err := repo.FindOverlapping(ctx, "emp-4", priorPeriod)
	if err != nil {
		t.Fatalf("FindOverlapping(prior): %v", err)
	}
	if len(overlapPrior) != 0 {
		t.Fatalf("FindOverlapping(prior) = %+v, want none", overlapPrior)
	}
}

func timePtr(t time.Time) *time.Time { return &t }

func assertRecordEqual(t *testing.T, got, want *domain.EmploymentRecord) {
	t.Helper()
	if got.ID != want.ID ||
		got.EmployeeID != want.EmployeeID ||
		got.EmpType != want.EmpType ||
		got.Comp != want.Comp ||
		got.JurisdictionID != want.JurisdictionID ||
		!got.StartDate.Equal(want.StartDate) {
		t.Fatalf("record mismatch:\n got  %+v\n want %+v", got, want)
	}
	switch {
	case got.EndDate == nil && want.EndDate == nil:
		// both open, fine
	case got.EndDate == nil || want.EndDate == nil:
		t.Fatalf("EndDate mismatch: got %v, want %v", got.EndDate, want.EndDate)
	case !got.EndDate.Equal(*want.EndDate):
		t.Fatalf("EndDate mismatch: got %v, want %v", *got.EndDate, *want.EndDate)
	}
}
