package service

import (
	"context"

	"payroll_system/internal/domain"
)

// ReimbursementService handles pre-approved reimbursements only; this system
// does not own an approval workflow. Owned by track 2c (alongside the
// PayComponent pipeline's ReimbursementAddition, which consumes the same
// domain.Reimbursement records this service persists).
type ReimbursementService interface {
	SubmitReimbursement(ctx context.Context, employeeID string, amount domain.Money, category string, period domain.PayPeriod) (*domain.Reimbursement, error)
	GetReimbursements(ctx context.Context, employeeID string, period domain.PayPeriod) ([]domain.Reimbursement, error)
}
