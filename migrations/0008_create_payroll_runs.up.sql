-- payroll_runs holds the batch entity; payroll_run_lock is the singleton
-- row enforcing "only one PayrollRun InProgress company-wide at a time"
-- (see readme.md "Consistency & concurrency control"). Both are created in
-- this migration so the lock row always exists once migrations are applied.

CREATE TABLE payroll_run_lock (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    held_by_run_id TEXT
);

INSERT INTO payroll_run_lock (id, held_by_run_id) VALUES (1, NULL);

CREATE TABLE payroll_runs (
    id TEXT PRIMARY KEY,
    period_year INTEGER NOT NULL,
    period_month INTEGER NOT NULL,
    status TEXT NOT NULL,
    created_at TEXT NOT NULL,
    UNIQUE (period_year, period_month)
);
