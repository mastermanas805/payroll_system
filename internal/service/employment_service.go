package service

import (
	"context"
	"time"

	"payroll_system/internal/domain"
)

// EmploymentService manages the Employee / EmploymentRecord timeline.
//
// OnboardEmployee is reused for both first hire and re-onboarding after an
// offboard. ReviseCompensation / RelocateJurisdiction close the current
// record and open a new one; if effectiveDate falls inside a period that
// already has a completed PayrollRun, an ArrearsAdjustment is created
// internally. OffboardEmployee, ReviseCompensation, and RelocateJurisdiction
// must all check the payroll_run_lock (via PayrollRepository) and fail fast
// with domain.ErrPayrollRunInProgress if a covering PayrollRun is InProgress.
//
// Owned by track 2a.
type EmploymentService interface {
	CreateEmployee(ctx context.Context, name string, contact domain.ContactInfo) (*domain.Employee, error)
	OnboardEmployee(ctx context.Context, employeeID string, empType domain.EmployeeType, comp domain.Compensation, jurisdictionID string, effectiveDate time.Time) (*domain.EmploymentRecord, error)
	OffboardEmployee(ctx context.Context, employeeID string, effectiveDate time.Time) error
	ReviseCompensation(ctx context.Context, employeeID string, newComp domain.Compensation, effectiveDate time.Time) (*domain.EmploymentRecord, error)
	RelocateJurisdiction(ctx context.Context, employeeID string, jurisdictionID string, effectiveDate time.Time) (*domain.EmploymentRecord, error)
	GetCurrentEmploymentRecord(ctx context.Context, employeeID string) (*domain.EmploymentRecord, error)
	GetEmploymentHistory(ctx context.Context, employeeID string) ([]domain.EmploymentRecord, error)
}
