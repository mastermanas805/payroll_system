package sqlite

import (
	"context"
	"database/sql"

	"payroll_system/internal/domain"
	"payroll_system/internal/platform/idgen"
	"payroll_system/internal/repository"
)

// payslipRepository is the real modernc.org/sqlite-backed implementation of
// repository.PayslipRepository, owned by track 3c.
type payslipRepository struct {
	db *sql.DB
	tx TxManager
}

// NewPayslipRepository constructs the real PayslipRepository over db.
func NewPayslipRepository(db *sql.DB, tx TxManager) repository.PayslipRepository {
	return &payslipRepository{db: db, tx: tx}
}

// Save writes payslip, wrapped in the shared TxManager exactly like the
// payslip write that happens inline inside PayrollRepository.SaveEntry —
// this method exists for callers that need to persist/replace a Payslip
// outside of that per-entry flow.
func (r *payslipRepository) Save(ctx context.Context, payslip *domain.Payslip) error {
	return r.tx.WithinTx(ctx, func(q Querier) error {
		return savePayslipTx(ctx, q, payslip)
	})
}

func (r *payslipRepository) FindByEmployeeAndPeriod(ctx context.Context, employeeID string, period domain.PayPeriod) (*domain.Payslip, error) {
	return loadPayslipTx(ctx, r.db, employeeID, period.Year, period.Month)
}

func (r *payslipRepository) FindAllByEmployee(ctx context.Context, employeeID string) ([]domain.Payslip, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT period_year, period_month FROM payslips WHERE employee_id = ? ORDER BY period_year, period_month
	`, employeeID)
	if err != nil {
		return nil, mapSQLiteError(err)
	}

	type yearMonth struct{ year, month int }
	var periods []yearMonth
	for rows.Next() {
		var ym yearMonth
		if err := rows.Scan(&ym.year, &ym.month); err != nil {
			rows.Close()
			return nil, mapSQLiteError(err)
		}
		periods = append(periods, ym)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, mapSQLiteError(err)
	}
	rows.Close()

	result := make([]domain.Payslip, 0, len(periods))
	for _, ym := range periods {
		payslip, err := loadPayslipTx(ctx, r.db, employeeID, ym.year, ym.month)
		if err != nil {
			return nil, err
		}
		result = append(result, *payslip)
	}
	return result, nil
}

// savePayslipTx writes payslip's row plus a full delete-then-reinsert of its
// PayslipSegments and their PayslipLineItems. Delete-then-reinsert is the
// simplest way to correctly handle a retried entry fully replacing any
// previous partial payslip data (see readme.md's Durability NFR) without
// needing to diff old vs new segment/line-item sets.
func savePayslipTx(ctx context.Context, q Querier, payslip *domain.Payslip) error {
	_, err := q.ExecContext(ctx, `
		INSERT INTO payslips (employee_id, period_year, period_month, net_amount_minor, net_currency, generated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(employee_id, period_year, period_month) DO UPDATE SET
			net_amount_minor = excluded.net_amount_minor,
			net_currency = excluded.net_currency,
			generated_at = excluded.generated_at
	`, payslip.EmployeeID, payslip.Period.Year, payslip.Period.Month,
		payslip.Net.AmountMinor, string(payslip.Net.Currency), formatTime(payslip.GeneratedAt))
	if err != nil {
		return mapSQLiteError(err)
	}

	if _, err := q.ExecContext(ctx, `
		DELETE FROM payslip_line_items WHERE segment_id IN (
			SELECT id FROM payslip_segments WHERE employee_id = ? AND period_year = ? AND period_month = ?
		)
	`, payslip.EmployeeID, payslip.Period.Year, payslip.Period.Month); err != nil {
		return mapSQLiteError(err)
	}
	if _, err := q.ExecContext(ctx, `
		DELETE FROM payslip_segments WHERE employee_id = ? AND period_year = ? AND period_month = ?
	`, payslip.EmployeeID, payslip.Period.Year, payslip.Period.Month); err != nil {
		return mapSQLiteError(err)
	}

	for segOrder, seg := range payslip.Segments {
		segID := idgen.New()
		_, err := q.ExecContext(ctx, `
			INSERT INTO payslip_segments (
				id, employee_id, period_year, period_month, segment_order,
				employment_record_id, start_date, end_date,
				gross_amount_minor, gross_currency,
				segment_net_amount_minor, segment_net_currency,
				base_currency, payout_currency, applied_rate
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, segID, payslip.EmployeeID, payslip.Period.Year, payslip.Period.Month, segOrder,
			seg.EmploymentRecordID, formatTime(seg.DateRange.Start), formatTime(seg.DateRange.End),
			seg.Gross.AmountMinor, string(seg.Gross.Currency),
			seg.SegmentNet.AmountMinor, string(seg.SegmentNet.Currency),
			string(seg.BaseCurrency), string(seg.PayoutCurrency), seg.AppliedRate)
		if err != nil {
			return mapSQLiteError(err)
		}

		for lineOrder, li := range seg.LineItems {
			_, err := q.ExecContext(ctx, `
				INSERT INTO payslip_line_items (id, segment_id, line_order, label, amount_minor, currency, kind)
				VALUES (?, ?, ?, ?, ?, ?, ?)
			`, idgen.New(), segID, lineOrder, li.Label, li.Amount.AmountMinor, string(li.Amount.Currency), string(li.Kind))
			if err != nil {
				return mapSQLiteError(err)
			}
		}
	}
	return nil
}

