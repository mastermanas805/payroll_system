-- Employee is pure identity. Compensation, type, and jurisdiction live on the
-- append-only employment_records timeline (migration 0003), never here.
-- email/phone are nullable in principle (TEXT, no NOT NULL) but the Go layer
-- (domain.ContactInfo) always supplies a string, so in practice they hold
-- empty string rather than NULL when unset.
CREATE TABLE employees (
    id     TEXT PRIMARY KEY,
    name   TEXT NOT NULL,
    email  TEXT,
    phone  TEXT
);
