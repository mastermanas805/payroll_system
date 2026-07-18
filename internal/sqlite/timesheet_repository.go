package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"payroll_system/internal/domain"
	"payroll_system/internal/repository"
)

// submittedAtLayout is the on-disk TEXT format for timesheets.submitted_at:
// RFC3339Nano in UTC, matching the ISO-8601 TEXT timestamp convention called
// out in the readme's DB tooling paragraph.
const submittedAtLayout = time.RFC3339Nano

// timesheetRepository is the SQLite-backed adapter for
// repository.TimesheetRepository.
type timesheetRepository struct {
	db Querier
}

// NewTimesheetRepository constructs a repository.TimesheetRepository backed
// by the given *sql.DB (which satisfies the Querier interface).
func NewTimesheetRepository(db *sql.DB) repository.TimesheetRepository {
	return &timesheetRepository{db: db}
}

// Save upserts by (employee_id, period_year, period_month): submitting hours
// twice for the same employee+period replaces the prior row (id,
// total_hours, submitted_at all take the new values) rather than creating a
// duplicate, per the interface's doc comment.
func (r *timesheetRepository) Save(ctx context.Context, timesheet *domain.Timesheet) error {
	const query = `
		INSERT INTO timesheets (id, employee_id, period_year, period_month, total_hours, submitted_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (employee_id, period_year, period_month) DO UPDATE SET
			id = excluded.id,
			total_hours = excluded.total_hours,
			submitted_at = excluded.submitted_at
	`
	_, err := r.db.ExecContext(ctx, query,
		timesheet.ID,
		timesheet.EmployeeID,
		timesheet.Period.Year,
		timesheet.Period.Month,
		timesheet.TotalHours,
		timesheet.SubmittedAt.UTC().Format(submittedAtLayout),
	)
	if err != nil {
		return mapSQLiteError(err)
	}
	return nil
}

// FindByEmployeeAndPeriod looks up by (employee_id, period_year,
// period_month); only the year/month component of period is significant,
// consistent with the schema's period_year/period_month columns.
func (r *timesheetRepository) FindByEmployeeAndPeriod(ctx context.Context, employeeID string, period domain.PayPeriod) (*domain.Timesheet, error) {
	const query = `
		SELECT id, employee_id, period_year, period_month, total_hours, submitted_at
		FROM timesheets
		WHERE employee_id = ? AND period_year = ? AND period_month = ?
	`
	row := r.db.QueryRowContext(ctx, query, employeeID, period.Year, period.Month)

	var (
		ts              domain.Timesheet
		year, month     int
		submittedAtText string
	)
	if err := row.Scan(&ts.ID, &ts.EmployeeID, &year, &month, &ts.TotalHours, &submittedAtText); err != nil {
		if err == sql.ErrNoRows {
			return nil, domain.ErrNotFound
		}
		return nil, mapSQLiteError(err)
	}

	submittedAt, err := time.Parse(submittedAtLayout, submittedAtText)
	if err != nil {
		return nil, fmt.Errorf("sqlite: parse timesheets.submitted_at %q: %w", submittedAtText, err)
	}

	ts.Period = domain.PayPeriod{
		Year:  year,
		Month: month,
		Start: payPeriodStart(year, month),
		End:   payPeriodStart(year, month).AddDate(0, 1, 0),
	}
	ts.SubmittedAt = submittedAt
	return &ts, nil
}
