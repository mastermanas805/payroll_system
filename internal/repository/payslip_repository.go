package repository

import (
	"context"

	"payroll_system/internal/domain"
)

// PayslipRepository persists generated Payslips (the payroll processor's
// read-after-write source for PayslipService).
type PayslipRepository interface {
	Save(ctx context.Context, payslip *domain.Payslip) error
	FindByEmployeeAndPeriod(ctx context.Context, employeeID string, period domain.PayPeriod) (*domain.Payslip, error)
	FindAllByEmployee(ctx context.Context, employeeID string) ([]domain.Payslip, error)
}
