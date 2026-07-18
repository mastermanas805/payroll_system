package api

import (
	"net/http"

	"payroll_system/internal/dto"
	"payroll_system/internal/platform/authctx"
	"payroll_system/internal/platform/httpx"
	"payroll_system/internal/platform/validate"
	"payroll_system/internal/service"
)

// RegisterTimesheetRoutes wires the Timesheet routes onto mux, used by
// HourlyContractorStrategy. Every route is restricted to HR_ADMIN.
func RegisterTimesheetRoutes(mux *http.ServeMux, svc service.TimesheetService) {
	h := &timesheetHandler{svc: svc}
	hrAdminOnly := RequireRole(authctx.RoleHRAdmin)

	mux.Handle("PUT /employees/{id}/timesheets/{period}", hrAdminOnly(http.HandlerFunc(h.submitHours)))
	mux.Handle("GET /employees/{id}/timesheets/{period}", hrAdminOnly(http.HandlerFunc(h.getHours)))
}

type timesheetHandler struct {
	svc service.TimesheetService
}

func (h *timesheetHandler) submitHours(w http.ResponseWriter, r *http.Request) {
	employeeID := r.PathValue("id")
	periodStr := r.PathValue("period")

	var req dto.SubmitHoursRequest
	if err := httpx.Decode(r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}

	var errs validate.Errors
	if fe, bad := validate.NotBlank("id", employeeID); bad {
		errs = append(errs, fe)
	}
	period, periodErr := dto.ParsePeriodKey(periodStr)
	if periodErr != nil {
		errs = append(errs, validate.FieldError{Field: "period", Reason: "must be a valid YYYY-MM period"})
	}
	if req.Hours <= 0 {
		errs = append(errs, validate.FieldError{Field: "hours", Reason: "must be positive"})
	}
	if len(errs) > 0 {
		writeValidationErrors(w, errs)
		return
	}

	if err := h.svc.SubmitHours(r.Context(), employeeID, period, req.Hours); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, struct{}{})
}

func (h *timesheetHandler) getHours(w http.ResponseWriter, r *http.Request) {
	employeeID := r.PathValue("id")
	periodStr := r.PathValue("period")

	var errs validate.Errors
	if fe, bad := validate.NotBlank("id", employeeID); bad {
		errs = append(errs, fe)
	}
	period, periodErr := dto.ParsePeriodKey(periodStr)
	if periodErr != nil {
		errs = append(errs, validate.FieldError{Field: "period", Reason: "must be a valid YYYY-MM period"})
	}
	if len(errs) > 0 {
		writeValidationErrors(w, errs)
		return
	}

	timesheet, err := h.svc.GetHours(r.Context(), employeeID, period)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dto.ToTimesheetResponse(timesheet))
}
