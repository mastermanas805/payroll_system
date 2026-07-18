package api

import (
	"net/http"
	"time"

	"payroll_system/internal/domain"
	"payroll_system/internal/dto"
	"payroll_system/internal/platform/authctx"
	"payroll_system/internal/platform/httpx"
	"payroll_system/internal/platform/validate"
	"payroll_system/internal/service"
)

// RegisterEmploymentRoutes wires the Employee / EmploymentRecord timeline
// routes onto mux. Every route is restricted to HR_ADMIN.
func RegisterEmploymentRoutes(mux *http.ServeMux, svc service.EmploymentService) {
	h := &employmentHandler{svc: svc}
	hrAdminOnly := RequireRole(authctx.RoleHRAdmin)

	mux.Handle("POST /employees", hrAdminOnly(http.HandlerFunc(h.createEmployee)))
	mux.Handle("POST /employees/{id}/employment-records", hrAdminOnly(http.HandlerFunc(h.onboardEmployee)))
	mux.Handle("POST /employees/{id}/offboard", hrAdminOnly(http.HandlerFunc(h.offboardEmployee)))
	mux.Handle("POST /employees/{id}/compensation-revisions", hrAdminOnly(http.HandlerFunc(h.reviseCompensation)))
	mux.Handle("POST /employees/{id}/relocations", hrAdminOnly(http.HandlerFunc(h.relocateJurisdiction)))
	mux.Handle("GET /employees/{id}/employment-records/current", hrAdminOnly(http.HandlerFunc(h.getCurrentEmploymentRecord)))
	mux.Handle("GET /employees/{id}/employment-records", hrAdminOnly(http.HandlerFunc(h.getEmploymentHistory)))
}

type employmentHandler struct {
	svc service.EmploymentService
}

func (h *employmentHandler) createEmployee(w http.ResponseWriter, r *http.Request) {
	var req dto.CreateEmployeeRequest
	if err := httpx.Decode(r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}

	var errs validate.Errors
	if fe, bad := validate.NotBlank("name", req.Name); bad {
		errs = append(errs, fe)
	}
	if fe, bad := validate.NotBlank("email", req.Email); bad {
		errs = append(errs, fe)
	}
	if len(errs) > 0 {
		writeValidationErrors(w, errs)
		return
	}

	contact := domain.ContactInfo{Email: req.Email, Phone: req.Phone}
	employee, err := h.svc.CreateEmployee(r.Context(), req.Name, contact)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, dto.ToEmployeeResponse(employee))
}

func (h *employmentHandler) onboardEmployee(w http.ResponseWriter, r *http.Request) {
	employeeID := r.PathValue("id")

	var req dto.OnboardEmploymentRequest
	if err := httpx.Decode(r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}

	var errs validate.Errors
	if fe, bad := validate.NotBlank("id", employeeID); bad {
		errs = append(errs, fe)
	}
	if fe, bad := validate.NotBlank("employeeType", req.EmployeeType); bad {
		errs = append(errs, fe)
	}
	if fe, bad := validate.NotBlank("compensationBasis", req.CompensationBasis); bad {
		errs = append(errs, fe)
	}
	if fe, bad := validate.NotBlank("compensation.currency", req.Compensation.Currency); bad {
		errs = append(errs, fe)
	}
	if fe, bad := validate.Positive("compensation.amountMinor", req.Compensation.AmountMinor); bad {
		errs = append(errs, fe)
	}
	if fe, bad := validate.NotBlank("jurisdictionId", req.JurisdictionID); bad {
		errs = append(errs, fe)
	}
	effectiveDate, _ := parseEffectiveDate(req.EffectiveDate, &errs)
	if len(errs) > 0 {
		writeValidationErrors(w, errs)
		return
	}

	comp := domain.Compensation{
		BaseAmount: req.Compensation.ToDomain(),
		Basis:      domain.CompensationBasis(req.CompensationBasis),
	}
	record, err := h.svc.OnboardEmployee(r.Context(), employeeID, domain.EmployeeType(req.EmployeeType), comp, req.JurisdictionID, effectiveDate)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, dto.ToEmploymentRecordResponse(record))
}

func (h *employmentHandler) offboardEmployee(w http.ResponseWriter, r *http.Request) {
	employeeID := r.PathValue("id")

	var req dto.OffboardRequest
	if err := httpx.Decode(r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}

	var errs validate.Errors
	if fe, bad := validate.NotBlank("id", employeeID); bad {
		errs = append(errs, fe)
	}
	effectiveDate, _ := parseEffectiveDate(req.EffectiveDate, &errs)
	if len(errs) > 0 {
		writeValidationErrors(w, errs)
		return
	}

	if err := h.svc.OffboardEmployee(r.Context(), employeeID, effectiveDate); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, struct{}{})
}

