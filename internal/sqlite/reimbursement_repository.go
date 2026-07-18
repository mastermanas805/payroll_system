package sqlite

import (
	"context"
	"database/sql"
	"time"

	"payroll_system/internal/domain"
	"payroll_system/internal/repository"
)

// payPeriodStart returns the first instant (UTC) of the given calendar
// month/year. Shared by every repository in this file (and
// timesheet_repository.go) that reconstructs a domain.PayPeriod from the
// period_year/period_month columns stored on disk: only the year/month is
// persisted, so Start/End are always rebuilt as UTC month boundaries on
// read, regardless of what timezone the original PayPeriod.Start carried
// when it was saved.
func payPeriodStart(year, month int) time.Time {
	return time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
}

// ---------------------------------------------------------------------
// ReimbursementRepository
// ---------------------------------------------------------------------

// reimbursementRepository is the SQLite-backed adapter for
// repository.ReimbursementRepository.
type reimbursementRepository struct {
	db Querier
}

// NewReimbursementRepository constructs a repository.ReimbursementRepository
// backed by the given *sql.DB (which satisfies the Querier interface).
func NewReimbursementRepository(db *sql.DB) repository.ReimbursementRepository {
	return &reimbursementRepository{db: db}
}

// Save inserts a new reimbursement row. Reimbursements are append-only —
// there is no update path in the interface — so multiple distinct
// reimbursements (distinct IDs) for the same employee+period all persist
// independently rather than replacing one another.
func (r *reimbursementRepository) Save(ctx context.Context, reimbursement *domain.Reimbursement) error {
	const query = `
		INSERT INTO reimbursements (id, employee_id, amount_minor, currency, category, period_year, period_month)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`
	_, err := r.db.ExecContext(ctx, query,
		reimbursement.ID,
		reimbursement.EmployeeID,
		reimbursement.Amount.AmountMinor,
		string(reimbursement.Amount.Currency),
		reimbursement.Category,
		reimbursement.Period.Year,
		reimbursement.Period.Month,
	)
	if err != nil {
		return mapSQLiteError(err)
	}
	return nil
}

// FindByEmployeeAndPeriod returns every reimbursement for the given
// employee+period (there may be several, e.g. travel + meals in the same
// month), ordered by id for deterministic results.
func (r *reimbursementRepository) FindByEmployeeAndPeriod(ctx context.Context, employeeID string, period domain.PayPeriod) ([]domain.Reimbursement, error) {
	const query = `
		SELECT id, employee_id, amount_minor, currency, category, period_year, period_month
		FROM reimbursements
		WHERE employee_id = ? AND period_year = ? AND period_month = ?
		ORDER BY id
	`
	rows, err := r.db.QueryContext(ctx, query, employeeID, period.Year, period.Month)
	if err != nil {
		return nil, mapSQLiteError(err)
	}
	defer rows.Close()

	var results []domain.Reimbursement
	for rows.Next() {
		var (
			re          domain.Reimbursement
			currency    string
			year, month int
		)
		if err := rows.Scan(&re.ID, &re.EmployeeID, &re.Amount.AmountMinor, &currency, &re.Category, &year, &month); err != nil {
			return nil, mapSQLiteError(err)
		}
		re.Amount.Currency = domain.Currency(currency)
		re.Period = domain.PayPeriod{
			Year:  year,
			Month: month,
			Start: payPeriodStart(year, month),
			End:   payPeriodStart(year, month).AddDate(0, 1, 0),
		}
		results = append(results, re)
	}
	if err := rows.Err(); err != nil {
		return nil, mapSQLiteError(err)
	}
	return results, nil
}

// ---------------------------------------------------------------------
// ArrearsAdjustmentRepository
// ---------------------------------------------------------------------

// arrearsAdjustmentRepository is the SQLite-backed adapter for
// repository.ArrearsAdjustmentRepository.
type arrearsAdjustmentRepository struct {
	db Querier
}

// NewArrearsAdjustmentRepository constructs a
// repository.ArrearsAdjustmentRepository backed by the given *sql.DB (which
// satisfies the Querier interface).
func NewArrearsAdjustmentRepository(db *sql.DB) repository.ArrearsAdjustmentRepository {
	return &arrearsAdjustmentRepository{db: db}
}

