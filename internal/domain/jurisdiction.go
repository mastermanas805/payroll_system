package domain

// TaxRule and PFRule are rates in basis points (1 bps = 0.01%), applied via
// Money.ApplyBps so deduction math is pure integer arithmetic.
type TaxRule struct {
	Bps int64
}

type PFRule struct {
	Bps int64
}

// InsuranceRule is a flat per-period premium rather than a rate, since
// insurance typically isn't salary-proportional.
type InsuranceRule struct {
	Premium Money
}

// Jurisdiction owns the deduction rules and payout currency for one country.
type Jurisdiction struct {
	ID             string
	Region         string
	PayoutCurrency Currency
	Tax            TaxRule
	PF             PFRule
	Insurance      InsuranceRule
}
