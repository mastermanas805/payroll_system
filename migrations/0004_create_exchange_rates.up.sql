-- ExchangeRate is versioned: multiple rows can exist for the same
-- (from_currency, to_currency) pair, each with its own effective_date.
-- FindRate looks up the latest row whose effective_date is <= the requested
-- as-of date, so a later correction never changes a historical payslip
-- (which snapshots the resolved rate rather than re-resolving on read).
--
-- rate_micros = rate * 1,000,000 (domain.ExchangeRate.RateMicros), kept as
-- pure integer math until Money.ConvertUsing's single rounding point.
--
-- effective_date is ISO-8601 TEXT (RFC3339, UTC-normalized) so plain TEXT
-- comparison/ORDER BY stays chronologically correct.
CREATE TABLE exchange_rates (
    id              TEXT PRIMARY KEY,
    from_currency   TEXT NOT NULL,
    to_currency     TEXT NOT NULL,
    rate_micros     INTEGER NOT NULL,
    effective_date  TEXT NOT NULL
);

-- Supports FindRate's WHERE from_currency = ? AND to_currency = ? AND
-- effective_date <= ? ORDER BY effective_date DESC LIMIT 1.
CREATE INDEX idx_exchange_rates_pair_date
    ON exchange_rates(from_currency, to_currency, effective_date);
