-- Jurisdiction owns the deduction rules and payout currency for one country.
-- Rates are stored as basis points (1 bps = 0.01%) so deduction math in the
-- application layer stays pure integer arithmetic. The insurance premium is a
-- flat per-period amount rather than a rate, stored in its own minor-unit
-- amount + currency pair (mirrors domain.Money).
CREATE TABLE jurisdictions (
    id                       TEXT PRIMARY KEY,
    region                   TEXT NOT NULL,
    payout_currency          TEXT NOT NULL,
    tax_bps                  INTEGER NOT NULL,
    pf_bps                   INTEGER NOT NULL,
    insurance_premium_minor  INTEGER NOT NULL,
    insurance_currency       TEXT NOT NULL
);
