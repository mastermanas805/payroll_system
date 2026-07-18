package api

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"payroll_system/internal/domain"
	"payroll_system/internal/dto"
	"payroll_system/internal/platform/authctx"
)

// stubReimbursementService is a throwaway implementation of
// service.ReimbursementService used only to exercise the HTTP wiring in this
// file's tests. No real business logic.
type stubReimbursementService struct {
	submitErr error
	getErr    error

	cannedList []domain.Reimbursement

	gotEmployeeID string
	gotPeriod     domain.PayPeriod
}

func (s *stubReimbursementService) SubmitReimbursement(ctx context.Context, employeeID string, amount domain.Money, category string, period domain.PayPeriod) (*domain.Reimbursement, error) {
	s.gotEmployeeID = employeeID
	s.gotPeriod = period
	if s.submitErr != nil {
		return nil, s.submitErr
	}
	return &domain.Reimbursement{
		ID:         "reimb-1",
		EmployeeID: employeeID,
		Amount:     amount,
		Category:   category,
		Period:     period,
	}, nil
}

func (s *stubReimbursementService) GetReimbursements(ctx context.Context, employeeID string, period domain.PayPeriod) ([]domain.Reimbursement, error) {
	s.gotEmployeeID = employeeID
	s.gotPeriod = period
	if s.getErr != nil {
		return nil, s.getErr
	}
	if s.cannedList != nil {
		return s.cannedList, nil
	}
	return []domain.Reimbursement{
		{ID: "reimb-1", EmployeeID: employeeID, Amount: domain.Money{AmountMinor: 1500, Currency: "USD"}, Category: "travel", Period: period},
		{ID: "reimb-2", EmployeeID: employeeID, Amount: domain.Money{AmountMinor: 2500, Currency: "USD"}, Category: "meals", Period: period},
	}, nil
}

func newReimbursementTestMux(svc *stubReimbursementService) *http.ServeMux {
	mux := http.NewServeMux()
	RegisterReimbursementRoutes(mux, svc)
	return mux
}

func TestSubmitReimbursement_GoldenPath(t *testing.T) {
	svc := &stubReimbursementService{}
	mux := newReimbursementTestMux(svc)

	reqBody := dto.SubmitReimbursementRequest{
		Amount:   dto.MoneyDTO{AmountMinor: 4200, Currency: "USD"},
		Category: "travel",
		Period:   "2026-07",
	}

	rec := doRequest(t, mux, http.MethodPost, "/employees/emp-1/reimbursements", &hrAdmin, reqBody)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp dto.ReimbursementResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.EmployeeID != "emp-1" || resp.Category != "travel" || resp.Period != "2026-07" {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if svc.gotEmployeeID != "emp-1" {
		t.Fatalf("expected employeeID to be forwarded, got %q", svc.gotEmployeeID)
	}
}

func TestSubmitReimbursement_BadInput(t *testing.T) {
	svc := &stubReimbursementService{}
	mux := newReimbursementTestMux(svc)

	// Non-positive amount and blank category, both invalid.
	reqBody := dto.SubmitReimbursementRequest{
		Amount:   dto.MoneyDTO{AmountMinor: 0, Currency: "USD"},
		Category: "",
		Period:   "2026-07",
	}

	rec := doRequest(t, mux, http.MethodPost, "/employees/emp-1/reimbursements", &hrAdmin, reqBody)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestSubmitReimbursement_BadPeriod(t *testing.T) {
	svc := &stubReimbursementService{}
	mux := newReimbursementTestMux(svc)

	reqBody := dto.SubmitReimbursementRequest{
		Amount:   dto.MoneyDTO{AmountMinor: 100, Currency: "USD"},
		Category: "travel",
		Period:   "not-a-period",
	}

	rec := doRequest(t, mux, http.MethodPost, "/employees/emp-1/reimbursements", &hrAdmin, reqBody)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestSubmitReimbursement_RequiresHRAdmin(t *testing.T) {
	svc := &stubReimbursementService{}
	mux := newReimbursementTestMux(svc)

	self := authctx.Actor{ID: "emp-1", Role: authctx.RoleEmployee}
	reqBody := dto.SubmitReimbursementRequest{
		Amount:   dto.MoneyDTO{AmountMinor: 100, Currency: "USD"},
		Category: "travel",
		Period:   "2026-07",
	}

	// Even the employee themselves cannot submit their own reimbursement —
	// this route is HR_ADMIN-only, unlike the GET below.
	rec := doRequest(t, mux, http.MethodPost, "/employees/emp-1/reimbursements", &self, reqBody)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestSubmitReimbursement_ServiceErrorMapsToDomainSentinel(t *testing.T) {
	svc := &stubReimbursementService{submitErr: domain.ErrNoActiveEmployment}
	mux := newReimbursementTestMux(svc)

	reqBody := dto.SubmitReimbursementRequest{
		Amount:   dto.MoneyDTO{AmountMinor: 100, Currency: "USD"},
		Category: "travel",
		Period:   "2026-07",
	}

	rec := doRequest(t, mux, http.MethodPost, "/employees/emp-1/reimbursements", &hrAdmin, reqBody)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestGetReimbursements_ReachableByHRAdmin(t *testing.T) {
	svc := &stubReimbursementService{}
	mux := newReimbursementTestMux(svc)

	rec := doRequest(t, mux, http.MethodGet, "/employees/emp-1/reimbursements?period=2026-07", &hrAdmin, nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp []dto.ReimbursementResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if len(resp) != 2 {
		t.Fatalf("expected 2 reimbursements, got %d", len(resp))
	}
}

func TestGetReimbursements_ReachableBySelf(t *testing.T) {
	svc := &stubReimbursementService{}
	mux := newReimbursementTestMux(svc)

	self := authctx.Actor{ID: "emp-1", Role: authctx.RoleEmployee}
	rec := doRequest(t, mux, http.MethodGet, "/employees/emp-1/reimbursements?period=2026-07", &self, nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if svc.gotEmployeeID != "emp-1" {
		t.Fatalf("expected employeeID emp-1, got %q", svc.gotEmployeeID)
	}
}

func TestGetReimbursements_RejectedForMismatchedNonAdmin(t *testing.T) {
	svc := &stubReimbursementService{}
	mux := newReimbursementTestMux(svc)

	otherEmployee := authctx.Actor{ID: "emp-2", Role: authctx.RoleEmployee}
	rec := doRequest(t, mux, http.MethodGet, "/employees/emp-1/reimbursements?period=2026-07", &otherEmployee, nil)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestGetReimbursements_BadPeriod(t *testing.T) {
	svc := &stubReimbursementService{}
	mux := newReimbursementTestMux(svc)

	rec := doRequest(t, mux, http.MethodGet, "/employees/emp-1/reimbursements?period=bogus", &hrAdmin, nil)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}
