package dto

import "payroll_system/internal/domain"

type SubmitReimbursementRequest struct {
	Amount   MoneyDTO `json:"amount"`
	Category string   `json:"category"`
	Period   string   `json:"period"`
}

type ReimbursementResponse struct {
	ID         string   `json:"id"`
	EmployeeID string   `json:"employeeId"`
	Amount     MoneyDTO `json:"amount"`
	Category   string   `json:"category"`
	Period     string   `json:"period"`
}

func ToReimbursementResponse(r *domain.Reimbursement) ReimbursementResponse {
	return ReimbursementResponse{
		ID:         r.ID,
		EmployeeID: r.EmployeeID,
		Amount:     ToMoneyDTO(r.Amount),
		Category:   r.Category,
		Period:     FormatPeriodKey(r.Period),
	}
}
