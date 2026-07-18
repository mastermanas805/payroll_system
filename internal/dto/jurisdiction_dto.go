package dto

import "payroll_system/internal/domain"

type CreateJurisdictionRequest struct {
	Name      string   `json:"name"`
	Currency  string   `json:"currency"`
	TaxBps    int64    `json:"taxBps"`
	PFBps     int64    `json:"pfBps"`
	Insurance MoneyDTO `json:"insurancePremium"`
}

type UpdateRulesRequest struct {
	TaxBps    int64    `json:"taxBps"`
	PFBps     int64    `json:"pfBps"`
	Insurance MoneyDTO `json:"insurancePremium"`
}

type JurisdictionResponse struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Currency         string   `json:"currency"`
	TaxBps           int64    `json:"taxBps"`
	PFBps            int64    `json:"pfBps"`
	InsurancePremium MoneyDTO `json:"insurancePremium"`
}

func ToJurisdictionResponse(j *domain.Jurisdiction) JurisdictionResponse {
	return JurisdictionResponse{
		ID:               j.ID,
		Name:             j.Region,
		Currency:         string(j.PayoutCurrency),
		TaxBps:           j.Tax.Bps,
		PFBps:            j.PF.Bps,
		InsurancePremium: ToMoneyDTO(j.Insurance.Premium),
	}
}

type SetExchangeRateRequest struct {
	From          string  `json:"from"`
	To            string  `json:"to"`
	Rate          float64 `json:"rate"`
	EffectiveDate string  `json:"effectiveDate"`
}

type ExchangeRateResponse struct {
	ID            string  `json:"id"`
	From          string  `json:"from"`
	To            string  `json:"to"`
	Rate          float64 `json:"rate"`
	EffectiveDate string  `json:"effectiveDate"`
}

func ToExchangeRateResponse(r *domain.ExchangeRate) ExchangeRateResponse {
	return ExchangeRateResponse{
		ID:            r.ID,
		From:          string(r.FromCurrency),
		To:            string(r.ToCurrency),
		Rate:          float64(r.RateMicros) / 1_000_000.0,
		EffectiveDate: FormatDate(r.EffectiveDate),
	}
}
