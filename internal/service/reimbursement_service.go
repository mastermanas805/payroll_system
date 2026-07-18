package service

import (
	"context"

	"payroll_system/internal/domain"
	"payroll_system/internal/platform/idgen"
	"payroll_system/internal/repository"
)

// ReimbursementService handles pre-approved reimbursements only; this system
// does not own an approval workflow. Owned by track 2c (alongside the
// PayComponent pipeline's ReimbursementAddition, which consumes the same
// domain.Reimbursement records this service persists).
type ReimbursementService interface {
	SubmitReimbursement(ctx context.Context, employeeID string, amount domain.Money, category string, period domain.PayPeriod) (*domain.Reimbursement, error)
	GetReimbursements(ctx context.Context, employeeID string, period domain.PayPeriod) ([]domain.Reimbursement, error)
}

// reimbursementService is the concrete ReimbursementService implementation.
// It depends only on the repository.ReimbursementRepository port (never on
// internal/sqlite directly), per the layering rule in the project layout.
type reimbursementService struct {
	repo repository.ReimbursementRepository
}

// NewReimbursementService constructs a ReimbursementService backed by the
// given repository.
func NewReimbursementService(repo repository.ReimbursementRepository) ReimbursementService {
	return &reimbursementService{repo: repo}
}

// SubmitReimbursement records a pre-approved reimbursement for an employee in
// a given pay period. There is no approval workflow here — the caller is
// expected to have already approved the amount/category out-of-band.
func (s *reimbursementService) SubmitReimbursement(ctx context.Context, employeeID string, amount domain.Money, category string, period domain.PayPeriod) (*domain.Reimbursement, error) {
	reimbursement := &domain.Reimbursement{
		ID:         idgen.New(),
		EmployeeID: employeeID,
		Amount:     amount,
		Category:   category,
		Period:     period,
	}
	if err := s.repo.Save(ctx, reimbursement); err != nil {
		return nil, err
	}
	return reimbursement, nil
}

// GetReimbursements returns every reimbursement recorded for an employee in a
// given pay period — the same records the PayComponentPipeline's
// ReimbursementAddition consumes via PayComponentContext.Reimbursements.
func (s *reimbursementService) GetReimbursements(ctx context.Context, employeeID string, period domain.PayPeriod) ([]domain.Reimbursement, error) {
	return s.repo.FindByEmployeeAndPeriod(ctx, employeeID, period)
}
