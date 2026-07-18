package repository

import (
	"context"

	"payroll_system/internal/domain"
)

// EmployeeRepository persists Employee identity records.
type EmployeeRepository interface {
	Save(ctx context.Context, employee *domain.Employee) error
	FindByID(ctx context.Context, employeeID string) (*domain.Employee, error)
	// FindAll returns every Employee, for RunPayroll to enumerate the whole
	// company (a PayrollRun is always company-wide, never scoped).
	FindAll(ctx context.Context) ([]domain.Employee, error)
}
