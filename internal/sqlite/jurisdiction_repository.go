package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"payroll_system/internal/domain"
	"payroll_system/internal/repository"
)

// jurisdictionRepository is the modernc.org/sqlite-backed adapter for
// repository.JurisdictionRepository.
type jurisdictionRepository struct {
	db Querier
}

// NewJurisdictionRepository constructs the real JurisdictionRepository over
// db. The field is stored as the narrower Querier interface (not *sql.DB) so
// this repository works identically whether called standalone or from inside
// a TxManager.WithinTx callback.
func NewJurisdictionRepository(db *sql.DB) repository.JurisdictionRepository {
	return &jurisdictionRepository{db: db}
}

func (r *jurisdictionRepository) Save(ctx context.Context, jurisdiction *domain.Jurisdiction) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO jurisdictions
			(id, region, payout_currency, tax_bps, pf_bps, insurance_premium_minor, insurance_currency)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`,
		jurisdiction.ID,
		jurisdiction.Region,
		string(jurisdiction.PayoutCurrency),
		jurisdiction.Tax.Bps,
		jurisdiction.PF.Bps,
		jurisdiction.Insurance.Premium.AmountMinor,
		string(jurisdiction.Insurance.Premium.Currency),
	)
	if err != nil {
		return mapSQLiteError(err)
	}
	return nil
}

func (r *jurisdictionRepository) Update(ctx context.Context, jurisdiction *domain.Jurisdiction) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE jurisdictions
		SET region = ?, payout_currency = ?, tax_bps = ?, pf_bps = ?,
		    insurance_premium_minor = ?, insurance_currency = ?
		WHERE id = ?
	`,
		jurisdiction.Region,
		string(jurisdiction.PayoutCurrency),
		jurisdiction.Tax.Bps,
		jurisdiction.PF.Bps,
		jurisdiction.Insurance.Premium.AmountMinor,
		string(jurisdiction.Insurance.Premium.Currency),
		jurisdiction.ID,
	)
	if err != nil {
		return mapSQLiteError(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return mapSQLiteError(err)
	}
	if n == 0 {
		return domain.ErrJurisdictionNotFound
	}
	return nil
}

func (r *jurisdictionRepository) FindByID(ctx context.Context, jurisdictionID string) (*domain.Jurisdiction, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, region, payout_currency, tax_bps, pf_bps, insurance_premium_minor, insurance_currency
		FROM jurisdictions
		WHERE id = ?
	`, jurisdictionID)

	var j domain.Jurisdiction
	var payoutCurrency, insuranceCurrency string
	err := row.Scan(
		&j.ID,
		&j.Region,
		&payoutCurrency,
		&j.Tax.Bps,
		&j.PF.Bps,
		&j.Insurance.Premium.AmountMinor,
		&insuranceCurrency,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrJurisdictionNotFound
		}
		return nil, mapSQLiteError(err)
	}
	j.PayoutCurrency = domain.Currency(payoutCurrency)
	j.Insurance.Premium.Currency = domain.Currency(insuranceCurrency)
	return &j, nil
}
