package dto

import "payroll_system/internal/domain"

type RunPayrollRequest struct {
	Period string `json:"period"`
}

type PayrollEntryResponse struct {
	EmployeeID    string `json:"employeeId"`
	Status        string `json:"status"`
	FailureReason string `json:"failureReason,omitempty"`
	AttemptCount  int    `json:"attemptCount"`
}

func ToPayrollEntryResponse(e domain.PayrollEntry) PayrollEntryResponse {
	return PayrollEntryResponse{
		EmployeeID:    e.EmployeeID,
		Status:        string(e.Status),
		FailureReason: e.FailureReason,
		AttemptCount:  e.AttemptCount,
	}
}

type PayrollRunResponse struct {
	ID        string                 `json:"id"`
	Period    string                 `json:"period"`
	Status    string                 `json:"status"`
	Entries   []PayrollEntryResponse `json:"entries"`
	CreatedAt string                 `json:"createdAt"`
}

func ToPayrollRunResponse(run *domain.PayrollRun) PayrollRunResponse {
	entries := make([]PayrollEntryResponse, len(run.Entries))
	for i, e := range run.Entries {
		entries[i] = ToPayrollEntryResponse(e)
	}
	return PayrollRunResponse{
		ID:        run.ID,
		Period:    FormatPeriodKey(run.Period),
		Status:    string(run.Status),
		Entries:   entries,
		CreatedAt: run.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
}
