-- Retroactive salary corrections, paid out as an addition in the next open
-- payroll run. Never rewrites a closed EmploymentRecord or historical
-- Payslip; status transitions PENDING -> APPLIED once consumed by a run.
CREATE TABLE IF NOT EXISTS arrears_adjustments (
    id                  TEXT NOT NULL PRIMARY KEY,
    employee_id         TEXT NOT NULL,
    corrected_record_id TEXT NOT NULL,
    origin_period_year  INTEGER NOT NULL,
    origin_period_month INTEGER NOT NULL,
    amount_minor        INTEGER NOT NULL,
    currency            TEXT NOT NULL,
    reason              TEXT NOT NULL,
    status              TEXT NOT NULL,
    applied_in_run_id   TEXT
);

CREATE INDEX IF NOT EXISTS idx_arrears_adjustments_employee_status
    ON arrears_adjustments (employee_id, status);
