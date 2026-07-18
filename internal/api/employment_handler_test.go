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

// stubEmploymentService satisfies service.EmploymentService with canned
// return values, so handler tests can prove request-parsing -> service-call
// -> response wiring without a real service implementation existing yet.
type stubEmploymentService struct {
	createEmployeeFn       func(ctx context.Context, name string, contact domain.ContactInfo) (*domain.Employee, error)
	onboardEmployeeFn      func(ctx context.Context, employeeID string, empType domain.EmployeeType, comp domain.Compensation, jurisdictionID string, effectiveDate time.Time) (*domain.EmploymentRecord, error)
	offboardEmployeeFn     func(ctx context.Context, employeeID string, effectiveDate time.Time) error
	reviseCompensationFn   func(ctx context.Context, employeeID string, newComp domain.Compensation, effectiveDate time.Time) (*domain.EmploymentRecord, error)
	relocateJurisdictionFn func(ctx context.Context, employeeID string, jurisdictionID string, effectiveDate time.Time) (*domain.EmploymentRecord, error)
	getCurrentEmploymentFn func(ctx context.Context, employeeID string) (*domain.EmploymentRecord, error)
	getEmploymentHistoryFn func(ctx context.Context, employeeID string) ([]domain.EmploymentRecord, error)
}

func (s *stubEmploymentService) CreateEmployee(ctx context.Context, name string, contact domain.ContactInfo) (*domain.Employee, error) {
	return s.createEmployeeFn(ctx, name, contact)
}

func (s *stubEmploymentService) OnboardEmployee(ctx context.Context, employeeID string, empType domain.EmployeeType, comp domain.Compensation, jurisdictionID string, effectiveDate time.Time) (*domain.EmploymentRecord, error) {
	return s.onboardEmployeeFn(ctx, employeeID, empType, comp, jurisdictionID, effectiveDate)
}

func (s *stubEmploymentService) OffboardEmployee(ctx context.Context, employeeID string, effectiveDate time.Time) error {
	return s.offboardEmployeeFn(ctx, employeeID, effectiveDate)
}

func (s *stubEmploymentService) ReviseCompensation(ctx context.Context, employeeID string, newComp domain.Compensation, effectiveDate time.Time) (*domain.EmploymentRecord, error) {
	return s.reviseCompensationFn(ctx, employeeID, newComp, effectiveDate)
}

func (s *stubEmploymentService) RelocateJurisdiction(ctx context.Context, employeeID string, jurisdictionID string, effectiveDate time.Time) (*domain.EmploymentRecord, error) {
	return s.relocateJurisdictionFn(ctx, employeeID, jurisdictionID, effectiveDate)
}

func (s *stubEmploymentService) GetCurrentEmploymentRecord(ctx context.Context, employeeID string) (*domain.EmploymentRecord, error) {
	return s.getCurrentEmploymentFn(ctx, employeeID)
}

func (s *stubEmploymentService) GetEmploymentHistory(ctx context.Context, employeeID string) ([]domain.EmploymentRecord, error) {
	return s.getEmploymentHistoryFn(ctx, employeeID)
}