// loadPayslipTx reconstructs one domain.Payslip (with all its segments and
// their line items, in original order) from the normalized tables. Returns
// domain.ErrNotFound (via mapSQLiteError) if no payslip row exists for
// employeeID+year+month.
func loadPayslipTx(ctx context.Context, q Querier, employeeID string, year, month int) (*domain.Payslip, error) {
	var netMinor int64
	var netCurrency, generatedAtStr string
	err := q.QueryRowContext(ctx, `
		SELECT net_amount_minor, net_currency, generated_at
		FROM payslips WHERE employee_id = ? AND period_year = ? AND period_month = ?
	`, employeeID, year, month).Scan(&netMinor, &netCurrency, &generatedAtStr)
	if err != nil {
		return nil, mapSQLiteError(err)
	}
	generatedAt, err := parseTime(generatedAtStr)
	if err != nil {
		return nil, err
	}

	payslip := &domain.Payslip{
		EmployeeID:  employeeID,
		Period:      periodFromYearMonth(year, month),
		Net:         domain.Money{AmountMinor: netMinor, Currency: domain.Currency(netCurrency)},
		GeneratedAt: generatedAt,
	}

	segRows, err := q.QueryContext(ctx, `
		SELECT id, employment_record_id, start_date, end_date,
		       gross_amount_minor, gross_currency,
		       segment_net_amount_minor, segment_net_currency,
		       base_currency, payout_currency, applied_rate
		FROM payslip_segments
		WHERE employee_id = ? AND period_year = ? AND period_month = ?
		ORDER BY segment_order
	`, employeeID, year, month)
	if err != nil {
		return nil, mapSQLiteError(err)
	}

	type segmentRow struct {
		id  string
		seg domain.PayslipSegment
	}
	var segs []segmentRow
	for segRows.Next() {
		var id, recordID, startStr, endStr, grossCur, segNetCur, baseCur, payoutCur string
		var grossMinor, segNetMinor int64
		var rate float64
		if err := segRows.Scan(&id, &recordID, &startStr, &endStr, &grossMinor, &grossCur,
			&segNetMinor, &segNetCur, &baseCur, &payoutCur, &rate); err != nil {
			segRows.Close()
			return nil, mapSQLiteError(err)
		}
		start, err := parseTime(startStr)
		if err != nil {
			segRows.Close()
			return nil, err
		}
		end, err := parseTime(endStr)
		if err != nil {
			segRows.Close()
			return nil, err
		}
		segs = append(segs, segmentRow{
			id: id,
			seg: domain.PayslipSegment{
				EmploymentRecordID: recordID,
				DateRange:          domain.DateRange{Start: start, End: end},
				Gross:              domain.Money{AmountMinor: grossMinor, Currency: domain.Currency(grossCur)},
				SegmentNet:         domain.Money{AmountMinor: segNetMinor, Currency: domain.Currency(segNetCur)},
				BaseCurrency:       domain.Currency(baseCur),
				PayoutCurrency:     domain.Currency(payoutCur),
				AppliedRate:        rate,
			},
		})
	}
	if err := segRows.Err(); err != nil {
		segRows.Close()
		return nil, mapSQLiteError(err)
	}
	// Close before issuing the nested per-segment line-item queries below
	// via the same Querier (see loadEntriesForRun's comment in
	// payroll_repository.go for why: never leave a Rows cursor open across
	// another statement on the same connection).
	segRows.Close()

	for i := range segs {
		liRows, err := q.QueryContext(ctx, `
			SELECT label, amount_minor, currency, kind
			FROM payslip_line_items WHERE segment_id = ? ORDER BY line_order
		`, segs[i].id)
		if err != nil {
			return nil, mapSQLiteError(err)
		}
		var items []domain.PayslipLineItem
		for liRows.Next() {
			var label, currency, kind string
			var amountMinor int64
			if err := liRows.Scan(&label, &amountMinor, &currency, &kind); err != nil {
				liRows.Close()
				return nil, mapSQLiteError(err)
			}
			items = append(items, domain.PayslipLineItem{
				Label:  label,
				Amount: domain.Money{AmountMinor: amountMinor, Currency: domain.Currency(currency)},
				Kind:   domain.LineItemKind(kind),
			})
		}
		if err := liRows.Err(); err != nil {
			liRows.Close()
			return nil, mapSQLiteError(err)
		}
		liRows.Close()

		segs[i].seg.LineItems = items
		payslip.Segments = append(payslip.Segments, segs[i].seg)
	}

	return payslip, nil
}
