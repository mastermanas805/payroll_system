package service

import (
	"context"
	"math"
	"time"

	"payroll_system/internal/domain"
	"payroll_system/internal/platform/idgen"
	"payroll_system/internal/repository"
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

// jurisdictionService is the concrete JurisdictionService implementation.
// Owned by track 2a.
type jurisdictionService struct {
	jurisdictions repository.JurisdictionRepository
	rates         repository.ExchangeRateRepository
}

// NewJurisdictionService wires a JurisdictionService against its repository
// ports.
func NewJurisdictionService(jurisdictions repository.JurisdictionRepository, rates repository.ExchangeRateRepository) JurisdictionService {
	return &jurisdictionService{jurisdictions: jurisdictions, rates: rates}
}

// CreateJurisdiction creates a new Jurisdiction. name maps onto
// domain.Jurisdiction.Region (the domain struct has no separate "Name"
// field — Region is the human-readable identifier).
func (s *jurisdictionService) CreateJurisdiction(ctx context.Context, name string, currency domain.Currency, tax domain.TaxRule, pf domain.PFRule, insurance domain.InsuranceRule) (*domain.Jurisdiction, error) {
	jurisdiction := &domain.Jurisdiction{
		ID:             idgen.New(),
		Region:         name,
		PayoutCurrency: currency,
		Tax:            tax,
		PF:             pf,
		Insurance:      insurance,
	}
	if err := s.jurisdictions.Save(ctx, jurisdiction); err != nil {
		return nil, err
	}
	return jurisdiction, nil
}

// UpdateRules replaces a Jurisdiction's Tax/PF/Insurance rules in place. This
// mutates the Jurisdiction's config, not the append-only EmploymentRecord
// timeline — jurisdictions are shared config, not per-employee history.
func (s *jurisdictionService) UpdateRules(ctx context.Context, jurisdictionID string, tax domain.TaxRule, pf domain.PFRule, insurance domain.InsuranceRule) error {
	jurisdiction, err := s.jurisdictions.FindByID(ctx, jurisdictionID)
	if err != nil {
		return err
	}
	if jurisdiction == nil {
		return domain.ErrJurisdictionNotFound
	}
	jurisdiction.Tax = tax
	jurisdiction.PF = pf
	jurisdiction.Insurance = insurance
	return s.jurisdictions.Update(ctx, jurisdiction)
}

// GetJurisdiction returns a Jurisdiction by ID, wrapping a "nothing found"
// repository result into domain.ErrJurisdictionNotFound.
func (s *jurisdictionService) GetJurisdiction(ctx context.Context, jurisdictionID string) (*domain.Jurisdiction, error) {
	jurisdiction, err := s.jurisdictions.FindByID(ctx, jurisdictionID)
	if err != nil {
		return nil, err
	}
	if jurisdiction == nil {
		return nil, domain.ErrJurisdictionNotFound
	}
	return jurisdiction, nil
}

// SetExchangeRate files a new versioned ExchangeRate. rate is converted to
// RateMicros (rate * 1,000,000) so every later conversion stays integer math
// until Money.ConvertUsing's single rounding point; rounding happens here,
// exactly once, at the point rate (a float64) is turned into RateMicros
// (an int64).
func (s *jurisdictionService) SetExchangeRate(ctx context.Context, from, to domain.Currency, rate float64, effectiveDate time.Time) (*domain.ExchangeRate, error) {
	rateMicros := int64(math.Round(rate * 1_000_000))
	exchangeRate := &domain.ExchangeRate{
		ID:            idgen.New(),
		FromCurrency:  from,
		ToCurrency:    to,
		RateMicros:    rateMicros,
		EffectiveDate: effectiveDate,
	}
	if err := s.rates.Save(ctx, exchangeRate); err != nil {
		return nil, err
	}
	return exchangeRate, nil
}

// GetExchangeRate returns the ExchangeRate in effect as of asOf, wrapping a
// "nothing found" repository result into domain.ErrExchangeRateNotFound.
func (s *jurisdictionService) GetExchangeRate(ctx context.Context, from, to domain.Currency, asOf time.Time) (*domain.ExchangeRate, error) {
	rate, err := s.rates.FindRate(ctx, from, to, asOf)
	if err != nil {
		return nil, err
	}
	if rate == nil {
		return nil, domain.ErrExchangeRateNotFound
	}
	return rate, nil
}
