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

// stubPayrollService satisfies service.PayrollService with canned,
// per-test-configurable behavior. No real orchestration logic lives here —
// this only exercises HTTP wiring (routing, auth, status codes, JSON shape).
type stubPayrollService struct {
	runPayrollFn            func(ctx context.Context, period domain.PayPeriod) (*domain.PayrollRun, error)
	retryPayrollRunFn       func(ctx context.Context, runID string) (*domain.PayrollRun, error)
	getPayrollRunFn         func(ctx context.Context, runID string) (*domain.PayrollRun, error)
	getPayrollRunByPeriodFn func(ctx context.Context, period domain.PayPeriod) (*domain.PayrollRun, error)
	getEntryStatusFn        func(ctx context.Context, runID, employeeID string) (*domain.PayrollEntry, error)
}

func (s *stubPayrollService) RunPayroll(ctx context.Context, period domain.PayPeriod) (*domain.PayrollRun, error) {
	return s.runPayrollFn(ctx, period)
}

func (s *stubPayrollService) RetryPayrollRun(ctx context.Context, runID string) (*domain.PayrollRun, error) {
	return s.retryPayrollRunFn(ctx, runID)
}

func (s *stubPayrollService) GetPayrollRun(ctx context.Context, runID string) (*domain.PayrollRun, error) {
	return s.getPayrollRunFn(ctx, runID)
}

func (s *stubPayrollService) GetPayrollRunByPeriod(ctx context.Context, period domain.PayPeriod) (*domain.PayrollRun, error) {
	return s.getPayrollRunByPeriodFn(ctx, period)
}

func (s *stubPayrollService) GetEntryStatus(ctx context.Context, runID string, employeeID string) (*domain.PayrollEntry, error) {
	return s.getEntryStatusFn(ctx, runID, employeeID)
}

func canonicalRun() *domain.PayrollRun {
	period, _ := dto.ParsePeriodKey("2026-07")
	return &domain.PayrollRun{
		ID:     "run-1",
		Period: period,
		Status: domain.RunCompleted,
		Entries: []domain.PayrollEntry{
			{EmployeeID: "emp-1", Status: domain.EntrySuccess, AttemptCount: 1},
			{EmployeeID: "emp-2", Status: domain.EntryFailed, FailureReason: "boom", AttemptCount: 2},
		},
		CreatedAt: time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC),
	}
}

func hrRequest(method, target string, body []byte) *http.Request {
	var r *http.Request
	if body != nil {
		r = httptest.NewRequest(method, target, bytes.NewReader(body))
	} else {
		r = httptest.NewRequest(method, target, nil)
	}
	ctx := authctx.WithActor(r.Context(), authctx.Actor{ID: "hr-1", Role: authctx.RoleHRAdmin})
	return r.WithContext(ctx)
}

