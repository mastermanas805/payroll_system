-- Timesheet hours logged per employee per period. Submitting hours twice for
-- the same employee+period replaces the prior submission (see the UNIQUE
-- constraint below plus the UPSERT in internal/sqlite/timesheet_repository.go)
-- rather than creating a duplicate row.
CREATE TABLE IF NOT EXISTS timesheets (
    id           TEXT NOT NULL PRIMARY KEY,
    employee_id  TEXT NOT NULL,
    period_year  INTEGER NOT NULL,
    period_month INTEGER NOT NULL,
    total_hours  REAL NOT NULL,
    submitted_at TEXT NOT NULL,
    UNIQUE (employee_id, period_year, period_month)
);