func (h *employmentHandler) reviseCompensation(w http.ResponseWriter, r *http.Request) {
	employeeID := r.PathValue("id")

	var req dto.ReviseCompensationRequest
	if err := httpx.Decode(r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}

	var errs validate.Errors
	if fe, bad := validate.NotBlank("id", employeeID); bad {
		errs = append(errs, fe)
	}
	if fe, bad := validate.NotBlank("compensationBasis", req.CompensationBasis); bad {
		errs = append(errs, fe)
	}
	if fe, bad := validate.NotBlank("compensation.currency", req.Compensation.Currency); bad {
		errs = append(errs, fe)
	}
	if fe, bad := validate.Positive("compensation.amountMinor", req.Compensation.AmountMinor); bad {
		errs = append(errs, fe)
	}
	effectiveDate, _ := parseEffectiveDate(req.EffectiveDate, &errs)
	if len(errs) > 0 {
		writeValidationErrors(w, errs)
		return
	}

	comp := domain.Compensation{
		BaseAmount: req.Compensation.ToDomain(),
		Basis:      domain.CompensationBasis(req.CompensationBasis),
	}
	record, err := h.svc.ReviseCompensation(r.Context(), employeeID, comp, effectiveDate)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, dto.ToEmploymentRecordResponse(record))
}

func (h *employmentHandler) relocateJurisdiction(w http.ResponseWriter, r *http.Request) {
	employeeID := r.PathValue("id")

	var req dto.RelocateJurisdictionRequest
	if err := httpx.Decode(r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}

	var errs validate.Errors
	if fe, bad := validate.NotBlank("id", employeeID); bad {
		errs = append(errs, fe)
	}
	if fe, bad := validate.NotBlank("jurisdictionId", req.JurisdictionID); bad {
		errs = append(errs, fe)
	}
	effectiveDate, _ := parseEffectiveDate(req.EffectiveDate, &errs)
	if len(errs) > 0 {
		writeValidationErrors(w, errs)
		return
	}

	record, err := h.svc.RelocateJurisdiction(r.Context(), employeeID, req.JurisdictionID, effectiveDate)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, dto.ToEmploymentRecordResponse(record))
}

func (h *employmentHandler) getCurrentEmploymentRecord(w http.ResponseWriter, r *http.Request) {
	employeeID := r.PathValue("id")
	if fe, bad := validate.NotBlank("id", employeeID); bad {
		writeValidationErrors(w, validate.Errors{fe})
		return
	}

	record, err := h.svc.GetCurrentEmploymentRecord(r.Context(), employeeID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, dto.ToEmploymentRecordResponse(record))
}

func (h *employmentHandler) getEmploymentHistory(w http.ResponseWriter, r *http.Request) {
	employeeID := r.PathValue("id")
	if fe, bad := validate.NotBlank("id", employeeID); bad {
		writeValidationErrors(w, validate.Errors{fe})
		return
	}

	records, err := h.svc.GetEmploymentHistory(r.Context(), employeeID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	resp := make([]dto.EmploymentRecordResponse, len(records))
	for i := range records {
		resp[i] = dto.ToEmploymentRecordResponse(&records[i])
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

// parseEffectiveDate parses s as a "YYYY-MM-DD" date, appending a FieldError
// to errs and returning the zero time on failure.
func parseEffectiveDate(s string, errs *validate.Errors) (time.Time, error) {
	if fe, bad := validate.NotBlank("effectiveDate", s); bad {
		*errs = append(*errs, fe)
		return time.Time{}, fe
	}
	parsed, parseErr := dto.ParseDate(s)
	if parseErr != nil {
		*errs = append(*errs, validate.FieldError{Field: "effectiveDate", Reason: "must be a valid YYYY-MM-DD date"})
		return time.Time{}, parseErr
	}
	return parsed, nil
}

// writeDecodeError writes a 400 response for a malformed JSON request body.
func writeDecodeError(w http.ResponseWriter, err error) {
	writeValidationErrors(w, validate.Errors{{Field: "body", Reason: "invalid JSON: " + err.Error()}})
}

// writeValidationErrors writes errs as a 400 JSON response.
func writeValidationErrors(w http.ResponseWriter, errs validate.Errors) {
	httpx.WriteJSON(w, http.StatusBadRequest, dto.ErrorResponse{Error: errs.Error()})
}
