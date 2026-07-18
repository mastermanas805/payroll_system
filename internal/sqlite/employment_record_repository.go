package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"payroll_system/internal/domain"
	"payroll_system/internal/repository"
)

// isoTimestampLayout is the on-disk TEXT format used for every date/timestamp
// column this package writes (start_date, end_date, effective_date, ...).
// Deliberately time.RFC3339 (fixed-width, no fractional seconds) rather than
// RFC3339Nano: a variable-width fractional-seconds suffix would break plain
// TEXT lexicographic comparison/ORDER BY (e.g. "...:00Z" would sort after
// "...:00.5Z" even though it is chronologically later), which both
// FindOverlapping's range predicate and FindRate's "latest applicable rate"
// ORDER BY depend on. All values are normalized to UTC before formatting so
// the layout width never varies with timezone offset either.
const isoTimestampLayout = time.RFC3339

// formatTimestamp renders t as a fixed-width, UTC-normalized ISO-8601 string
// safe for TEXT column storage, equality, and lexicographic range/ORDER BY.
func formatTimestamp(t time.Time) string {
	return t.UTC().Format(isoTimestampLayout)
}

// parseTimestamp parses a value written by formatTimestamp.
func parseTimestamp(s string) (time.Time, error) {
	return time.Parse(isoTimestampLayout, s)
}

// formatTimestampPtr renders a nullable timestamp column: nil -> SQL NULL.
func formatTimestampPtr(t *time.Time) any {
	if t == nil {
		return nil
	}
	return formatTimestamp(*t)
}

// parseTimestampPtr is the inverse of formatTimestampPtr for a nullable
// column scanned into sql.NullString.
func parseTimestampPtr(s sql.NullString) (*time.Time, error) {
	if !s.Valid {
		return nil, nil
	}
	t, err := parseTimestamp(s.String)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// rowScanner is satisfied by both *sql.Row and *sql.Rows, letting a single
// scan helper serve single-row and multi-row queries alike.
type rowScanner interface {
	Scan(dest ...any) error
}

// employmentRecordRepository is the modernc.org/sqlite-backed adapter for
// repository.EmploymentRecordRepository.
type employmentRecordRepository struct {
	db Querier
}

// NewEmploymentRecordRepository constructs the real EmploymentRecordRepository
// over db.
func NewEmploymentRecordRepository(db *sql.DB) repository.EmploymentRecordRepository {
	return &employmentRecordRepository{db: db}
}

const employmentRecordColumns = `id, employee_id, emp_type, comp_amount_minor, comp_currency, comp_basis, jurisdiction_id, start_date, end_date`

func scanEmploymentRecord(s rowScanner) (*domain.EmploymentRecord, error) {
	var rec domain.EmploymentRecord
	var empType, compCurrency, compBasis, startDate string
	var endDate sql.NullString

	err := s.Scan(
		&rec.ID,
		&rec.EmployeeID,
		&empType,
		&rec.Comp.BaseAmount.AmountMinor,
		&compCurrency,
		&compBasis,
		&rec.JurisdictionID,
		&startDate,
		&endDate,
	)
	if err != nil {
		return nil, err
	}

	rec.EmpType = domain.EmployeeType(empType)
	rec.Comp.BaseAmount.Currency = domain.Currency(compCurrency)
	rec.Comp.Basis = domain.CompensationBasis(compBasis)

	start, err := parseTimestamp(startDate)
	if err != nil {
		return nil, err
	}
	rec.StartDate = start

	end, err := parseTimestampPtr(endDate)
	if err != nil {
		return nil, err
	}
	rec.EndDate = end

	return &rec, nil
}

func (r *employmentRecordRepository) Save(ctx context.Context, record *domain.EmploymentRecord) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO employment_records (`+employmentRecordColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		record.ID,
		record.EmployeeID,
		string(record.EmpType),
		record.Comp.BaseAmount.AmountMinor,
		string(record.Comp.BaseAmount.Currency),
		string(record.Comp.Basis),
		record.JurisdictionID,
		formatTimestamp(record.StartDate),
		formatTimestampPtr(record.EndDate),
	)
	if err != nil {
		return mapSQLiteError(err)
	}
	return nil
}

// Update is used only to close a record (set EndDate) — every other column is
// left untouched, matching the append-only timeline contract.
func (r *employmentRecordRepository) Update(ctx context.Context, record *domain.EmploymentRecord) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE employment_records
		SET end_date = ?
		WHERE id = ?
	`, formatTimestampPtr(record.EndDate), record.ID)
	if err != nil {
		return mapSQLiteError(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return mapSQLiteError(err)
	}
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *employmentRecordRepository) FindCurrent(ctx context.Context, employeeID string) (*domain.EmploymentRecord, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT `+employmentRecordColumns+`
		FROM employment_records
		WHERE employee_id = ? AND end_date IS NULL
		ORDER BY start_date DESC
		LIMIT 1
	`, employeeID)

	rec, err := scanEmploymentRecord(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNoActiveEmployment
		}
		return nil, mapSQLiteError(err)
	}
	return rec, nil
}

func (r *employmentRecordRepository) FindHistory(ctx context.Context, employeeID string) ([]domain.EmploymentRecord, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+employmentRecordColumns+`
		FROM employment_records
		WHERE employee_id = ?
		ORDER BY start_date ASC
	`, employeeID)
	if err != nil {
		return nil, mapSQLiteError(err)
	}
	defer rows.Close()

	records := make([]domain.EmploymentRecord, 0)
	for rows.Next() {
		rec, err := scanEmploymentRecord(rows)
		if err != nil {
			return nil, mapSQLiteError(err)
		}
		records = append(records, *rec)
	}
	if err := rows.Err(); err != nil {
		return nil, mapSQLiteError(err)
	}
	return records, nil
}

// FindOverlapping returns every record for employeeID whose half-open
// [StartDate, EndDate) window intersects the half-open [period.Start,
// period.End) window at all: start_date < period.End AND (end_date IS NULL OR
// end_date > period.Start).
func (r *employmentRecordRepository) FindOverlapping(ctx context.Context, employeeID string, period domain.PayPeriod) ([]domain.EmploymentRecord, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+employmentRecordColumns+`
		FROM employment_records
		WHERE employee_id = ? AND start_date < ? AND (end_date IS NULL OR end_date > ?)
		ORDER BY start_date ASC
	`, employeeID, formatTimestamp(period.End), formatTimestamp(period.Start))
	if err != nil {
		return nil, mapSQLiteError(err)
	}
	defer rows.Close()

	records := make([]domain.EmploymentRecord, 0)
	for rows.Next() {
		rec, err := scanEmploymentRecord(rows)
		if err != nil {
			return nil, mapSQLiteError(err)
		}
		records = append(records, *rec)
	}
	if err := rows.Err(); err != nil {
		return nil, mapSQLiteError(err)
	}
	return records, nil
}
