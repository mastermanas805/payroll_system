CREATE TABLE payslips (
    employee_id TEXT NOT NULL,
    period_year INTEGER NOT NULL,
    period_month INTEGER NOT NULL,
    net_amount_minor INTEGER NOT NULL,
    net_currency TEXT NOT NULL,
    generated_at TEXT NOT NULL,
    PRIMARY KEY (employee_id, period_year, period_month)
);

-- One row per PayslipSegment; segment_order preserves the order segments
-- were assembled in (e.g. an offboard/re-onboard within the same period).
CREATE TABLE payslip_segments (
    id TEXT PRIMARY KEY,
    employee_id TEXT NOT NULL,
    period_year INTEGER NOT NULL,
    period_month INTEGER NOT NULL,
    segment_order INTEGER NOT NULL,
    employment_record_id TEXT NOT NULL,
    start_date TEXT NOT NULL,
    end_date TEXT NOT NULL,
    gross_amount_minor INTEGER NOT NULL,
    gross_currency TEXT NOT NULL,
    segment_net_amount_minor INTEGER NOT NULL,
    segment_net_currency TEXT NOT NULL,
    base_currency TEXT NOT NULL,
    payout_currency TEXT NOT NULL,
    applied_rate REAL NOT NULL
);

CREATE INDEX idx_payslip_segments_employee_period
    ON payslip_segments (employee_id, period_year, period_month);

-- One row per PayslipLineItem; line_order preserves pipeline ordering
-- (deductions first, then additions) for faithful round-tripping.
CREATE TABLE payslip_line_items (
    id TEXT PRIMARY KEY,
    segment_id TEXT NOT NULL,
    line_order INTEGER NOT NULL,
    label TEXT NOT NULL,
    amount_minor INTEGER NOT NULL,
    currency TEXT NOT NULL,
    kind TEXT NOT NULL
);

CREATE INDEX idx_payslip_line_items_segment ON payslip_line_items (segment_id);
