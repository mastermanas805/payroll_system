package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"runtime"
	"testing"
)

// newTestDB opens a throwaway SQLite file under t.TempDir() and applies
// every migration under the repo's migrations/ directory, so every
// _test.go in this package gets a real, fully-migrated database to work
// against rather than mocking database/sql.
func newTestDB(t *testing.T) *sql.DB {
	t.Helper()

	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed, cannot locate migrations directory")
	}
	migrationsDir := filepath.Join(filepath.Dir(thisFile), "..", "..", "migrations")
	if err := Migrate(db, migrationsDir); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return db
}

func TestWithinTx_CommitsWhenFnSucceeds(t *testing.T) {
	db := newTestDB(t)
	txm := NewTxManager(db)
	ctx := context.Background()

	err := txm.WithinTx(ctx, func(q Querier) error {
		_, err := q.ExecContext(ctx, `
			INSERT INTO payroll_runs (id, period_year, period_month, status, created_at)
			VALUES (?, ?, ?, ?, ?)
		`, "run-commit", 2026, 7, "PENDING", "2026-07-18T00:00:00Z")
		return err
	})
	if err != nil {
		t.Fatalf("WithinTx: unexpected error: %v", err)
	}

	var count int
	if err := db.QueryRow(`SELECT COUNT(1) FROM payroll_runs WHERE id = ?`, "run-commit").Scan(&count); err != nil {
		t.Fatalf("verify query: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected the write to be visible after a nil-returning fn commits, got count=%d", count)
	}
}

func TestWithinTx_RollsBackAllWritesWhenFnErrorsPartway(t *testing.T) {
	db := newTestDB(t)
	txm := NewTxManager(db)
	ctx := context.Background()

	sentinel := errors.New("boom partway through")
	err := txm.WithinTx(ctx, func(q Querier) error {
		// First statement of a multi-statement write succeeds...
		if _, err := q.ExecContext(ctx, `
			INSERT INTO payroll_runs (id, period_year, period_month, status, created_at)
			VALUES (?, ?, ?, ?, ?)
		`, "run-rollback", 2026, 8, "PENDING", "2026-07-18T00:00:00Z"); err != nil {
			return err
		}
		// ...second statement also succeeds...
		if _, err := q.ExecContext(ctx, `
			INSERT INTO payroll_entries (run_id, employee_id, status, failure_reason, attempt_count)
			VALUES (?, ?, ?, ?, ?)
		`, "run-rollback", "emp-1", "PENDING", nil, 0); err != nil {
			return err
		}
		// ...but fn itself fails afterward, so the whole unit of work must
		// roll back, not just leave the failing statement out.
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("expected WithinTx to propagate fn's error, got %v", err)
	}

	var runCount, entryCount int
	if err := db.QueryRow(`SELECT COUNT(1) FROM payroll_runs WHERE id = ?`, "run-rollback").Scan(&runCount); err != nil {
		t.Fatalf("verify run query: %v", err)
	}
	if err := db.QueryRow(`SELECT COUNT(1) FROM payroll_entries WHERE run_id = ?`, "run-rollback").Scan(&entryCount); err != nil {
		t.Fatalf("verify entry query: %v", err)
	}
	if runCount != 0 || entryCount != 0 {
		t.Fatalf("expected nothing partial to persist after rollback, got runCount=%d entryCount=%d", runCount, entryCount)
	}
}

func TestWithinTx_BeginErrorPropagates(t *testing.T) {
	db := newTestDB(t)
	// Close the DB up front so BeginTx itself fails, exercising the "begin
	// fails" branch of WithinTx.
	db.Close()
	txm := NewTxManager(db)

	called := false
	err := txm.WithinTx(context.Background(), func(q Querier) error {
		called = true
		return nil
	})
	if err == nil {
		t.Fatal("expected an error when the underlying DB is already closed")
	}
	if called {
		t.Fatal("fn should never run if BeginTx itself failed")
	}
}
