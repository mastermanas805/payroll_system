package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"payroll_system/internal/domain"
	"payroll_system/internal/repository"
)

// employeeRepository is the modernc.org/sqlite-backed adapter for
// repository.EmployeeRepository.
type employeeRepository struct {
	db Querier
}

// NewEmployeeRepository constructs the real EmployeeRepository over db.
func NewEmployeeRepository(db *sql.DB) repository.EmployeeRepository {
	return &employeeRepository{db: db}
}

func (r *employeeRepository) Save(ctx context.Context, employee *domain.Employee) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO employees (id, name, email, phone)
		VALUES (?, ?, ?, ?)
	`,
		employee.ID,
		employee.Name,
		employee.Contact.Email,
		employee.Contact.Phone,
	)
	if err != nil {
		return mapSQLiteError(err)
	}
	return nil
}

func (r *employeeRepository) FindByID(ctx context.Context, employeeID string) (*domain.Employee, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, name, email, phone
		FROM employees
		WHERE id = ?
	`, employeeID)

	var e domain.Employee
	if err := row.Scan(&e.ID, &e.Name, &e.Contact.Email, &e.Contact.Phone); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, mapSQLiteError(err)
	}
	return &e, nil
}

// FindAll returns every Employee, for RunPayroll to enumerate the whole
// company (a PayrollRun is always company-wide, never scoped).
func (r *employeeRepository) FindAll(ctx context.Context) ([]domain.Employee, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, name, email, phone
		FROM employees
		ORDER BY id
	`)
	if err != nil {
		return nil, mapSQLiteError(err)
	}
	defer rows.Close()

	employees := make([]domain.Employee, 0)
	for rows.Next() {
		var e domain.Employee
		if err := rows.Scan(&e.ID, &e.Name, &e.Contact.Email, &e.Contact.Phone); err != nil {
			return nil, mapSQLiteError(err)
		}
		employees = append(employees, e)
	}
	if err := rows.Err(); err != nil {
		return nil, mapSQLiteError(err)
	}
	return employees, nil
}
