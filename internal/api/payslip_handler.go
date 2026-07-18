package api

import (
	"net/http"

	"payroll_system/internal/dto"
	"payroll_system/internal/platform/authctx"
	"payroll_system/internal/platform/httpx"
	"payroll_system/internal/platform/validate"
	"payroll_system/internal/service"
)

// RegisterPayslipRoutes wires the PayslipService read-side routes onto mux.
// Both routes allow HR_ADMIN or the owning employee (RequireSelfOrRole checks
// actor.ID against the {id} path param, which here is the employeeID).
// Authenticate/Recover/RequestLogging are applied globally elsewhere.
func RegisterPayslipRoutes(mux *http.ServeMux, svc service.PayslipService) {
	h := &payslipHandler{svc: svc}
	selfOrHR := RequireSelfOrRole(authctx.RoleHRAdmin)

	mux.Handle("GET /employees/{id}/payslips/{period}", selfOrHR(http.HandlerFunc(h.getPayslip)))
	mux.Handle("GET /employees/{id}/payslips", selfOrHR(http.HandlerFunc(h.listPayslips)))
}

type payslipHandler struct {
	svc service.PayslipService
}

func (h *payslipHandler) getPayslip(w http.ResponseWriter, r *http.Request) {
	employeeID := r.PathValue("id")
	periodParam := r.PathValue("period")

	period, err := dto.ParsePeriodKey(periodParam)
	if err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, validate.Errors{{Field: "period", Reason: err.Error()}})
		return
	}

	payslip, err := h.svc.GetPayslip(r.Context(), employeeID, period)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dto.ToPayslipResponse(payslip))
}

func (h *payslipHandler) listPayslips(w http.ResponseWriter, r *http.Request) {
	employeeID := r.PathValue("id")

	payslips, err := h.svc.ListPayslips(r.Context(), employeeID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	responses := make([]dto.PayslipResponse, len(payslips))
	for i := range payslips {
		responses[i] = dto.ToPayslipResponse(&payslips[i])
	}
	httpx.WriteJSON(w, http.StatusOK, responses)
}
