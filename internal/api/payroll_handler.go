package api

import (
	"net/http"

	"payroll_system/internal/dto"
	"payroll_system/internal/platform/authctx"
	"payroll_system/internal/platform/httpx"
	"payroll_system/internal/platform/validate"
	"payroll_system/internal/service"
)

// RegisterPayrollRoutes wires the PayrollService routes onto mux. Every route
// is HR_ADMIN only. Authenticate/Recover/RequestLogging are applied globally
// elsewhere at integration, not here.
func RegisterPayrollRoutes(mux *http.ServeMux, svc service.PayrollService) {
	h := &payrollHandler{svc: svc}
	hrOnly := RequireRole(authctx.RoleHRAdmin)

	mux.Handle("POST /payroll-runs", hrOnly(http.HandlerFunc(h.runPayroll)))
	mux.Handle("POST /payroll-runs/{id}/retry", hrOnly(http.HandlerFunc(h.retryPayrollRun)))
	mux.Handle("GET /payroll-runs/{id}", hrOnly(http.HandlerFunc(h.getPayrollRun)))
	mux.Handle("GET /payroll-runs", hrOnly(http.HandlerFunc(h.getPayrollRunByPeriod)))
	mux.Handle("GET /payroll-runs/{id}/entries/{employeeId}", hrOnly(http.HandlerFunc(h.getEntryStatus)))
}

type payrollHandler struct {
	svc service.PayrollService
}

func (h *payrollHandler) runPayroll(w http.ResponseWriter, r *http.Request) {
	var req dto.RunPayrollRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, validate.Errors{{Field: "body", Reason: "invalid JSON: " + err.Error()}})
		return
	}
	if fe, bad := validate.NotBlank("period", req.Period); bad {
		httpx.WriteJSON(w, http.StatusBadRequest, validate.Errors{fe})
		return
	}
	period, err := dto.ParsePeriodKey(req.Period)
	if err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, validate.Errors{{Field: "period", Reason: err.Error()}})
		return
	}

	run, err := h.svc.RunPayroll(r.Context(), period)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, dto.ToPayrollRunResponse(run))
}

func (h *payrollHandler) retryPayrollRun(w http.ResponseWriter, r *http.Request) {
	runID := r.PathValue("id")
	run, err := h.svc.RetryPayrollRun(r.Context(), runID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dto.ToPayrollRunResponse(run))
}

func (h *payrollHandler) getPayrollRun(w http.ResponseWriter, r *http.Request) {
	runID := r.PathValue("id")
	run, err := h.svc.GetPayrollRun(r.Context(), runID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dto.ToPayrollRunResponse(run))
}

func (h *payrollHandler) getPayrollRunByPeriod(w http.ResponseWriter, r *http.Request) {
	periodParam := r.URL.Query().Get("period")
	if fe, bad := validate.NotBlank("period", periodParam); bad {
		httpx.WriteJSON(w, http.StatusBadRequest, validate.Errors{fe})
		return
	}
	period, err := dto.ParsePeriodKey(periodParam)
	if err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, validate.Errors{{Field: "period", Reason: err.Error()}})
		return
	}

	run, err := h.svc.GetPayrollRunByPeriod(r.Context(), period)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dto.ToPayrollRunResponse(run))
}

func (h *payrollHandler) getEntryStatus(w http.ResponseWriter, r *http.Request) {
	runID := r.PathValue("id")
	employeeID := r.PathValue("employeeId")

	entry, err := h.svc.GetEntryStatus(r.Context(), runID, employeeID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dto.ToPayrollEntryResponse(*entry))
}
