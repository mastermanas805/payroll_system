package httpx

import (
	"errors"
	"net/http"

	"payroll_system/internal/domain"
	"payroll_system/internal/dto"
)

// StatusForError maps a domain sentinel error onto an HTTP status code.
// Falls back to 500 for anything unrecognized (a bug, not a client error).
func StatusForError(err error) int {
	switch {
	case errors.Is(err, domain.ErrNotFound),
		errors.Is(err, domain.ErrPayrollRunNotFound),
		errors.Is(err, domain.ErrPayrollEntryNotFound),
		errors.Is(err, domain.ErrJurisdictionNotFound),
		errors.Is(err, domain.ErrExchangeRateNotFound),
		errors.Is(err, domain.ErrNoActiveEmployment):
		return http.StatusNotFound
	case errors.Is(err, domain.ErrAlreadyExists),
		errors.Is(err, domain.ErrArrearsAlreadyApplied):
		return http.StatusConflict
	case errors.Is(err, domain.ErrPayrollRunInProgress):
		return http.StatusConflict
	case errors.Is(err, domain.ErrCurrencyMismatch),
		errors.Is(err, domain.ErrInvalidCompensation),
		errors.Is(err, domain.ErrInvalidEffectiveDate):
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
}

// WriteError writes err as a JSON ErrorResponse with the status
// StatusForError maps it to.
func WriteError(w http.ResponseWriter, err error) {
	WriteJSON(w, StatusForError(err), dto.ErrorResponse{Error: err.Error()})
}
