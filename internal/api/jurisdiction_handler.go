package api

import (
	"net/http"

	"payroll_system/internal/domain"
	"payroll_system/internal/dto"
	"payroll_system/internal/platform/authctx"
	"payroll_system/internal/platform/httpx"
	"payroll_system/internal/platform/validate"
	"payroll_system/internal/service"
)

// RegisterJurisdictionRoutes wires the Jurisdiction/ExchangeRate admin routes
// onto mux, backed by svc. All routes are HR_ADMIN-only.
func RegisterJurisdictionRoutes(mux *http.ServeMux, svc service.JurisdictionService) {
	h := &jurisdictionHandler{svc: svc}

	mux.Handle("POST /jurisdictions", RequireRole(authctx.RoleHRAdmin)(http.HandlerFunc(h.createJurisdiction)))
	mux.Handle("PATCH /jurisdictions/{id}/rules", RequireRole(authctx.RoleHRAdmin)(http.HandlerFunc(h.updateRules)))
	mux.Handle("GET /jurisdictions/{id}", RequireRole(authctx.RoleHRAdmin)(http.HandlerFunc(h.getJurisdiction)))
	mux.Handle("POST /exchange-rates", RequireRole(authctx.RoleHRAdmin)(http.HandlerFunc(h.setExchangeRate)))
	mux.Handle("GET /exchange-rates", RequireRole(authctx.RoleHRAdmin)(http.HandlerFunc(h.getExchangeRate)))
}

type jurisdictionHandler struct {
	svc service.JurisdictionService
}

func (h *jurisdictionHandler) createJurisdiction(w http.ResponseWriter, r *http.Request) {
	var req dto.CreateJurisdictionRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, dto.ErrorResponse{Error: "invalid request body"})
		return
	}

	var errs validate.Errors
	if fe, bad := validate.NotBlank("name", req.Name); bad {
		errs = append(errs, fe)
	}
	if fe, bad := validate.NotBlank("currency", req.Currency); bad {
		errs = append(errs, fe)
	}
	if len(errs) > 0 {
		httpx.WriteJSON(w, http.StatusBadRequest, dto.ErrorResponse{Error: errs.Error()})
		return
	}

	tax := domain.TaxRule{Bps: req.TaxBps}
	pf := domain.PFRule{Bps: req.PFBps}
	insurance := domain.InsuranceRule{Premium: req.Insurance.ToDomain()}

	j, err := h.svc.CreateJurisdiction(r.Context(), req.Name, domain.Currency(req.Currency), tax, pf, insurance)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, dto.ToJurisdictionResponse(j))
}

func (h *jurisdictionHandler) updateRules(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	var req dto.UpdateRulesRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, dto.ErrorResponse{Error: "invalid request body"})
		return
	}

	if fe, bad := validate.NotBlank("id", id); bad {
		httpx.WriteJSON(w, http.StatusBadRequest, dto.ErrorResponse{Error: validate.Errors{fe}.Error()})
		return
	}

	tax := domain.TaxRule{Bps: req.TaxBps}
	pf := domain.PFRule{Bps: req.PFBps}
	insurance := domain.InsuranceRule{Premium: req.Insurance.ToDomain()}

	if err := h.svc.UpdateRules(r.Context(), id, tax, pf, insurance); err != nil {
		httpx.WriteError(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, struct{}{})
}

func (h *jurisdictionHandler) getJurisdiction(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	j, err := h.svc.GetJurisdiction(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dto.ToJurisdictionResponse(j))
}

func (h *jurisdictionHandler) setExchangeRate(w http.ResponseWriter, r *http.Request) {
	var req dto.SetExchangeRateRequest
	if err := httpx.Decode(r, &req); err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, dto.ErrorResponse{Error: "invalid request body"})
		return
	}

	var errs validate.Errors
	if fe, bad := validate.NotBlank("from", req.From); bad {
		errs = append(errs, fe)
	}
	if fe, bad := validate.NotBlank("to", req.To); bad {
		errs = append(errs, fe)
	}
	effectiveDate, dateErr := dto.ParseDate(req.EffectiveDate)
	if dateErr != nil {
		errs = append(errs, validate.FieldError{Field: "effectiveDate", Reason: "must be a valid date (YYYY-MM-DD)"})
	}
	if len(errs) > 0 {
		httpx.WriteJSON(w, http.StatusBadRequest, dto.ErrorResponse{Error: errs.Error()})
		return
	}

	rate, err := h.svc.SetExchangeRate(r.Context(), domain.Currency(req.From), domain.Currency(req.To), req.Rate, effectiveDate)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, dto.ToExchangeRateResponse(rate))
}

func (h *jurisdictionHandler) getExchangeRate(w http.ResponseWriter, r *http.Request) {
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	asOf := r.URL.Query().Get("asOf")

	var errs validate.Errors
	if fe, bad := validate.NotBlank("from", from); bad {
		errs = append(errs, fe)
	}
	if fe, bad := validate.NotBlank("to", to); bad {
		errs = append(errs, fe)
	}
	asOfDate, dateErr := dto.ParseDate(asOf)
	if dateErr != nil {
		errs = append(errs, validate.FieldError{Field: "asOf", Reason: "must be a valid date (YYYY-MM-DD)"})
	}
	if len(errs) > 0 {
		httpx.WriteJSON(w, http.StatusBadRequest, dto.ErrorResponse{Error: errs.Error()})
		return
	}

	rate, err := h.svc.GetExchangeRate(r.Context(), domain.Currency(from), domain.Currency(to), asOfDate)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, dto.ToExchangeRateResponse(rate))
}
