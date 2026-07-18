package service

import (
	"context"
	"time"

	"payroll_system/internal/domain"
)

// JurisdictionService is country rule/config admin: Jurisdiction CRUD plus
// ExchangeRate management. Owned by track 2a.
type JurisdictionService interface {
	CreateJurisdiction(ctx context.Context, name string, currency domain.Currency, tax domain.TaxRule, pf domain.PFRule, insurance domain.InsuranceRule) (*domain.Jurisdiction, error)
	UpdateRules(ctx context.Context, jurisdictionID string, tax domain.TaxRule, pf domain.PFRule, insurance domain.InsuranceRule) error
	GetJurisdiction(ctx context.Context, jurisdictionID string) (*domain.Jurisdiction, error)
	SetExchangeRate(ctx context.Context, from, to domain.Currency, rate float64, effectiveDate time.Time) (*domain.ExchangeRate, error)
	GetExchangeRate(ctx context.Context, from, to domain.Currency, asOf time.Time) (*domain.ExchangeRate, error)
}
