package repository

import (
	"context"

	"payroll_system/internal/domain"
)

// JurisdictionRepository persists country rule/config admin data.
type JurisdictionRepository interface {
	Save(ctx context.Context, jurisdiction *domain.Jurisdiction) error
	Update(ctx context.Context, jurisdiction *domain.Jurisdiction) error
	FindByID(ctx context.Context, jurisdictionID string) (*domain.Jurisdiction, error)
}
