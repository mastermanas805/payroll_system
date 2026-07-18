-- Composite PK mechanically enforces "exactly one entry per employee per
-- run" (see readme.md PayrollEntry description). SaveEntry upserts via
-- ON CONFLICT(run_id, employee_id).
CREATE TABLE payroll_entries (
    run_id TEXT NOT NULL,
    employee_id TEXT NOT NULL,
    status TEXT NOT NULL,
    failure_reason TEXT,
    attempt_count INTEGER NOT NULL,
    PRIMARY KEY (run_id, employee_id)
);
