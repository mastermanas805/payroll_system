package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"payroll_system/internal/domain"
	"payroll_system/internal/dto"
	"payroll_system/internal/platform/authctx"
)

// stubJurisdictionService is a throwaway implementation of
// service.JurisdictionService used only to exercise the HTTP wiring in this
// file's tests: routing, status codes, request/response JSON shape, and
// domain-sentinel-error -> HTTP status mapping. No real business logic.
type stubJurisdictionService struct {
	createErr  error
	updateErr  error
	getErr     error
	setRateErr error
	getRateErr error

	gotJurisdictionID string
	gotFrom, gotTo    domain.Currency
	gotAsOf           time.Time
}

func (s *stubJurisdictionService) CreateJurisdiction(ctx context.Context, name string, currency domain.Currency, tax domain.TaxRule, pf domain.PFRule, insurance domain.InsuranceRule) (*domain.Jurisdiction, error) {
	if s.createErr != nil {
		return nil, s.createErr
	}
	return &domain.Jurisdiction{
		ID:             "jur-1",
		Region:         name,
		PayoutCurrency: currency,
		Tax:            tax,
		PF:             pf,
		Insurance:      insurance,
	}, nil
}

func (s *stubJurisdictionService) UpdateRules(ctx context.Context, jurisdictionID string, tax domain.TaxRule, pf domain.PFRule, insurance domain.InsuranceRule) error {
	s.gotJurisdictionID = jurisdictionID
	return s.updateErr
}

func (s *stubJurisdictionService) GetJurisdiction(ctx context.Context, jurisdictionID string) (*domain.Jurisdiction, error) {
	s.gotJurisdictionID = jurisdictionID
	if s.getErr != nil {
		return nil, s.getErr
	}
	return &domain.Jurisdiction{
		ID:             jurisdictionID,
		Region:         "Wonderland",
		PayoutCurrency: domain.Currency("USD"),
		Tax:            domain.TaxRule{Bps: 1000},
		PF:             domain.PFRule{Bps: 500},
		Insurance:      domain.InsuranceRule{Premium: domain.Money{AmountMinor: 2500, Currency: "USD"}},
	}, nil
}

func (s *stubJurisdictionService) SetExchangeRate(ctx context.Context, from, to domain.Currency, rate float64, effectiveDate time.Time) (*domain.ExchangeRate, error) {
	s.gotFrom, s.gotTo = from, to
	if s.setRateErr != nil {
		return nil, s.setRateErr
	}
	return &domain.ExchangeRate{
		ID:            "rate-1",
		FromCurrency:  from,
		ToCurrency:    to,
		RateMicros:    int64(rate * 1_000_000),
		EffectiveDate: effectiveDate,
	}, nil
}

func (s *stubJurisdictionService) GetExchangeRate(ctx context.Context, from, to domain.Currency, asOf time.Time) (*domain.ExchangeRate, error) {
	s.gotFrom, s.gotTo, s.gotAsOf = from, to, asOf
	if s.getRateErr != nil {
		return nil, s.getRateErr
	}
	return &domain.ExchangeRate{
		ID:            "rate-2",
		FromCurrency:  from,
		ToCurrency:    to,
		RateMicros:    1_250_000,
		EffectiveDate: asOf,
	}, nil
}

func newJurisdictionTestMux(svc *stubJurisdictionService) *http.ServeMux {
	mux := http.NewServeMux()
	RegisterJurisdictionRoutes(mux, svc)
	return mux
}

func withActor(r *http.Request, actor authctx.Actor) *http.Request {
	return r.WithContext(authctx.WithActor(r.Context(), actor))
}

var hrAdmin = authctx.Actor{ID: "hr-1", Role: authctx.RoleHRAdmin}

