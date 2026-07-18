package dto

import "payroll_system/internal/domain"

type PayslipLineItemResponse struct {
	Label  string   `json:"label"`
	Amount MoneyDTO `json:"amount"`
	Kind   string   `json:"kind"`
}

type PayslipSegmentResponse struct {
	EmploymentRecordID string                    `json:"employmentRecordId"`
	StartDate          string                    `json:"startDate"`
	EndDate            string                    `json:"endDate"`
	Gross              MoneyDTO                  `json:"gross"`
	LineItems          []PayslipLineItemResponse `json:"lineItems"`
	SegmentNet         MoneyDTO                  `json:"segmentNet"`
	BaseCurrency       string                    `json:"baseCurrency"`
	PayoutCurrency     string                    `json:"payoutCurrency"`
	AppliedRate        float64                   `json:"appliedRate"`
}

type PayslipResponse struct {
	EmployeeID  string                   `json:"employeeId"`
	Period      string                   `json:"period"`
	Segments    []PayslipSegmentResponse `json:"segments"`
	Net         MoneyDTO                 `json:"net"`
	GeneratedAt string                   `json:"generatedAt"`
}

func ToPayslipResponse(p *domain.Payslip) PayslipResponse {
	segments := make([]PayslipSegmentResponse, len(p.Segments))
	for i, seg := range p.Segments {
		items := make([]PayslipLineItemResponse, len(seg.LineItems))
		for j, li := range seg.LineItems {
			items[j] = PayslipLineItemResponse{Label: li.Label, Amount: ToMoneyDTO(li.Amount), Kind: string(li.Kind)}
		}
		segments[i] = PayslipSegmentResponse{
			EmploymentRecordID: seg.EmploymentRecordID,
			StartDate:          FormatDate(seg.DateRange.Start),
			EndDate:            FormatDate(seg.DateRange.End),
			Gross:              ToMoneyDTO(seg.Gross),
			LineItems:          items,
			SegmentNet:         ToMoneyDTO(seg.SegmentNet),
			BaseCurrency:       string(seg.BaseCurrency),
			PayoutCurrency:     string(seg.PayoutCurrency),
			AppliedRate:        seg.AppliedRate,
		}
	}
	return PayslipResponse{
		EmployeeID:  p.EmployeeID,
		Period:      FormatPeriodKey(p.Period),
		Segments:    segments,
		Net:         ToMoneyDTO(p.Net),
		GeneratedAt: p.GeneratedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
}
