package dto

import (
	"fmt"
	"time"

	"payroll_system/internal/domain"
)

// MoneyDTO is the wire shape for domain.Money: integer minor units + ISO
// currency code, never a float.
type MoneyDTO struct {
	AmountMinor int64  `json:"amountMinor"`
	Currency    string `json:"currency"`
}

func ToMoneyDTO(m domain.Money) MoneyDTO {
	return MoneyDTO{AmountMinor: m.AmountMinor, Currency: string(m.Currency)}
}

func (m MoneyDTO) ToDomain() domain.Money {
	return domain.Money{AmountMinor: m.AmountMinor, Currency: domain.Currency(m.Currency)}
}

// dateLayout is the wire format for calendar dates (effective dates, period
// boundaries): plain ISO-8601 date, no time-of-day.
const dateLayout = "2006-01-02"

func ParseDate(s string) (time.Time, error) {
	return time.Parse(dateLayout, s)
}

func FormatDate(t time.Time) string {
	return t.Format(dateLayout)
}

// FormatPeriodKey renders a PayPeriod as "YYYY-MM".
func FormatPeriodKey(p domain.PayPeriod) string {
	return fmt.Sprintf("%04d-%02d", p.Year, p.Month)
}

// ParsePeriodKey parses "YYYY-MM" into a full PayPeriod with Start/End set to
// the first/first-of-next calendar month (UTC).
func ParsePeriodKey(s string) (domain.PayPeriod, error) {
	t, err := time.Parse("2006-01", s)
	if err != nil {
		return domain.PayPeriod{}, fmt.Errorf("invalid period %q, expected YYYY-MM: %w", s, err)
	}
	start := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)
	return domain.PayPeriod{Month: int(t.Month()), Year: t.Year(), Start: start, End: end}, nil
}
