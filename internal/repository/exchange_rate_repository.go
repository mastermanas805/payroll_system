package repository

import (
	"context"
	"time"

	"payroll_system/internal/domain"
)

// ExchangeRateRepository persists versioned ExchangeRate rows and looks them
// up as-of a given date so a later rate correction never changes a
// historical payslip.
type ExchangeRateRepository interface {
	Save(ctx context.Context, rate *domain.ExchangeRate) error
	FindRate(ctx context.Context, from, to domain.Currency, asOf time.Time) (*domain.ExchangeRate, error)
}
