-- EmploymentRecord is one append-only segment of an employee's employment
-- timeline. Only end_date is ever updated in place (to close a record); every
-- other column is written once at Save and never changes.
--
-- comp_amount_minor/comp_currency mirror domain.Money (the company-wide base
-- currency comp band); comp_basis says how that amount should be interpreted
-- (ANNUAL_SALARY / HOURLY_RATE / STIPEND) depending on emp_type.
--
-- start_date/end_date are ISO-8601 TEXT (RFC3339, UTC-normalized) so plain
-- TEXT comparison/ORDER BY stays chronologically correct. end_date is NULL
-- while the record is the active one.
CREATE TABLE employment_records (
    id                 TEXT PRIMARY KEY,
    employee_id        TEXT NOT NULL REFERENCES employees(id),
    emp_type           TEXT NOT NULL,
    comp_amount_minor  INTEGER NOT NULL,
    comp_currency      TEXT NOT NULL,
    comp_basis         TEXT NOT NULL,
    jurisdiction_id    TEXT NOT NULL REFERENCES jurisdictions(id),
    start_date         TEXT NOT NULL,
    end_date           TEXT
);

-- Supports FindCurrent/FindHistory/FindOverlapping, which all filter by
-- employee_id and order/range over start_date.
CREATE INDEX idx_employment_records_employee_start
    ON employment_records(employee_id, start_date);
