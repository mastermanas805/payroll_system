package service

import (
	"context"

	"payroll_system/internal/domain"
	"payroll_system/internal/repository"
)

// PayslipService is the read side over generated Payslips. Owned by track 2d.
type PayslipService interface {
	GetPayslip(ctx context.Context, employeeID string, period domain.PayPeriod) (*domain.Payslip, error)
	ListPayslips(ctx context.Context, employeeID string) ([]domain.Payslip, error)
}

// payslipService is the concrete PayslipService: a thin read-only wrapper
// over PayslipRepository, which PayrollProcessor writes through as it
// generates each Payslip during RunPayroll/RetryPayrollRun.
type payslipService struct {
	payslipRepo repository.PayslipRepository
}

// NewPayslipService builds the concrete PayslipService.
func NewPayslipService(payslipRepo repository.PayslipRepository) PayslipService {
	return &payslipService{payslipRepo: payslipRepo}
}

// GetPayslip implements PayslipService.
func (s *payslipService) GetPayslip(ctx context.Context, employeeID string, period domain.PayPeriod) (*domain.Payslip, error) {
	return s.payslipRepo.FindByEmployeeAndPeriod(ctx, employeeID, period)
}

// ListPayslips implements PayslipService.
func (s *payslipService) ListPayslips(ctx context.Context, employeeID string) ([]domain.Payslip, error) {
	return s.payslipRepo.FindAllByEmployee(ctx, employeeID)
}
