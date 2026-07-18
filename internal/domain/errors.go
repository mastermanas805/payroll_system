package domain

import "errors"

// Sentinel domain errors. internal/platform/httpx maps these to HTTP status
// codes; internal/sqlite/errors.go maps SQLite-level errors onto these where
// applicable (e.g. a UNIQUE constraint violation -> ErrAlreadyExists).
var (
	ErrNotFound              = errors.New("domain: not found")
	ErrAlreadyExists         = errors.New("domain: already exists")
	ErrCurrencyMismatch      = errors.New("domain: currency mismatch")
	ErrInvalidCompensation   = errors.New("domain: invalid compensation")
	ErrInvalidEffectiveDate  = errors.New("domain: invalid effective date")
	ErrPayrollRunInProgress  = errors.New("domain: a payroll run is already in progress")
	ErrPayrollRunNotFound    = errors.New("domain: payroll run not found")
	ErrPayrollEntryNotFound  = errors.New("domain: payroll entry not found")
	ErrNoActiveEmployment    = errors.New("domain: employee has no active employment record")
	ErrExchangeRateNotFound  = errors.New("domain: no exchange rate available as of the requested date")
	ErrJurisdictionNotFound  = errors.New("domain: jurisdiction not found")
	ErrArrearsAlreadyApplied = errors.New("domain: arrears adjustment already applied")
)
