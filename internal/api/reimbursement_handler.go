package api

import (
	"net/http"

	"payroll_system/internal/dto"
	"payroll_system/internal/platform/authctx"
	"payroll_system/internal/platform/httpx"
	"payroll_system/internal/platform/validate"
	"payroll_system/internal/service"
)

// RegisterReimbursementRoutes wires the Reimbursement routes onto mux, backed
// by svc. Submission is HR_ADMIN-only; listing is HR_ADMIN or the employee
// themselves.
func RegisterReimbursementRoutes(mux *http.ServeMux, svc service.ReimbursementService) {
	h := &reimbursementHandler{svc: svc}

	mux.Handle("POST /employees/{id}/reimbursements", RequireRole(authctx.RoleHRAdmin)(http.HandlerFunc(h.submitReimbursement)))
	mux.Handle("GET /employees/{id}/reimbursements", RequireSelfOrRole(authctx.RoleHRAdmin)(http.HandlerFunc(h.getReimbursements)))
}

type reimbursementHandler struct {
	svc service.ReimbursementService
}

func (h *reimbursementHandler) submitReimbursement(w http.ResponseWriter, r *http.Request) {
	employeeID := r.PathValue("id")

	var req dto.SubmitReimbursementRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, dto.ErrorResponse{Error: "invalid request body"})
		return
	}

	var errs validate.Errors
	if fe, bad := validate.NotBlank("employeeId", employeeID); bad {
		errs = append(errs, fe)
	}
	if fe, bad := validate.NotBlank("category", req.Category); bad {
		errs = append(errs, fe)
	}
	if fe, bad := validate.Positive("amount.amountMinor", req.Amount.AmountMinor); bad {
		errs = append(errs, fe)
	}
	period, periodErr := dto.ParsePeriodKey(req.Period)
	if periodErr != nil {
		errs = append(errs, validate.FieldError{Field: "period", Reason: "must be a valid period (YYYY-MM)"})
	}
	if len(errs) > 0 {
		httpx.WriteJSON(w, http.StatusBadRequest, dto.ErrorResponse{Error: errs.Error()})
		return
	}

	reimbursement, err := h.svc.SubmitReimbursement(r.Context(), employeeID, req.Amount.ToDomain(), req.Category, period)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, dto.ToReimbursementResponse(reimbursement))
}

func (h *reimbursementHandler) getReimbursements(w http.ResponseWriter, r *http.Request) {
	employeeID := r.PathValue("id")

	periodParam := r.URL.Query().Get("period")
	var errs validate.Errors
	period, periodErr := dto.ParsePeriodKey(periodParam)
	if periodErr != nil {
		errs = append(errs, validate.FieldError{Field: "period", Reason: "must be a valid period (YYYY-MM)"})
	}
	if len(errs) > 0 {
		httpx.WriteJSON(w, http.StatusBadRequest, dto.ErrorResponse{Error: errs.Error()})
		return
	}

	reimbursements, err := h.svc.GetReimbursements(r.Context(), employeeID, period)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	resp := make([]dto.ReimbursementResponse, len(reimbursements))
	for i := range reimbursements {
		resp[i] = dto.ToReimbursementResponse(&reimbursements[i])
	}

	httpx.WriteJSON(w, http.StatusOK, resp)
}
