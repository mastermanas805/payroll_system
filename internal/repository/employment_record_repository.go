package repository

import (
	"context"

	"payroll_system/internal/domain"
)

// EmploymentRecordRepository persists the append-only EmploymentRecord
// timeline. Update is used only to close a record (set EndDate) — a record's
// other fields never change once written.
type EmploymentRecordRepository interface {
	Save(ctx context.Context, record *domain.EmploymentRecord) error
	Update(ctx context.Context, record *domain.EmploymentRecord) error
	FindCurrent(ctx context.Context, employeeID string) (*domain.EmploymentRecord, error)
	FindHistory(ctx context.Context, employeeID string) ([]domain.EmploymentRecord, error)
	FindOverlapping(ctx context.Context, employeeID string, period domain.PayPeriod) ([]domain.EmploymentRecord, error)
}
