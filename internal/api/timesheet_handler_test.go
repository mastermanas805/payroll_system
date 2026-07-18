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

// stubTimesheetService satisfies service.TimesheetService with canned return
// values, so handler tests can prove request-parsing -> service-call ->
// response wiring without a real service implementation existing yet.
type stubTimesheetService struct {
	submitHoursFn func(ctx context.Context, employeeID string, period domain.PayPeriod, hours float64) error
	getHoursFn    func(ctx context.Context, employeeID string, period domain.PayPeriod) (*domain.Timesheet, error)
}

func (s *stubTimesheetService) SubmitHours(ctx context.Context, employeeID string, period domain.PayPeriod, hours float64) error {
	return s.submitHoursFn(ctx, employeeID, period, hours)
}

func (s *stubTimesheetService) GetHours(ctx context.Context, employeeID string, period domain.PayPeriod) (*domain.Timesheet, error) {
	return s.getHoursFn(ctx, employeeID, period)
}

func timesheetHRAdminRequest(method, path string, body []byte) *http.Request {
	var r *http.Request
	if body != nil {
		r = httptest.NewRequest(method, path, bytes.NewReader(body))
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	ctx := authctx.WithActor(r.Context(), authctx.Actor{ID: "actor-1", Role: authctx.RoleHRAdmin})
	return r.WithContext(ctx)
}

func newTimesheetTestMux(svc *stubTimesheetService) *http.ServeMux {
	mux := http.NewServeMux()
	RegisterTimesheetRoutes(mux, svc)
	return mux
}

func TestSubmitHours_GoldenPath(t *testing.T) {
	svc := &stubTimesheetService{
		submitHoursFn: func(ctx context.Context, employeeID string, period domain.PayPeriod, hours float64) error {
			if employeeID != "emp-1" {
				t.Fatalf("expected emp-1, got %s", employeeID)
			}
			if period.Year != 2026 || period.Month != 7 {
				t.Fatalf("expected 2026-07, got %d-%d", period.Year, period.Month)
			}
			if hours != 160.5 {
				t.Fatalf("expected 160.5 hours, got %v", hours)
			}
			return nil
		},
	}
	mux := newTimesheetTestMux(svc)

	body, _ := json.Marshal(dto.SubmitHoursRequest{Hours: 160.5})
	req := timesheetHRAdminRequest(http.MethodPut, "/employees/emp-1/timesheets/2026-07", body)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Body.String() != "{}\n" {
		t.Fatalf("expected empty JSON object body, got %q", rec.Body.String())
	}
}

func TestSubmitHours_BadPeriodFormat_Returns400(t *testing.T) {
	svc := &stubTimesheetService{
		submitHoursFn: func(ctx context.Context, employeeID string, period domain.PayPeriod, hours float64) error {
			t.Fatal("service should not be called on validation failure")
			return nil
		},
	}
	mux := newTimesheetTestMux(svc)

	body, _ := json.Marshal(dto.SubmitHoursRequest{Hours: 40})
	req := timesheetHRAdminRequest(http.MethodPut, "/employees/emp-1/timesheets/2026-July", body)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestSubmitHours_NonPositiveHours_Returns400(t *testing.T) {
	svc := &stubTimesheetService{
		submitHoursFn: func(ctx context.Context, employeeID string, period domain.PayPeriod, hours float64) error {
			t.Fatal("service should not be called on validation failure")
			return nil
		},
	}
	mux := newTimesheetTestMux(svc)

	body, _ := json.Marshal(dto.SubmitHoursRequest{Hours: 0})
	req := timesheetHRAdminRequest(http.MethodPut, "/employees/emp-1/timesheets/2026-07", body)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestSubmitHours_ServiceError_MapsToStatus(t *testing.T) {
	svc := &stubTimesheetService{
		submitHoursFn: func(ctx context.Context, employeeID string, period domain.PayPeriod, hours float64) error {
			return domain.ErrPayrollRunInProgress
		},
	}
	mux := newTimesheetTestMux(svc)

	body, _ := json.Marshal(dto.SubmitHoursRequest{Hours: 40})
	req := timesheetHRAdminRequest(http.MethodPut, "/employees/emp-1/timesheets/2026-07", body)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestGetHours_GoldenPath(t *testing.T) {
	svc := &stubTimesheetService{
		getHoursFn: func(ctx context.Context, employeeID string, period domain.PayPeriod) (*domain.Timesheet, error) {
			if employeeID != "emp-1" {
				t.Fatalf("expected emp-1, got %s", employeeID)
			}
			return &domain.Timesheet{
				ID:          "ts-1",
				EmployeeID:  employeeID,
				Period:      period,
				TotalHours:  172,
				SubmittedAt: time.Date(2026, 7, 15, 10, 0, 0, 0, time.UTC),
			}, nil
		},
	}
	mux := newTimesheetTestMux(svc)

	req := timesheetHRAdminRequest(http.MethodGet, "/employees/emp-1/timesheets/2026-07", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp dto.TimesheetResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.EmployeeID != "emp-1" || resp.Period != "2026-07" || resp.TotalHours != 172 {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestGetHours_NotFound_Returns404(t *testing.T) {
	svc := &stubTimesheetService{
		getHoursFn: func(ctx context.Context, employeeID string, period domain.PayPeriod) (*domain.Timesheet, error) {
			return nil, domain.ErrNotFound
		},
	}
	mux := newTimesheetTestMux(svc)

	req := timesheetHRAdminRequest(http.MethodGet, "/employees/emp-1/timesheets/2026-07", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestGetHours_BadPeriodFormat_Returns400(t *testing.T) {
	svc := &stubTimesheetService{
		getHoursFn: func(ctx context.Context, employeeID string, period domain.PayPeriod) (*domain.Timesheet, error) {
			t.Fatal("service should not be called on validation failure")
			return nil, nil
		},
	}
	mux := newTimesheetTestMux(svc)

	req := timesheetHRAdminRequest(http.MethodGet, "/employees/emp-1/timesheets/not-a-period", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestTimesheetRoutes_ForbiddenForNonHRAdmin(t *testing.T) {
	svc := &stubTimesheetService{
		getHoursFn: func(ctx context.Context, employeeID string, period domain.PayPeriod) (*domain.Timesheet, error) {
			t.Fatal("service should not be called when actor is forbidden")
			return nil, nil
		},
	}
	mux := newTimesheetTestMux(svc)

	req := httptest.NewRequest(http.MethodGet, "/employees/emp-1/timesheets/2026-07", nil)
	ctx := authctx.WithActor(req.Context(), authctx.Actor{ID: "emp-1", Role: authctx.RoleEmployee})
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
	}
}
