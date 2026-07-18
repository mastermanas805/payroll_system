package dto

import "payroll_system/internal/domain"

type OnboardEmploymentRequest struct {
	EmployeeType      string   `json:"employeeType"`
	CompensationBasis string   `json:"compensationBasis"`
	Compensation      MoneyDTO `json:"compensation"`
	JurisdictionID    string   `json:"jurisdictionId"`
	EffectiveDate     string   `json:"effectiveDate"`
}

type OffboardRequest struct {
	EffectiveDate string `json:"effectiveDate"`
}

type ReviseCompensationRequest struct {
	CompensationBasis string   `json:"compensationBasis"`
	Compensation      MoneyDTO `json:"compensation"`
	EffectiveDate     string   `json:"effectiveDate"`
}

type RelocateJurisdictionRequest struct {
	JurisdictionID string `json:"jurisdictionId"`
	EffectiveDate  string `json:"effectiveDate"`
}

type EmploymentRecordResponse struct {
	ID                string   `json:"id"`
	EmployeeID        string   `json:"employeeId"`
	EmployeeType      string   `json:"employeeType"`
	CompensationBasis string   `json:"compensationBasis"`
	Compensation      MoneyDTO `json:"compensation"`
	JurisdictionID    string   `json:"jurisdictionId"`
	StartDate         string   `json:"startDate"`
	EndDate           *string  `json:"endDate,omitempty"`
}

func ToEmploymentRecordResponse(r *domain.EmploymentRecord) EmploymentRecordResponse {
	resp := EmploymentRecordResponse{
		ID:                r.ID,
		EmployeeID:        r.EmployeeID,
		EmployeeType:      string(r.EmpType),
		CompensationBasis: string(r.Comp.Basis),
		Compensation:      ToMoneyDTO(r.Comp.BaseAmount),
		JurisdictionID:    r.JurisdictionID,
		StartDate:         FormatDate(r.StartDate),
	}
	if r.EndDate != nil {
		s := FormatDate(*r.EndDate)
		resp.EndDate = &s
	}
	return resp
}

type SubmitHoursRequest struct {
	Hours float64 `json:"hours"`
}

type TimesheetResponse struct {
	EmployeeID  string  `json:"employeeId"`
	Period      string  `json:"period"`
	TotalHours  float64 `json:"totalHours"`
	SubmittedAt string  `json:"submittedAt"`
}

func ToTimesheetResponse(t *domain.Timesheet) TimesheetResponse {
	return TimesheetResponse{
		EmployeeID:  t.EmployeeID,
		Period:      FormatPeriodKey(t.Period),
		TotalHours:  t.TotalHours,
		SubmittedAt: t.SubmittedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
}
