package repository

import (
	"context"

	"payroll_system/internal/domain"
)

// ReimbursementRepository persists pre-approved reimbursements.
type ReimbursementRepository interface {
	Save(ctx context.Context, reimbursement *domain.Reimbursement) error
	FindByEmployeeAndPeriod(ctx context.Context, employeeID string, period domain.PayPeriod) ([]domain.Reimbursement, error)
}

// ArrearsAdjustmentRepository persists retroactive salary corrections. It
// lives alongside ReimbursementRepository since both are pipeline
// "addition" sources consumed the same way by the payroll processor.
type ArrearsAdjustmentRepository interface {
	Save(ctx context.Context, adjustment *domain.ArrearsAdjustment) error
	Update(ctx context.Context, adjustment *domain.ArrearsAdjustment) error
	FindPendingByEmployee(ctx context.Context, employeeID string) ([]domain.ArrearsAdjustment, error)
}