func TestRegisterPayrollRoutes_GoldenPaths(t *testing.T) {
	run := canonicalRun()
	stub := &stubPayrollService{
		runPayrollFn: func(ctx context.Context, period domain.PayPeriod) (*domain.PayrollRun, error) {
			return run, nil
		},
		retryPayrollRunFn: func(ctx context.Context, runID string) (*domain.PayrollRun, error) {
			if runID != "run-1" {
				t.Fatalf("unexpected runID %q", runID)
			}
			return run, nil
		},
		getPayrollRunFn: func(ctx context.Context, runID string) (*domain.PayrollRun, error) {
			if runID != "run-1" {
				t.Fatalf("unexpected runID %q", runID)
			}
			return run, nil
		},
		getPayrollRunByPeriodFn: func(ctx context.Context, period domain.PayPeriod) (*domain.PayrollRun, error) {
			if period.Key() != "2026-07" {
				t.Fatalf("unexpected period %q", period.Key())
			}
			return run, nil
		},
		getEntryStatusFn: func(ctx context.Context, runID, employeeID string) (*domain.PayrollEntry, error) {
			if runID != "run-1" || employeeID != "emp-1" {
				t.Fatalf("unexpected args %q %q", runID, employeeID)
			}
			return &run.Entries[0], nil
		},
	}

	mux := http.NewServeMux()
	RegisterPayrollRoutes(mux, stub)

	tests := []struct {
		name       string
		method     string
		target     string
		body       []byte
		wantStatus int
		check      func(t *testing.T, body []byte)
	}{
		{
			name:       "POST /payroll-runs",
			method:     http.MethodPost,
			target:     "/payroll-runs",
			body:       []byte(`{"period":"2026-07"}`),
			wantStatus: http.StatusCreated,
			check: func(t *testing.T, body []byte) {
				var got dto.PayrollRunResponse
				if err := json.Unmarshal(body, &got); err != nil {
					t.Fatalf("decode: %v", err)
				}
				if got.ID != "run-1" || got.Period != "2026-07" || got.Status != string(domain.RunCompleted) {
					t.Fatalf("unexpected response: %+v", got)
				}
				if len(got.Entries) != 2 {
					t.Fatalf("expected 2 entries, got %d", len(got.Entries))
				}
			},
		},
		{
			name:       "POST /payroll-runs/{id}/retry",
			method:     http.MethodPost,
			target:     "/payroll-runs/run-1/retry",
			wantStatus: http.StatusOK,
			check: func(t *testing.T, body []byte) {
				var got dto.PayrollRunResponse
				if err := json.Unmarshal(body, &got); err != nil {
					t.Fatalf("decode: %v", err)
				}
				if got.ID != "run-1" {
					t.Fatalf("unexpected response: %+v", got)
				}
			},
		},
		{
			name:       "GET /payroll-runs/{id}",
			method:     http.MethodGet,
			target:     "/payroll-runs/run-1",
			wantStatus: http.StatusOK,
			check: func(t *testing.T, body []byte) {
				var got dto.PayrollRunResponse
				if err := json.Unmarshal(body, &got); err != nil {
					t.Fatalf("decode: %v", err)
				}
				if got.ID != "run-1" {
					t.Fatalf("unexpected response: %+v", got)
				}
			},
		},
		{
			name:       "GET /payroll-runs?period=2026-07",
			method:     http.MethodGet,
			target:     "/payroll-runs?period=2026-07",
			wantStatus: http.StatusOK,
			check: func(t *testing.T, body []byte) {
				var got dto.PayrollRunResponse
				if err := json.Unmarshal(body, &got); err != nil {
					t.Fatalf("decode: %v", err)
				}
				if got.Period != "2026-07" {
					t.Fatalf("unexpected response: %+v", got)
				}
			},
		},
		{
			name:       "GET /payroll-runs/{id}/entries/{employeeId}",
			method:     http.MethodGet,
			target:     "/payroll-runs/run-1/entries/emp-1",
			wantStatus: http.StatusOK,
			check: func(t *testing.T, body []byte) {
				var got dto.PayrollEntryResponse
				if err := json.Unmarshal(body, &got); err != nil {
					t.Fatalf("decode: %v", err)
				}
				if got.EmployeeID != "emp-1" || got.Status != string(domain.EntrySuccess) {
					t.Fatalf("unexpected response: %+v", got)
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := hrRequest(tc.method, tc.target, tc.body)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body=%s)", rec.Code, tc.wantStatus, rec.Body.String())
			}
			tc.check(t, rec.Body.Bytes())
		})
	}
}

func TestRunPayroll_MalformedBody(t *testing.T) {
	stub := &stubPayrollService{
		runPayrollFn: func(ctx context.Context, period domain.PayPeriod) (*domain.PayrollRun, error) {
			t.Fatal("service should not be called on validation failure")
			return nil, nil
		},
	}
	mux := http.NewServeMux()
	RegisterPayrollRoutes(mux, stub)

	req := hrRequest(http.MethodPost, "/payroll-runs", []byte(`{"period":"not-a-period"}`))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
	}
}

