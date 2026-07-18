package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"payroll_system/internal/domain"
	"payroll_system/internal/repository"
)

// timeLayout is the ISO-8601 text representation used for every TEXT
// timestamp column in this package (created_at, generated_at, segment
// start/end dates, etc).
const timeLayout = time.RFC3339Nano

func formatTime(t time.Time) string {
	return t.UTC().Format(timeLayout)
}

func parseTime(s string) (time.Time, error) {
	t, err := time.Parse(timeLayout, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("sqlite: parse timestamp %q: %w", s, err)
	}
	return t, nil
}

// periodFromYearMonth reconstructs a domain.PayPeriod from the (year, month)
// columns stored on payroll_runs / payslips rows. Start/End aren't stored
// separately since they're mechanically derived from year+month (the whole
// calendar month, [Start, End) half-open per domain.PayPeriod's contract).
func periodFromYearMonth(year, month int) domain.PayPeriod {
	start := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)
	return domain.PayPeriod{Year: year, Month: month, Start: start, End: end}
}

// payrollRepository is the real modernc.org/sqlite-backed implementation of
// repository.PayrollRepository, owned by track 3c.
type payrollRepository struct {
	db *sql.DB
	tx TxManager
}

// NewPayrollRepository constructs the real PayrollRepository over db, using
// tx as the Unit-of-Work boundary for multi-statement writes.
func NewPayrollRepository(db *sql.DB, tx TxManager) repository.PayrollRepository {
	return &payrollRepository{db: db, tx: tx}
}

// SaveRun persists PayrollRun metadata only (id, period, status,
// created_at) — it deliberately does NOT touch payroll_entries. Entries are
// owned exclusively by SaveEntry (seed each employee's entry as Pending,
// then again with its final status/Payslip), which keeps a single, clear
// write path for entry state instead of two overlapping ones that could
// race or overwrite each other with stale data.
func (r *payrollRepository) SaveRun(ctx context.Context, run *domain.PayrollRun) error {
	return r.tx.WithinTx(ctx, func(q Querier) error {
		_, err := q.ExecContext(ctx, `
			INSERT INTO payroll_runs (id, period_year, period_month, status, created_at)
			VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET status = excluded.status
		`, run.ID, run.Period.Year, run.Period.Month, string(run.Status), formatTime(run.CreatedAt))
		if err != nil {
			return mapSQLiteError(err)
		}
		return nil
	})
}

// SaveEntry is the durability commit point described in readme.md's
// Durability NFR: the payroll_entries upsert and (if present) the entry's
// Payslip write land in the same transaction, so the two never land
// separately — an entry is only durably Success once this commits.
func (r *payrollRepository) SaveEntry(ctx context.Context, runID string, entry *domain.PayrollEntry) error {
	return r.tx.WithinTx(ctx, func(q Querier) error {
		return saveEntryTx(ctx, q, runID, entry)
	})
}

func saveEntryTx(ctx context.Context, q Querier, runID string, entry *domain.PayrollEntry) error {
	failureReason := sql.NullString{String: entry.FailureReason, Valid: entry.FailureReason != ""}
	_, err := q.ExecContext(ctx, `
		INSERT INTO payroll_entries (run_id, employee_id, status, failure_reason, attempt_count)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(run_id, employee_id) DO UPDATE SET
			status = excluded.status,
			failure_reason = excluded.failure_reason,
			attempt_count = excluded.attempt_count
	`, runID, entry.EmployeeID, string(entry.Status), failureReason, entry.AttemptCount)
	if err != nil {
		return mapSQLiteError(err)
	}

	if entry.Payslip != nil {
		if err := savePayslipTx(ctx, q, entry.Payslip); err != nil {
			return err
		}
	}
	return nil
}

// LoadRun reconstructs the full domain.PayrollRun, including every
// PayrollEntry and (where present) its nested Payslip/segments/line-items,
// from the normalized tables.
func (r *payrollRepository) LoadRun(ctx context.Context, runID string) (*domain.PayrollRun, error) {
	var year, month int
	var status, createdAtStr string
	err := r.db.QueryRowContext(ctx, `
		SELECT period_year, period_month, status, created_at FROM payroll_runs WHERE id = ?
	`, runID).Scan(&year, &month, &status, &createdAtStr)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrPayrollRunNotFound
		}
		return nil, mapSQLiteError(err)
	}
	createdAt, err := parseTime(createdAtStr)
	if err != nil {
		return nil, err
	}

	run := &domain.PayrollRun{
		ID:        runID,
		Period:    periodFromYearMonth(year, month),
		Status:    domain.RunStatus(status),
		CreatedAt: createdAt,
	}

	entries, err := loadEntriesForRun(ctx, r.db, runID, run.Period)
	if err != nil {
		return nil, err
	}
	run.Entries = entries
	return run, nil
}

