-- Pre-approved reimbursements consumed as an addition in the payroll
-- pipeline. Multiple reimbursements may exist for the same employee+period
-- (e.g. travel + meals in the same month), so there is no uniqueness
-- constraint beyond the primary key.
CREATE TABLE IF NOT EXISTS reimbursements (
    id           TEXT NOT NULL PRIMARY KEY,
    employee_id  TEXT NOT NULL,
    amount_minor INTEGER NOT NULL,
    currency     TEXT NOT NULL,
    category     TEXT NOT NULL,
    period_year  INTEGER NOT NULL,
    period_month INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_reimbursements_employee_period
    ON reimbursements (employee_id, period_year, period_month);
