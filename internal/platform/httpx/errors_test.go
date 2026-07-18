package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"payroll_system/internal/domain"
	"payroll_system/internal/dto"
)

// TestStatusForError_EverySentinel asserts, one by one, the HTTP status that
// every sentinel error currently declared in internal/domain/errors.go maps
// to. If a new sentinel is added to domain/errors.go without updating this
// table, this test will keep passing for the ones listed here but the DoD
// requires a new case be added alongside the new sentinel.
func TestStatusForError_EverySentinel(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"ErrNotFound", domain.ErrNotFound, http.StatusNotFound},
		{"ErrAlreadyExists", domain.ErrAlreadyExists, http.StatusConflict},
		{"ErrCurrencyMismatch", domain.ErrCurrencyMismatch, http.StatusBadRequest},
		{"ErrInvalidCompensation", domain.ErrInvalidCompensation, http.StatusBadRequest},
		{"ErrInvalidEffectiveDate", domain.ErrInvalidEffectiveDate, http.StatusBadRequest},
		{"ErrPayrollRunInProgress", domain.ErrPayrollRunInProgress, http.StatusConflict},
		{"ErrPayrollRunNotFound", domain.ErrPayrollRunNotFound, http.StatusNotFound},
		{"ErrPayrollEntryNotFound", domain.ErrPayrollEntryNotFound, http.StatusNotFound},
		{"ErrNoActiveEmployment", domain.ErrNoActiveEmployment, http.StatusNotFound},
		{"ErrExchangeRateNotFound", domain.ErrExchangeRateNotFound, http.StatusNotFound},
		{"ErrJurisdictionNotFound", domain.ErrJurisdictionNotFound, http.StatusNotFound},
		{"ErrArrearsAlreadyApplied", domain.ErrArrearsAlreadyApplied, http.StatusConflict},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := StatusForError(tc.err)
			if got != tc.want {
				t.Errorf("StatusForError(%s) = %d, want %d", tc.name, got, tc.want)
			}
		})
	}
}

func TestStatusForError_UnrecognizedFallsBackTo500(t *testing.T) {
	err := errors.New("boom")
	if got := StatusForError(err); got != http.StatusInternalServerError {
		t.Fatalf("StatusForError(unrecognized) = %d, want %d", got, http.StatusInternalServerError)
	}
}

// TestStatusForError_WrappedSentinel confirms StatusForError uses errors.Is,
// not equality, so a wrapped sentinel still resolves correctly.
func TestStatusForError_WrappedSentinel(t *testing.T) {
	wrapped := fmt.Errorf("loading employee: %w", domain.ErrNotFound)
	if got := StatusForError(wrapped); got != http.StatusNotFound {
		t.Fatalf("StatusForError(wrapped ErrNotFound) = %d, want %d", got, http.StatusNotFound)
	}

	wrappedConflict := fmt.Errorf("running payroll: %w", domain.ErrPayrollRunInProgress)
	if got := StatusForError(wrappedConflict); got != http.StatusConflict {
		t.Fatalf("StatusForError(wrapped ErrPayrollRunInProgress) = %d, want %d", got, http.StatusConflict)
	}
}

func TestWriteError_WritesErrorResponseWithMappedStatus(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteError(rec, domain.ErrAlreadyExists)

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusConflict)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}

	var body dto.ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("failed to decode body: %v; body=%s", err, rec.Body.String())
	}
	if body.Error != domain.ErrAlreadyExists.Error() {
		t.Fatalf("body.Error = %q, want %q", body.Error, domain.ErrAlreadyExists.Error())
	}
}

func TestWriteError_UnrecognizedError(t *testing.T) {
	rec := httptest.NewRecorder()
	err := errors.New("something broke")
	WriteError(rec, err)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}

	var body dto.ErrorResponse
	if decErr := json.Unmarshal(rec.Body.Bytes(), &body); decErr != nil {
		t.Fatalf("failed to decode body: %v", decErr)
	}
	if body.Error != "something broke" {
		t.Fatalf("body.Error = %q, want %q", body.Error, "something broke")
	}
}
