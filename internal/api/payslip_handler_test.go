package api

import (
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

// stubPayslipService satisfies service.PayslipService with canned,
// per-test-configurable behavior — used only to exercise HTTP wiring.
type stubPayslipService struct {
	getPayslipFn   func(ctx context.Context, employeeID string, period domain.PayPeriod) (*domain.Payslip, error)
	listPayslipsFn func(ctx context.Context, employeeID string) ([]domain.Payslip, error)
}

func (s *stubPayslipService) GetPayslip(ctx context.Context, employeeID string, period domain.PayPeriod) (*domain.Payslip, error) {
	return s.getPayslipFn(ctx, employeeID, period)
}

func (s *stubPayslipService) ListPayslips(ctx context.Context, employeeID string) ([]domain.Payslip, error) {
	return s.listPayslipsFn(ctx, employeeID)
}

func canonicalPayslip(employeeID string) *domain.Payslip {
	period, _ := dto.ParsePeriodKey("2026-07")
	return &domain.Payslip{
		EmployeeID: employeeID,
		Period:     period,
		Segments: []domain.PayslipSegment{
			{
				EmploymentRecordID: "rec-1",
				DateRange:          domain.DateRange{Start: period.Start, End: period.End},
				Gross:              domain.Money{AmountMinor: 500000, Currency: "USD"},
				LineItems: []domain.PayslipLineItem{
					{Label: "Tax", Amount: domain.Money{AmountMinor: 50000, Currency: "USD"}, Kind: domain.Deduction},
				},
				SegmentNet:     domain.Money{AmountMinor: 450000, Currency: "USD"},
				BaseCurrency:   "USD",
				PayoutCurrency: "USD",
				AppliedRate:    1.0,
			},
		},
		Net:         domain.Money{AmountMinor: 450000, Currency: "USD"},
		GeneratedAt: time.Date(2026, 7, 31, 0, 0, 0, 0, time.UTC),
	}
}

func requestWithActor(method, target string, actor authctx.Actor) *http.Request {
	r := httptest.NewRequest(method, target, nil)
	ctx := authctx.WithActor(r.Context(), actor)
	return r.WithContext(ctx)
}

func TestRegisterPayslipRoutes_GoldenPaths(t *testing.T) {
	payslip := canonicalPayslip("emp-1")
	stub := &stubPayslipService{
		getPayslipFn: func(ctx context.Context, employeeID string, period domain.PayPeriod) (*domain.Payslip, error) {
			if employeeID != "emp-1" || period.Key() != "2026-07" {
				t.Fatalf("unexpected args %q %q", employeeID, period.Key())
			}
			return payslip, nil
		},
		listPayslipsFn: func(ctx context.Context, employeeID string) ([]domain.Payslip, error) {
			if employeeID != "emp-1" {
				t.Fatalf("unexpected employeeID %q", employeeID)
			}
			return []domain.Payslip{*payslip}, nil
		},
	}

	mux := http.NewServeMux()
	RegisterPayslipRoutes(mux, stub)

	t.Run("GET /employees/{id}/payslips/{period} as self", func(t *testing.T) {
		req := requestWithActor(http.MethodGet, "/employees/emp-1/payslips/2026-07", authctx.Actor{ID: "emp-1", Role: authctx.RoleEmployee})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
		}
		var got dto.PayslipResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if got.EmployeeID != "emp-1" || got.Period != "2026-07" {
			t.Fatalf("unexpected response: %+v", got)
		}
		if len(got.Segments) != 1 || got.Segments[0].Gross.AmountMinor != 500000 {
			t.Fatalf("unexpected segments: %+v", got.Segments)
		}
	})

	t.Run("GET /employees/{id}/payslips/{period} as HR admin", func(t *testing.T) {
		req := requestWithActor(http.MethodGet, "/employees/emp-1/payslips/2026-07", authctx.Actor{ID: "hr-1", Role: authctx.RoleHRAdmin})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
		}
	})

	t.Run("GET /employees/{id}/payslips/{period} as different employee is forbidden", func(t *testing.T) {
		req := requestWithActor(http.MethodGet, "/employees/emp-1/payslips/2026-07", authctx.Actor{ID: "emp-2", Role: authctx.RoleEmployee})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403 (body=%s)", rec.Code, rec.Body.String())
		}
	})

	t.Run("GET /employees/{id}/payslips as self", func(t *testing.T) {
		req := requestWithActor(http.MethodGet, "/employees/emp-1/payslips", authctx.Actor{ID: "emp-1", Role: authctx.RoleEmployee})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
		}
		var got []dto.PayslipResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if len(got) != 1 || got[0].EmployeeID != "emp-1" {
			t.Fatalf("unexpected response: %+v", got)
		}
	})
}

func TestGetPayslip_MalformedPeriodPathParam(t *testing.T) {
	stub := &stubPayslipService{
		getPayslipFn: func(ctx context.Context, employeeID string, period domain.PayPeriod) (*domain.Payslip, error) {
			t.Fatal("service should not be called on validation failure")
			return nil, nil
		},
	}
	mux := http.NewServeMux()
	RegisterPayslipRoutes(mux, stub)

	req := requestWithActor(http.MethodGet, "/employees/emp-1/payslips/not-a-period", authctx.Actor{ID: "emp-1", Role: authctx.RoleEmployee})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
	}
}

func TestGetPayslip_NotFoundMapsTo404(t *testing.T) {
	stub := &stubPayslipService{
		getPayslipFn: func(ctx context.Context, employeeID string, period domain.PayPeriod) (*domain.Payslip, error) {
			return nil, domain.ErrNotFound
		},
	}
	mux := http.NewServeMux()
	RegisterPayslipRoutes(mux, stub)

	req := requestWithActor(http.MethodGet, "/employees/emp-1/payslips/2026-07", authctx.Actor{ID: "emp-1", Role: authctx.RoleEmployee})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (body=%s)", rec.Code, rec.Body.String())
	}
}

func TestListPayslips_ForbiddenForOtherEmployee(t *testing.T) {
	stub := &stubPayslipService{
		listPayslipsFn: func(ctx context.Context, employeeID string) ([]domain.Payslip, error) {
			t.Fatal("service should not be called when role check fails")
			return nil, nil
		},
	}
	mux := http.NewServeMux()
	RegisterPayslipRoutes(mux, stub)

	req := requestWithActor(http.MethodGet, "/employees/emp-1/payslips", authctx.Actor{ID: "emp-2", Role: authctx.RoleEmployee})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (body=%s)", rec.Code, rec.Body.String())
	}
}