func hrAdminRequest(method, path string, body []byte) *http.Request {
	var r *http.Request
	if body != nil {
		r = httptest.NewRequest(method, path, bytes.NewReader(body))
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	ctx := authctx.WithActor(r.Context(), authctx.Actor{ID: "actor-1", Role: authctx.RoleHRAdmin})
	return r.WithContext(ctx)
}

func sampleEmploymentRecord() *domain.EmploymentRecord {
	return &domain.EmploymentRecord{
		ID:             "rec-1",
		EmployeeID:     "emp-1",
		EmpType:        domain.FullTimeSalaried,
		Comp:           domain.Compensation{BaseAmount: domain.Money{AmountMinor: 500000, Currency: "USD"}, Basis: domain.AnnualSalary},
		JurisdictionID: "jur-1",
		StartDate:      time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
}

func newEmploymentTestMux(svc *stubEmploymentService) *http.ServeMux {
	mux := http.NewServeMux()
	RegisterEmploymentRoutes(mux, svc)
	return mux
}

func TestCreateEmployee_GoldenPath(t *testing.T) {
	svc := &stubEmploymentService{
		createEmployeeFn: func(ctx context.Context, name string, contact domain.ContactInfo) (*domain.Employee, error) {
			return &domain.Employee{ID: "emp-1", Name: name, Contact: contact}, nil
		},
	}
	mux := newEmploymentTestMux(svc)

	body, _ := json.Marshal(dto.CreateEmployeeRequest{Name: "Ada Lovelace", Email: "ada@example.com", Phone: "123"})
	req := hrAdminRequest(http.MethodPost, "/employees", body)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp dto.EmployeeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.ID != "emp-1" || resp.Name != "Ada Lovelace" || resp.Email != "ada@example.com" {
		t.Fatalf("unexpected response body: %+v", resp)
	}
}

func TestCreateEmployee_MissingName_Returns400(t *testing.T) {
	svc := &stubEmploymentService{
		createEmployeeFn: func(ctx context.Context, name string, contact domain.ContactInfo) (*domain.Employee, error) {
			t.Fatal("service should not be called on validation failure")
			return nil, nil
		},
	}
	mux := newEmploymentTestMux(svc)

	body, _ := json.Marshal(dto.CreateEmployeeRequest{Email: "ada@example.com"})
	req := hrAdminRequest(http.MethodPost, "/employees", body)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestOnboardEmployee_GoldenPath(t *testing.T) {
	svc := &stubEmploymentService{
		onboardEmployeeFn: func(ctx context.Context, employeeID string, empType domain.EmployeeType, comp domain.Compensation, jurisdictionID string, effectiveDate time.Time) (*domain.EmploymentRecord, error) {
			if employeeID != "emp-1" {
				t.Fatalf("expected employeeID emp-1, got %s", employeeID)
			}
			if empType != domain.FullTimeSalaried {
				t.Fatalf("expected FullTimeSalaried, got %s", empType)
			}
			if jurisdictionID != "jur-1" {
				t.Fatalf("expected jur-1, got %s", jurisdictionID)
			}
			wantDate := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
			if !effectiveDate.Equal(wantDate) {
				t.Fatalf("expected effectiveDate %v, got %v", wantDate, effectiveDate)
			}
			return sampleEmploymentRecord(), nil
		},
	}
	mux := newEmploymentTestMux(svc)

	reqBody := dto.OnboardEmploymentRequest{
		EmployeeType:      string(domain.FullTimeSalaried),
		CompensationBasis: string(domain.AnnualSalary),
		Compensation:      dto.MoneyDTO{AmountMinor: 500000, Currency: "USD"},
		JurisdictionID:    "jur-1",
		EffectiveDate:     "2026-02-01",
	}
	body, _ := json.Marshal(reqBody)
	req := hrAdminRequest(http.MethodPost, "/employees/emp-1/employment-records", body)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp dto.EmploymentRecordResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.ID != "rec-1" || resp.EmployeeID != "emp-1" {
		t.Fatalf("unexpected response body: %+v", resp)
	}
}

func TestOnboardEmployee_BadEffectiveDate_Returns400(t *testing.T) {
	svc := &stubEmploymentService{
		onboardEmployeeFn: func(ctx context.Context, employeeID string, empType domain.EmployeeType, comp domain.Compensation, jurisdictionID string, effectiveDate time.Time) (*domain.EmploymentRecord, error) {
			t.Fatal("service should not be called on validation failure")
			return nil, nil
		},
	}
	mux := newEmploymentTestMux(svc)

	reqBody := dto.OnboardEmploymentRequest{
		EmployeeType:      string(domain.FullTimeSalaried),
		CompensationBasis: string(domain.AnnualSalary),
		Compensation:      dto.MoneyDTO{AmountMinor: 500000, Currency: "USD"},
		JurisdictionID:    "jur-1",
		EffectiveDate:     "02-01-2026", // wrong format
	}
	body, _ := json.Marshal(reqBody)
	req := hrAdminRequest(http.MethodPost, "/employees/emp-1/employment-records", body)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestOnboardEmployee_MissingJurisdiction_Returns400(t *testing.T) {
	svc := &stubEmploymentService{
		onboardEmployeeFn: func(ctx context.Context, employeeID string, empType domain.EmployeeType, comp domain.Compensation, jurisdictionID string, effectiveDate time.Time) (*domain.EmploymentRecord, error) {
			t.Fatal("service should not be called on validation failure")
			return nil, nil
		},
	}
	mux := newEmploymentTestMux(svc)

	reqBody := dto.OnboardEmploymentRequest{
		EmployeeType:      string(domain.FullTimeSalaried),
		CompensationBasis: string(domain.AnnualSalary),
		Compensation:      dto.MoneyDTO{AmountMinor: 500000, Currency: "USD"},
		EffectiveDate:     "2026-02-01",
	}
	body, _ := json.Marshal(reqBody)
	req := hrAdminRequest(http.MethodPost, "/employees/emp-1/employment-records", body)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestOffboardEmployee_GoldenPath(t *testing.T) {
	svc := &stubEmploymentService{
		offboardEmployeeFn: func(ctx context.Context, employeeID string, effectiveDate time.Time) error {
			if employeeID != "emp-1" {
				t.Fatalf("expected emp-1, got %s", employeeID)
			}
			return nil
		},
	}
	mux := newEmploymentTestMux(svc)

	body, _ := json.Marshal(dto.OffboardRequest{EffectiveDate: "2026-03-01"})
	req := hrAdminRequest(http.MethodPost, "/employees/emp-1/offboard", body)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Body.String() != "{}\n" {
		t.Fatalf("expected empty JSON object body, got %q", rec.Body.String())
	}
}

func TestOffboardEmployee_ServiceNotFound_Returns404(t *testing.T) {
	svc := &stubEmploymentService{
		offboardEmployeeFn: func(ctx context.Context, employeeID string, effectiveDate time.Time) error {
			return domain.ErrNotFound
		},
	}
	mux := newEmploymentTestMux(svc)

	body, _ := json.Marshal(dto.OffboardRequest{EffectiveDate: "2026-03-01"})
	req := hrAdminRequest(http.MethodPost, "/employees/emp-1/offboard", body)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestOffboardEmployee_PayrollRunInProgress_Returns409(t *testing.T) {
	svc := &stubEmploymentService{
		offboardEmployeeFn: func(ctx context.Context, employeeID string, effectiveDate time.Time) error {
			return domain.ErrPayrollRunInProgress
		},
	}
	mux := newEmploymentTestMux(svc)

	body, _ := json.Marshal(dto.OffboardRequest{EffectiveDate: "2026-03-01"})
	req := hrAdminRequest(http.MethodPost, "/employees/emp-1/offboard", body)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestReviseCompensation_GoldenPath(t *testing.T) {
	svc := &stubEmploymentService{
		reviseCompensationFn: func(ctx context.Context, employeeID string, newComp domain.Compensation, effectiveDate time.Time) (*domain.EmploymentRecord, error) {
			return sampleEmploymentRecord(), nil
		},
	}
	mux := newEmploymentTestMux(svc)

	reqBody := dto.ReviseCompensationRequest{
		CompensationBasis: string(domain.AnnualSalary),
		Compensation:      dto.MoneyDTO{AmountMinor: 600000, Currency: "USD"},
		EffectiveDate:     "2026-04-01",
	}
	body, _ := json.Marshal(reqBody)
	req := hrAdminRequest(http.MethodPost, "/employees/emp-1/compensation-revisions", body)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestReviseCompensation_MissingCompensation_Returns400(t *testing.T) {
	svc := &stubEmploymentService{
		reviseCompensationFn: func(ctx context.Context, employeeID string, newComp domain.Compensation, effectiveDate time.Time) (*domain.EmploymentRecord, error) {
			t.Fatal("service should not be called on validation failure")
			return nil, nil
		},
	}
	mux := newEmploymentTestMux(svc)

	reqBody := dto.ReviseCompensationRequest{
		CompensationBasis: string(domain.AnnualSalary),
		EffectiveDate:     "2026-04-01",
	}
	body, _ := json.Marshal(reqBody)
	req := hrAdminRequest(http.MethodPost, "/employees/emp-1/compensation-revisions", body)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestRelocateJurisdiction_GoldenPath(t *testing.T) {
	svc := &stubEmploymentService{
		relocateJurisdictionFn: func(ctx context.Context, employeeID string, jurisdictionID string, effectiveDate time.Time) (*domain.EmploymentRecord, error) {
			if jurisdictionID != "jur-2" {
				t.Fatalf("expected jur-2, got %s", jurisdictionID)
			}
			return sampleEmploymentRecord(), nil
		},
	}
	mux := newEmploymentTestMux(svc)

	reqBody := dto.RelocateJurisdictionRequest{JurisdictionID: "jur-2", EffectiveDate: "2026-05-01"}
	body, _ := json.Marshal(reqBody)
	req := hrAdminRequest(http.MethodPost, "/employees/emp-1/relocations", body)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestRelocateJurisdiction_MissingJurisdictionID_Returns400(t *testing.T) {
	svc := &stubEmploymentService{
		relocateJurisdictionFn: func(ctx context.Context, employeeID string, jurisdictionID string, effectiveDate time.Time) (*domain.EmploymentRecord, error) {
			t.Fatal("service should not be called on validation failure")
			return nil, nil
		},
	}
	mux := newEmploymentTestMux(svc)

	reqBody := dto.RelocateJurisdictionRequest{EffectiveDate: "2026-05-01"}
	body, _ := json.Marshal(reqBody)
	req := hrAdminRequest(http.MethodPost, "/employees/emp-1/relocations", body)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestGetCurrentEmploymentRecord_GoldenPath(t *testing.T) {
	svc := &stubEmploymentService{
		getCurrentEmploymentFn: func(ctx context.Context, employeeID string) (*domain.EmploymentRecord, error) {
			if employeeID != "emp-1" {
				t.Fatalf("expected emp-1, got %s", employeeID)
			}
			return sampleEmploymentRecord(), nil
		},
	}
	mux := newEmploymentTestMux(svc)

	req := hrAdminRequest(http.MethodGet, "/employees/emp-1/employment-records/current", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp dto.EmploymentRecordResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.ID != "rec-1" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestGetCurrentEmploymentRecord_NotFound_Returns404(t *testing.T) {
	svc := &stubEmploymentService{
		getCurrentEmploymentFn: func(ctx context.Context, employeeID string) (*domain.EmploymentRecord, error) {
			return nil, domain.ErrNoActiveEmployment
		},
	}
	mux := newEmploymentTestMux(svc)

	req := hrAdminRequest(http.MethodGet, "/employees/emp-1/employment-records/current", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestGetEmploymentHistory_GoldenPath(t *testing.T) {
	svc := &stubEmploymentService{
		getEmploymentHistoryFn: func(ctx context.Context, employeeID string) ([]domain.EmploymentRecord, error) {
			return []domain.EmploymentRecord{*sampleEmploymentRecord(), *sampleEmploymentRecord()}, nil
		},
	}
	mux := newEmploymentTestMux(svc)

	req := hrAdminRequest(http.MethodGet, "/employees/emp-1/employment-records", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp []dto.EmploymentRecordResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if len(resp) != 2 {
		t.Fatalf("expected 2 records, got %d", len(resp))
	}
}

func TestEmploymentRoutes_ForbiddenForNonHRAdmin(t *testing.T) {
	svc := &stubEmploymentService{
		getEmploymentHistoryFn: func(ctx context.Context, employeeID string) ([]domain.EmploymentRecord, error) {
			t.Fatal("service should not be called when actor is forbidden")
			return nil, nil
		},
	}
	mux := newEmploymentTestMux(svc)

	req := httptest.NewRequest(http.MethodGet, "/employees/emp-1/employment-records", nil)
	ctx := authctx.WithActor(req.Context(), authctx.Actor{ID: "emp-1", Role: authctx.RoleEmployee})
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
	}
}
