package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"payroll_system/internal/domain"
)

// esFakeJurisdictionRepository is a hand-rolled in-memory fake.
type esFakeJurisdictionRepository struct {
	byID map[string]*domain.Jurisdiction
}

func newEsFakeJurisdictionRepository() *esFakeJurisdictionRepository {
	return &esFakeJurisdictionRepository{byID: map[string]*domain.Jurisdiction{}}
}

func (f *esFakeJurisdictionRepository) Save(ctx context.Context, j *domain.Jurisdiction) error {
	cp := *j
	f.byID[j.ID] = &cp
	return nil
}

func (f *esFakeJurisdictionRepository) Update(ctx context.Context, j *domain.Jurisdiction) error {
	cp := *j
	f.byID[j.ID] = &cp
	return nil
}

func (f *esFakeJurisdictionRepository) FindByID(ctx context.Context, jurisdictionID string) (*domain.Jurisdiction, error) {
	j, ok := f.byID[jurisdictionID]
	if !ok {
		return nil, nil
	}
	cp := *j
	return &cp, nil
}

// esFakeExchangeRateRepository picks the latest EffectiveDate not after asOf,
// mirroring a versioned "as-of" lookup.
type esFakeExchangeRateRepository struct {
	rates []domain.ExchangeRate
}

func (f *esFakeExchangeRateRepository) Save(ctx context.Context, r *domain.ExchangeRate) error {
	f.rates = append(f.rates, *r)
	return nil
}

func (f *esFakeExchangeRateRepository) FindRate(ctx context.Context, from, to domain.Currency, asOf time.Time) (*domain.ExchangeRate, error) {
	var best *domain.ExchangeRate
	for i := range f.rates {
		r := f.rates[i]
		if r.FromCurrency != from || r.ToCurrency != to {
			continue
		}
		if r.EffectiveDate.After(asOf) {
			continue
		}
		if best == nil || r.EffectiveDate.After(best.EffectiveDate) {
			rc := r
			best = &rc
		}
	}
	if best == nil {
		return nil, nil
	}
	return best, nil
}

func newJurisdictionHarness() (JurisdictionService, *esFakeJurisdictionRepository, *esFakeExchangeRateRepository) {
	jurisdictions := newEsFakeJurisdictionRepository()
	rates := &esFakeExchangeRateRepository{}
	return NewJurisdictionService(jurisdictions, rates), jurisdictions, rates
}

func TestCreateJurisdiction(t *testing.T) {
	svc, jurisdictions, _ := newJurisdictionHarness()

	j, err := svc.CreateJurisdiction(context.Background(), "United States", "USD",
		domain.TaxRule{Bps: 2000}, domain.PFRule{Bps: 1200}, domain.InsuranceRule{Premium: domain.Money{AmountMinor: 5000, Currency: "USD"}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if j.ID == "" {
		t.Fatal("expected a generated ID")
	}
	if j.Region != "United States" {
		t.Fatalf("expected name to map onto Region, got %v", j.Region)
	}
	if j.PayoutCurrency != "USD" {
		t.Fatalf("expected PayoutCurrency USD, got %v", j.PayoutCurrency)
	}
	if _, ok := jurisdictions.byID[j.ID]; !ok {
		t.Fatal("expected jurisdiction to be persisted")
	}
}

func TestUpdateRules(t *testing.T) {
	svc, jurisdictions, _ := newJurisdictionHarness()
	j, err := svc.CreateJurisdiction(context.Background(), "India", "INR", domain.TaxRule{Bps: 1000}, domain.PFRule{Bps: 800}, domain.InsuranceRule{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	newTax := domain.TaxRule{Bps: 1500}
	newPF := domain.PFRule{Bps: 900}
	newInsurance := domain.InsuranceRule{Premium: domain.Money{AmountMinor: 100, Currency: "INR"}}
	if err := svc.UpdateRules(context.Background(), j.ID, newTax, newPF, newInsurance); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	updated := jurisdictions.byID[j.ID]
	if updated.Tax != newTax || updated.PF != newPF || updated.Insurance != newInsurance {
		t.Fatalf("expected rules to be updated, got %+v", updated)
	}
	// Region/PayoutCurrency must be untouched by a rules update.
	if updated.Region != "India" || updated.PayoutCurrency != "INR" {
		t.Fatalf("expected Region/PayoutCurrency unchanged, got %+v", updated)
	}
}

func TestUpdateRules_NotFound(t *testing.T) {
	svc, _, _ := newJurisdictionHarness()
	err := svc.UpdateRules(context.Background(), "no-such-jurisdiction", domain.TaxRule{}, domain.PFRule{}, domain.InsuranceRule{})
	if !errors.Is(err, domain.ErrJurisdictionNotFound) {
		t.Fatalf("expected ErrJurisdictionNotFound, got %v", err)
	}
}

func TestGetJurisdiction_NotFound(t *testing.T) {
	svc, _, _ := newJurisdictionHarness()
	_, err := svc.GetJurisdiction(context.Background(), "no-such-jurisdiction")
	if !errors.Is(err, domain.ErrJurisdictionNotFound) {
		t.Fatalf("expected ErrJurisdictionNotFound, got %v", err)
	}
}

func TestSetExchangeRate_ConvertsRateToMicros(t *testing.T) {
	svc, _, rates := newJurisdictionHarness()

	effectiveDate := utcDate(2026, 7, 1)
	rate, err := svc.SetExchangeRate(context.Background(), "USD", "INR", 83.25, effectiveDate)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rate.RateMicros != 83_250_000 {
		t.Fatalf("expected RateMicros 83250000, got %d", rate.RateMicros)
	}
	if rate.FromCurrency != "USD" || rate.ToCurrency != "INR" {
		t.Fatalf("expected USD->INR, got %v->%v", rate.FromCurrency, rate.ToCurrency)
	}
	if len(rates.rates) != 1 {
		t.Fatalf("expected exactly one stored rate, got %d", len(rates.rates))
	}
}

func TestGetExchangeRate_ReturnsLatestAsOf(t *testing.T) {
	svc, _, _ := newJurisdictionHarness()

	if _, err := svc.SetExchangeRate(context.Background(), "USD", "INR", 82.0, utcDate(2026, 1, 1)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := svc.SetExchangeRate(context.Background(), "USD", "INR", 83.5, utcDate(2026, 6, 1)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got, err := svc.GetExchangeRate(context.Background(), "USD", "INR", utcDate(2026, 7, 1))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.RateMicros != 83_500_000 {
		t.Fatalf("expected the later (as-of) rate 83.5, got RateMicros=%d", got.RateMicros)
	}
}

func TestGetExchangeRate_NotFound(t *testing.T) {
	svc, _, _ := newJurisdictionHarness()
	_, err := svc.GetExchangeRate(context.Background(), "USD", "EUR", utcDate(2026, 7, 1))
	if !errors.Is(err, domain.ErrExchangeRateNotFound) {
		t.Fatalf("expected ErrExchangeRateNotFound, got %v", err)
	}
}