func doRequest(t *testing.T, mux *http.ServeMux, method, path string, actor *authctx.Actor, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(b)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	if actor != nil {
		req = withActor(req, *actor)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestCreateJurisdiction_GoldenPath(t *testing.T) {
	svc := &stubJurisdictionService{}
	mux := newJurisdictionTestMux(svc)

	reqBody := dto.CreateJurisdictionRequest{
		Name:      "India",
		Currency:  "INR",
		TaxBps:    1000,
		PFBps:     1200,
		Insurance: dto.MoneyDTO{AmountMinor: 5000, Currency: "INR"},
	}

	rec := doRequest(t, mux, http.MethodPost, "/jurisdictions", &hrAdmin, reqBody)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp dto.JurisdictionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.ID != "jur-1" || resp.Name != "India" || resp.Currency != "INR" {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if resp.TaxBps != 1000 || resp.PFBps != 1200 {
		t.Fatalf("unexpected rule fields: %+v", resp)
	}
}

func TestCreateJurisdiction_BadInput(t *testing.T) {
	svc := &stubJurisdictionService{}
	mux := newJurisdictionTestMux(svc)

	reqBody := dto.CreateJurisdictionRequest{
		Name:     "", // blank -> invalid
		Currency: "INR",
	}

	rec := doRequest(t, mux, http.MethodPost, "/jurisdictions", &hrAdmin, reqBody)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestCreateJurisdiction_RequiresHRAdmin(t *testing.T) {
	svc := &stubJurisdictionService{}
	mux := newJurisdictionTestMux(svc)

	nonAdmin := authctx.Actor{ID: "emp-1", Role: authctx.RoleEmployee}
	reqBody := dto.CreateJurisdictionRequest{Name: "India", Currency: "INR"}

	rec := doRequest(t, mux, http.MethodPost, "/jurisdictions", &nonAdmin, reqBody)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestUpdateRules_GoldenPath(t *testing.T) {
	svc := &stubJurisdictionService{}
	mux := newJurisdictionTestMux(svc)

	reqBody := dto.UpdateRulesRequest{TaxBps: 900, PFBps: 1100, Insurance: dto.MoneyDTO{AmountMinor: 1000, Currency: "USD"}}

	rec := doRequest(t, mux, http.MethodPatch, "/jurisdictions/jur-1/rules", &hrAdmin, reqBody)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if svc.gotJurisdictionID != "jur-1" {
		t.Fatalf("expected jurisdictionID to be forwarded, got %q", svc.gotJurisdictionID)
	}
}

func TestUpdateRules_ServiceError(t *testing.T) {
	svc := &stubJurisdictionService{updateErr: domain.ErrJurisdictionNotFound}
	mux := newJurisdictionTestMux(svc)

	reqBody := dto.UpdateRulesRequest{TaxBps: 900, PFBps: 1100}

	rec := doRequest(t, mux, http.MethodPatch, "/jurisdictions/missing/rules", &hrAdmin, reqBody)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestGetJurisdiction_GoldenPath(t *testing.T) {
	svc := &stubJurisdictionService{}
	mux := newJurisdictionTestMux(svc)

	rec := doRequest(t, mux, http.MethodGet, "/jurisdictions/jur-1", &hrAdmin, nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp dto.JurisdictionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.ID != "jur-1" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestGetJurisdiction_NotFoundMapsToDomainSentinel(t *testing.T) {
	svc := &stubJurisdictionService{getErr: domain.ErrJurisdictionNotFound}
	mux := newJurisdictionTestMux(svc)

	rec := doRequest(t, mux, http.MethodGet, "/jurisdictions/missing", &hrAdmin, nil)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestSetExchangeRate_GoldenPath(t *testing.T) {
	svc := &stubJurisdictionService{}
	mux := newJurisdictionTestMux(svc)

	reqBody := dto.SetExchangeRateRequest{
		From:          "USD",
		To:            "INR",
		Rate:          83.5,
		EffectiveDate: "2026-07-01",
	}

	rec := doRequest(t, mux, http.MethodPost, "/exchange-rates", &hrAdmin, reqBody)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp dto.ExchangeRateResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.From != "USD" || resp.To != "INR" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestSetExchangeRate_BadInput(t *testing.T) {
	svc := &stubJurisdictionService{}
	mux := newJurisdictionTestMux(svc)

	reqBody := dto.SetExchangeRateRequest{
		From:          "USD",
		To:            "INR",
		Rate:          83.5,
		EffectiveDate: "not-a-date",
	}

	rec := doRequest(t, mux, http.MethodPost, "/exchange-rates", &hrAdmin, reqBody)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestGetExchangeRate_GoldenPath(t *testing.T) {
	svc := &stubJurisdictionService{}
	mux := newJurisdictionTestMux(svc)

	rec := doRequest(t, mux, http.MethodGet, "/exchange-rates?from=USD&to=INR&asOf=2026-07-01", &hrAdmin, nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp dto.ExchangeRateResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.From != "USD" || resp.To != "INR" {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if svc.gotAsOf.Format("2006-01-02") != "2026-07-01" {
		t.Fatalf("expected asOf to be parsed and forwarded, got %v", svc.gotAsOf)
	}
}

func TestGetExchangeRate_MissingQueryParams(t *testing.T) {
	svc := &stubJurisdictionService{}
	mux := newJurisdictionTestMux(svc)

	rec := doRequest(t, mux, http.MethodGet, "/exchange-rates?from=USD", &hrAdmin, nil)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestGetExchangeRate_NotFoundMapsToDomainSentinel(t *testing.T) {
	svc := &stubJurisdictionService{getRateErr: domain.ErrExchangeRateNotFound}
	mux := newJurisdictionTestMux(svc)

	rec := doRequest(t, mux, http.MethodGet, "/exchange-rates?from=USD&to=INR&asOf=2026-07-01", &hrAdmin, nil)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
}
