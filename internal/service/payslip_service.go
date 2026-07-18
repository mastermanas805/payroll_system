package service

import (
	"context"

	"payroll_system/internal/domain"
)

// PayslipService is the read side over generated Payslips. Owned by track 2d.
type PayslipService interface {
	GetPayslip(ctx context.Context, employeeID string, period domain.PayPeriod) (*domain.Payslip, error)
	ListPayslips(ctx context.Context, employeeID string) ([]domain.Payslip, error)
}