// Save inserts a new arrears adjustment row (created Pending; the Update
// method owns the Pending -> Applied transition).
func (r *arrearsAdjustmentRepository) Save(ctx context.Context, adjustment *domain.ArrearsAdjustment) error {
	const query = `
		INSERT INTO arrears_adjustments (
			id, employee_id, corrected_record_id, origin_period_year, origin_period_month,
			amount_minor, currency, reason, status, applied_in_run_id
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`
	_, err := r.db.ExecContext(ctx, query,
		adjustment.ID,
		adjustment.EmployeeID,
		adjustment.CorrectedRecordID,
		adjustment.OriginPeriod.Year,
		adjustment.OriginPeriod.Month,
		adjustment.Amount.AmountMinor,
		string(adjustment.Amount.Currency),
		adjustment.Reason,
		string(adjustment.Status),
		nullableString(adjustment.AppliedInRunID),
	)
	if err != nil {
		return mapSQLiteError(err)
	}
	return nil
}

// Update rewrites every mutable column of an existing arrears adjustment,
// keyed by id. This is how a Pending adjustment transitions to Applied with
// applied_in_run_id set once a payroll run consumes it. Returns
// domain.ErrNotFound if no row with that id exists.
func (r *arrearsAdjustmentRepository) Update(ctx context.Context, adjustment *domain.ArrearsAdjustment) error {
	const query = `
		UPDATE arrears_adjustments SET
			employee_id = ?,
			corrected_record_id = ?,
			origin_period_year = ?,
			origin_period_month = ?,
			amount_minor = ?,
			currency = ?,
			reason = ?,
			status = ?,
			applied_in_run_id = ?
		WHERE id = ?
	`
	result, err := r.db.ExecContext(ctx, query,
		adjustment.EmployeeID,
		adjustment.CorrectedRecordID,
		adjustment.OriginPeriod.Year,
		adjustment.OriginPeriod.Month,
		adjustment.Amount.AmountMinor,
		string(adjustment.Amount.Currency),
		adjustment.Reason,
		string(adjustment.Status),
		nullableString(adjustment.AppliedInRunID),
		adjustment.ID,
	)
	if err != nil {
		return mapSQLiteError(err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return mapSQLiteError(err)
	}
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// FindPendingByEmployee returns only rows with status PENDING for the given
// employee; APPLIED rows never come back from this query, so once Update
// flips a row to Applied it drops out of subsequent calls.
func (r *arrearsAdjustmentRepository) FindPendingByEmployee(ctx context.Context, employeeID string) ([]domain.ArrearsAdjustment, error) {
	const query = `
		SELECT id, employee_id, corrected_record_id, origin_period_year, origin_period_month,
			amount_minor, currency, reason, status, applied_in_run_id
		FROM arrears_adjustments
		WHERE employee_id = ? AND status = ?
		ORDER BY id
	`
	rows, err := r.db.QueryContext(ctx, query, employeeID, string(domain.ArrearsPending))
	if err != nil {
		return nil, mapSQLiteError(err)
	}
	defer rows.Close()

	var results []domain.ArrearsAdjustment
	for rows.Next() {
		var (
			adj            domain.ArrearsAdjustment
			currency       string
			status         string
			year, month    int
			appliedInRunID sql.NullString
		)
		if err := rows.Scan(
			&adj.ID, &adj.EmployeeID, &adj.CorrectedRecordID, &year, &month,
			&adj.Amount.AmountMinor, &currency, &adj.Reason, &status, &appliedInRunID,
		); err != nil {
			return nil, mapSQLiteError(err)
		}
		adj.Amount.Currency = domain.Currency(currency)
		adj.Status = domain.ArrearsStatus(status)
		adj.OriginPeriod = domain.PayPeriod{
			Year:  year,
			Month: month,
			Start: payPeriodStart(year, month),
			End:   payPeriodStart(year, month).AddDate(0, 1, 0),
		}
		if appliedInRunID.Valid {
			v := appliedInRunID.String
			adj.AppliedInRunID = &v
		}
		results = append(results, adj)
	}
	if err := rows.Err(); err != nil {
		return nil, mapSQLiteError(err)
	}
	return results, nil
}

// nullableString converts a possibly-nil *string into a driver-friendly
// value: nil stays nil (-> SQL NULL), a non-nil pointer is dereferenced.
func nullableString(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}
