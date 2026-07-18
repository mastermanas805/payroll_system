package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"payroll_system/internal/domain"
)

func TestMapSQLiteError_UniqueConstraintViolation(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	if _, err := db.ExecContext(ctx, `
		INSERT INTO payroll_runs (id, period_year, period_month, status, created_at)
		VALUES (?, ?, ?, ?, ?)
	`, "run-first", 2026, 7, "PENDING", "2026-07-18T00:00:00Z"); err != nil {
		t.Fatalf("seed insert: %v", err)
	}

	// A second payroll_runs row for the same (period_year, period_month)
	// violates the UNIQUE(period_year, period_month) constraint that
	// FindByPeriod relies on.
	_, rawErr := db.ExecContext(ctx, `
		INSERT INTO payroll_runs (id, period_year, period_month, status, created_at)
		VALUES (?, ?, ?, ?, ?)
	`, "run-second", 2026, 7, "PENDING", "2026-07-18T00:00:00Z")
	if rawErr == nil {
		t.Fatal("expected a real UNIQUE constraint violation from modernc.org/sqlite")
	}

	mapped := mapSQLiteError(rawErr)
	if !errors.Is(mapped, domain.ErrAlreadyExists) {
		t.Fatalf("expected domain.ErrAlreadyExists, got %v (raw: %v)", mapped, rawErr)
	}
}

func TestMapSQLiteError_PrimaryKeyConstraintViolation(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	if _, err := db.ExecContext(ctx, `
		INSERT INTO payroll_entries (run_id, employee_id, status, failure_reason, attempt_count)
		VALUES (?, ?, ?, ?, ?)
	`, "run-x", "emp-1", "PENDING", nil, 0); err != nil {
		t.Fatalf("seed insert: %v", err)
	}

	// Same (run_id, employee_id) composite primary key, inserted directly
	// (not via the ON CONFLICT upsert SaveEntry uses) to exercise a raw
	// PRIMARY KEY violation.
	_, rawErr := db.ExecContext(ctx, `
		INSERT INTO payroll_entries (run_id, employee_id, status, failure_reason, attempt_count)
		VALUES (?, ?, ?, ?, ?)
	`, "run-x", "emp-1", "PENDING", nil, 0)
	if rawErr == nil {
		t.Fatal("expected a real PRIMARY KEY constraint violation")
	}

	mapped := mapSQLiteError(rawErr)
	if !errors.Is(mapped, domain.ErrAlreadyExists) {
		t.Fatalf("expected domain.ErrAlreadyExists, got %v (raw: %v)", mapped, rawErr)
	}
}

func TestMapSQLiteError_NoRows(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()

	var id string
	rawErr := db.QueryRowContext(ctx, `SELECT id FROM payroll_runs WHERE id = ?`, "does-not-exist").Scan(&id)
	if !errors.Is(rawErr, sql.ErrNoRows) {
		t.Fatalf("expected a real sql.ErrNoRows from an empty Scan, got %v", rawErr)
	}

	mapped := mapSQLiteError(rawErr)
	if !errors.Is(mapped, domain.ErrNotFound) {
		t.Fatalf("expected domain.ErrNotFound, got %v", mapped)
	}
}

func TestMapSQLiteError_PassesOtherErrorsThrough(t *testing.T) {
	sentinel := errors.New("some unrelated error")
	if mapped := mapSQLiteError(sentinel); !errors.Is(mapped, sentinel) {
		t.Fatalf("expected unrelated errors to pass through unchanged, got %v", mapped)
	}
	if mapSQLiteError(nil) != nil {
		t.Fatal("expected nil in, nil out")
	}
}
