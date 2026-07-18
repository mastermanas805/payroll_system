package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"payroll_system/internal/domain"
	"payroll_system/internal/repository"
)

// exchangeRateRepository is the modernc.org/sqlite-backed adapter for
// repository.ExchangeRateRepository.
type exchangeRateRepository struct {
	db Querier
}

// NewExchangeRateRepository constructs the real ExchangeRateRepository over
// db.
func NewExchangeRateRepository(db *sql.DB) repository.ExchangeRateRepository {
	return &exchangeRateRepository{db: db}
}

func (r *exchangeRateRepository) Save(ctx context.Context, rate *domain.ExchangeRate) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO exchange_rates (id, from_currency, to_currency, rate_micros, effective_date)
		VALUES (?, ?, ?, ?, ?)
	`,
		rate.ID,
		string(rate.FromCurrency),
		string(rate.ToCurrency),
		rate.RateMicros,
		formatTimestamp(rate.EffectiveDate),
	)
	if err != nil {
		return mapSQLiteError(err)
	}
	return nil
}

// FindRate returns the latest applicable rate for the (from, to) pair: the
// row with the greatest effective_date that is still <= asOf. Versioning
// means a later rate correction (a row with a newer effective_date) never
// changes what an already-run payroll would have resolved for an earlier
// asOf.
func (r *exchangeRateRepository) FindRate(ctx context.Context, from, to domain.Currency, asOf time.Time) (*domain.ExchangeRate, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, from_currency, to_currency, rate_micros, effective_date
		FROM exchange_rates
		WHERE from_currency = ? AND to_currency = ? AND effective_date <= ?
		ORDER BY effective_date DESC
		LIMIT 1
	`, string(from), string(to), formatTimestamp(asOf))

	var rate domain.ExchangeRate
	var fromCurrency, toCurrency, effectiveDate string
	err := row.Scan(&rate.ID, &fromCurrency, &toCurrency, &rate.RateMicros, &effectiveDate)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrExchangeRateNotFound
		}
		return nil, mapSQLiteError(err)
	}

	rate.FromCurrency = domain.Currency(fromCurrency)
	rate.ToCurrency = domain.Currency(toCurrency)
	parsed, err := parseTimestamp(effectiveDate)
	if err != nil {
		return nil, mapSQLiteError(err)
	}
	rate.EffectiveDate = parsed
	return &rate, nil
}