func TestRunPayroll_BlankPeriod(t *testing.T) {
	stub := &stubPayrollService{
		runPayrollFn: func(ctx context.Context, period domain.PayPeriod) (*domain.PayrollRun, error) {
			t.Fatal("service should not be called on validation failure")
			return nil, nil
		},
	}
	mux := http.NewServeMux()
	RegisterPayrollRoutes(mux, stub)

	req := hrRequest(http.MethodPost, "/payroll-runs", []byte(`{"period":""}`))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
	}
}

func TestGetPayrollRunByPeriod_MalformedQueryParam(t *testing.T) {
	stub := &stubPayrollService{
		getPayrollRunByPeriodFn: func(ctx context.Context, period domain.PayPeriod) (*domain.PayrollRun, error) {
			t.Fatal("service should not be called on validation failure")
			return nil, nil
		},
	}
	mux := http.NewServeMux()
	RegisterPayrollRoutes(mux, stub)

	req := hrRequest(http.MethodGet, "/payroll-runs?period=banana", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
	}
}

func TestGetPayrollRunByPeriod_MissingQueryParam(t *testing.T) {
	stub := &stubPayrollService{
		getPayrollRunByPeriodFn: func(ctx context.Context, period domain.PayPeriod) (*domain.PayrollRun, error) {
			t.Fatal("service should not be called on validation failure")
			return nil, nil
		},
	}
	mux := http.NewServeMux()
	RegisterPayrollRoutes(mux, stub)

	req := hrRequest(http.MethodGet, "/payroll-runs", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
	}
}

func TestRunPayroll_InProgressMapsTo409(t *testing.T) {
	stub := &stubPayrollService{
		runPayrollFn: func(ctx context.Context, period domain.PayPeriod) (*domain.PayrollRun, error) {
			return nil, domain.ErrPayrollRunInProgress
		},
	}
	mux := http.NewServeMux()
	RegisterPayrollRoutes(mux, stub)

	req := hrRequest(http.MethodPost, "/payroll-runs", []byte(`{"period":"2026-07"}`))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409 (body=%s)", rec.Code, rec.Body.String())
	}
}

func TestGetPayrollRun_NotFoundMapsTo404(t *testing.T) {
	stub := &stubPayrollService{
		getPayrollRunFn: func(ctx context.Context, runID string) (*domain.PayrollRun, error) {
			return nil, domain.ErrPayrollRunNotFound
		},
	}
	mux := http.NewServeMux()
	RegisterPayrollRoutes(mux, stub)

	req := hrRequest(http.MethodGet, "/payroll-runs/missing-run", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (body=%s)", rec.Code, rec.Body.String())
	}
}

func TestGetEntryStatus_EntryNotFoundMapsTo404(t *testing.T) {
	stub := &stubPayrollService{
		getEntryStatusFn: func(ctx context.Context, runID, employeeID string) (*domain.PayrollEntry, error) {
			return nil, domain.ErrPayrollEntryNotFound
		},
	}
	mux := http.NewServeMux()
	RegisterPayrollRoutes(mux, stub)

	req := hrRequest(http.MethodGet, "/payroll-runs/run-1/entries/emp-404", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (body=%s)", rec.Code, rec.Body.String())
	}
}

func TestPayrollRoutes_RequireHRAdminRole(t *testing.T) {
	stub := &stubPayrollService{
		getPayrollRunFn: func(ctx context.Context, runID string) (*domain.PayrollRun, error) {
			t.Fatal("service should not be called when role check fails")
			return nil, nil
		},
	}
	mux := http.NewServeMux()
	RegisterPayrollRoutes(mux, stub)

	req := httptest.NewRequest(http.MethodGet, "/payroll-runs/run-1", nil)
	ctx := authctx.WithActor(req.Context(), authctx.Actor{ID: "emp-1", Role: authctx.RoleEmployee})
	req = req.WithContext(ctx)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (body=%s)", rec.Code, rec.Body.String())
	}
}