// FindByPeriod looks up the run for a period via the UNIQUE(period_year,
// period_month) constraint, then delegates to LoadRun for full
// reconstruction.
func (r *payrollRepository) FindByPeriod(ctx context.Context, period domain.PayPeriod) (*domain.PayrollRun, error) {
	var id string
	err := r.db.QueryRowContext(ctx, `
		SELECT id FROM payroll_runs WHERE period_year = ? AND period_month = ?
	`, period.Year, period.Month).Scan(&id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrPayrollRunNotFound
		}
		return nil, mapSQLiteError(err)
	}
	return r.LoadRun(ctx, id)
}

// loadEntriesForRun loads every PayrollEntry row for runID and, for each
// one, tries to attach its Payslip (present only for entries that reached a
// point where a Payslip was generated and saved via SaveEntry).
func loadEntriesForRun(ctx context.Context, q Querier, runID string, period domain.PayPeriod) ([]domain.PayrollEntry, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT employee_id, status, failure_reason, attempt_count
		FROM payroll_entries WHERE run_id = ? ORDER BY employee_id
	`, runID)
	if err != nil {
		return nil, mapSQLiteError(err)
	}

	var entries []domain.PayrollEntry
	for rows.Next() {
		var employeeID, status string
		var failureReason sql.NullString
		var attemptCount int
		if err := rows.Scan(&employeeID, &status, &failureReason, &attemptCount); err != nil {
			rows.Close()
			return nil, mapSQLiteError(err)
		}
		entries = append(entries, domain.PayrollEntry{
			EmployeeID:    employeeID,
			Status:        domain.EntryStatus(status),
			FailureReason: failureReason.String,
			AttemptCount:  attemptCount,
		})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, mapSQLiteError(err)
	}
	// Explicitly close (rather than only relying on defer) before issuing
	// further queries via the same Querier below: q may be a *sql.Tx or a
	// *sql.DB backed by a single-connection pool (see db.go), and this
	// package's convention is to never leave a Rows cursor open across
	// another statement on the same connection.
	rows.Close()

	for i := range entries {
		payslip, err := loadPayslipTx(ctx, q, entries[i].EmployeeID, period.Year, period.Month)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				continue
			}
			return nil, err
		}
		entries[i].Payslip = payslip
	}
	return entries, nil
}

// AcquireRunLock takes the singleton payroll_run_lock row via a short-lived
// BEGIN IMMEDIATE transaction that commits or rolls back immediately — this
// is NOT a long-lived transaction held for the duration of RunPayroll. The
// crash-recovery guarantee comes from the lock row's committed value
// persisting in the database file, not from an open transaction (see the
// package-level docs on WithinTx for why holding one long transaction
// across a whole batch would break the Durability NFR).
//
// The whole BEGIN IMMEDIATE / SELECT / UPDATE-or-ROLLBACK / COMMIT sequence
// is pinned to a single physical connection via db.Conn, so no other
// statement on this *sql.DB can interleave with it and observe or mutate
// the lock row mid-sequence (relevant even though db.go already caps the
// pool at one connection: pinning removes any dependency on that cap for
// this method's correctness).
func (r *payrollRepository) AcquireRunLock(ctx context.Context, runID string) error {
	conn, err := r.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return err
	}

	var heldBy sql.NullString
	if err := conn.QueryRowContext(ctx, `SELECT held_by_run_id FROM payroll_run_lock WHERE id = 1`).Scan(&heldBy); err != nil {
		_, _ = conn.ExecContext(ctx, "ROLLBACK")
		return mapSQLiteError(err)
	}

	if heldBy.Valid && heldBy.String != runID {
		_, _ = conn.ExecContext(ctx, "ROLLBACK")
		return domain.ErrPayrollRunInProgress
	}

	if _, err := conn.ExecContext(ctx, `UPDATE payroll_run_lock SET held_by_run_id = ? WHERE id = 1`, runID); err != nil {
		_, _ = conn.ExecContext(ctx, "ROLLBACK")
		return err
	}

	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return err
	}
	return nil
}

// ReleaseRunLock clears the lock only if it's currently held by runID; a
// single UPDATE is already atomic, so no explicit transaction is needed.
// No-ops (returns nil) if the lock is held by someone else or already free.
func (r *payrollRepository) ReleaseRunLock(ctx context.Context, runID string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE payroll_run_lock SET held_by_run_id = NULL WHERE id = 1 AND held_by_run_id = ?
	`, runID)
	if err != nil {
		return mapSQLiteError(err)
	}
	return nil
}

// IsRunLockHeld reports whether the lock is held by any run at all,
// regardless of runID.
func (r *payrollRepository) IsRunLockHeld(ctx context.Context) (bool, error) {
	var heldBy sql.NullString
	err := r.db.QueryRowContext(ctx, `SELECT held_by_run_id FROM payroll_run_lock WHERE id = 1`).Scan(&heldBy)
	if err != nil {
		return false, mapSQLiteError(err)
	}
	return heldBy.Valid, nil
}
