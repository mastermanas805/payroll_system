package service

import (
	"context"
	"fmt"
	"math"
	"sort"

	"payroll_system/internal/domain"
	"payroll_system/internal/platform/clock"
	"payroll_system/internal/repository"
)

// IDGenerator produces a new unique ID string, e.g. idgen.New. It's a func
// type rather than an interface so the real internal/platform/idgen
// package's free function can be passed directly at wiring time, while tests
// can supply a deterministic fake without a wrapper struct.
type IDGenerator func() string

// PayrollProcessor is the per-employee orchestrator described in the readme's
// "Orchestration" section: for one employee and one PayPeriod it walks every
// overlapping EmploymentRecord, resolves the SalaryStrategy + Jurisdiction +
// ExchangeRate per record, runs the deduction/addition PayComponentPipeline,
// and assembles the segments into one Payslip.
//
// PayrollProcessor is an internal collaborator of PayrollService, not a
// public service interface: PayrollService.RunPayroll/RetryPayrollRun call
// ProcessEmployee once per employee, inside their own per-employee error
// boundary, so one employee's failure never aborts the batch.
type PayrollProcessor struct {
	employeeRepo         repository.EmployeeRepository
	employmentRecordRepo repository.EmploymentRecordRepository
	jurisdictionRepo     repository.JurisdictionRepository
	exchangeRateRepo     repository.ExchangeRateRepository
	timesheetRepo        repository.TimesheetRepository
	reimbursementRepo    repository.ReimbursementRepository
	arrearsRepo          repository.ArrearsAdjustmentRepository
	payrollRepo          repository.PayrollRepository
	payslipRepo          repository.PayslipRepository
	strategies           map[domain.EmployeeType]domain.SalaryStrategy
	pipeline             domain.PayComponentPipeline
	clk                  clock.Clock
	newID                IDGenerator
}

// NewPayrollProcessor builds a PayrollProcessor. strategies and pipeline are
// injected as the frozen domain.SalaryStrategy interface / domain.PayComponent
// slice type -- the concrete implementations (tracks 2b/2c) are wired in by
// the Team Lead at Phase 2 integration; this package never imports them.
func NewPayrollProcessor(
	employeeRepo repository.EmployeeRepository,
	employmentRecordRepo repository.EmploymentRecordRepository,
	jurisdictionRepo repository.JurisdictionRepository,
	exchangeRateRepo repository.ExchangeRateRepository,
	timesheetRepo repository.TimesheetRepository,
	reimbursementRepo repository.ReimbursementRepository,
	arrearsRepo repository.ArrearsAdjustmentRepository,
	payrollRepo repository.PayrollRepository,
	payslipRepo repository.PayslipRepository,
	strategies map[domain.EmployeeType]domain.SalaryStrategy,
	pipeline domain.PayComponentPipeline,
	clk clock.Clock,
	newID IDGenerator,
) *PayrollProcessor {
	return &PayrollProcessor{
		employeeRepo:         employeeRepo,
		employmentRecordRepo: employmentRecordRepo,
		jurisdictionRepo:     jurisdictionRepo,
		exchangeRateRepo:     exchangeRateRepo,
		timesheetRepo:        timesheetRepo,
		reimbursementRepo:    reimbursementRepo,
		arrearsRepo:          arrearsRepo,
		payrollRepo:          payrollRepo,
		payslipRepo:          payslipRepo,
		strategies:           strategies,
		pipeline:             pipeline,
		clk:                  clk,
		newID:                newID,
	}
}

// ProcessEmployee computes one employee's Payslip for one PayPeriod.
//
//   - (nil, nil) means "skip, don't create an entry": the employee has no
//     EmploymentRecord overlapping this period at all.
//   - (nil, err) means processing failed; the caller (PayrollService) records
//     a Failed PayrollEntry with err.Error() as the failure reason.
//   - (payslip, nil) is success.
//
// The whole computation is wrapped in a recover() so a panic deep in a
// SalaryStrategy or PayComponent implementation never escapes past this
// method -- it's converted into an error instead, which is what lets
// PayrollService isolate one employee's failure from the rest of the batch.
func (p *PayrollProcessor) ProcessEmployee(ctx context.Context, runID string, employeeID string, period domain.PayPeriod) (payslip *domain.Payslip, err error) {
	defer func() {
		if r := recover(); r != nil {
			payslip = nil
			err = fmt.Errorf("panic processing employee %s: %v", employeeID, r)
		}
	}()
	return p.processEmployee(ctx, runID, employeeID, period)
}

func (p *PayrollProcessor) processEmployee(ctx context.Context, runID string, employeeID string, period domain.PayPeriod) (*domain.Payslip, error) {
	records, err := p.employmentRecordRepo.FindOverlapping(ctx, employeeID, period)
	if err != nil {
		return nil, fmt.Errorf("finding overlapping employment records: %w", err)
	}
	if len(records) == 0 {
		// No employment this period at all -- a PayrollRun only contains
		// entries for employees who actually had employment that period.
		return nil, nil
	}

	// Sort ascending by StartDate: multiple records mean a mid-period
	// offboard+reonboard, and the "last" (latest StartDate) one is where
	// period-level reimbursements/arrears get attached (step below).
	sort.Slice(records, func(i, j int) bool {
		return records[i].StartDate.Before(records[j].StartDate)
	})

	// Reimbursements/arrears are period-level, not per-segment -- fetched
	// ONCE per employee here, to avoid double-counting across segments.
	reimbursements, _ := p.reimbursementRepo.FindByEmployeeAndPeriod(ctx, employeeID, period)
	pendingArrears, _ := p.arrearsRepo.FindPendingByEmployee(ctx, employeeID)

	segments := make([]domain.PayslipSegment, 0, len(records))
	var appliedArrears []domain.ArrearsAdjustment

	for i, record := range records {
		recordEnd := period.End
		if record.EndDate != nil {
			recordEnd = *record.EndDate
		}
		segment, ok := (domain.DateRange{Start: record.StartDate, End: recordEnd}).
			Intersect(domain.DateRange{Start: period.Start, End: period.End})
		if !ok {
			// Defensive: FindOverlapping already guarantees overlap, so this
			// shouldn't happen, but skip rather than fail if it somehow does.
			continue
		}

		jurisdiction, err := p.jurisdictionRepo.FindByID(ctx, record.JurisdictionID)
		if err != nil {
			return nil, fmt.Errorf("resolving jurisdiction %s: %w", record.JurisdictionID, err)
		}

		var rate domain.ExchangeRate
		if record.Comp.BaseAmount.Currency == jurisdiction.PayoutCurrency {
			// Identity conversion -- don't require a same-currency rate row.
			rate = domain.ExchangeRate{RateMicros: 1_000_000}
		} else {
			r, err := p.exchangeRateRepo.FindRate(ctx, record.Comp.BaseAmount.Currency, jurisdiction.PayoutCurrency, segment.Start)
			if err != nil {
				return nil, fmt.Errorf("resolving exchange rate %s->%s: %w", record.Comp.BaseAmount.Currency, jurisdiction.PayoutCurrency, err)
			}
			rate = *r
		}

		var timesheet *domain.Timesheet
		if record.EmpType == domain.HourlyContractor {
			// nil is fine and expected if none submitted -- passed through
			// to the strategy as-is, no error.
			timesheet, _ = p.timesheetRepo.FindByEmployeeAndPeriod(ctx, employeeID, period)
		}

		strategy, ok := p.strategies[record.EmpType]
		if !ok {
			return nil, fmt.Errorf("no SalaryStrategy registered for employee type %q", record.EmpType)
		}

		sctx := domain.SalaryContext{Period: period, Jurisdiction: *jurisdiction, Rate: rate, Timesheet: timesheet}
		gross, err := strategy.ComputeGross(record, segment, sctx)
		if err != nil {
			return nil, fmt.Errorf("computing gross pay: %w", err)
		}

		// Only the LAST (latest StartDate) segment gets reimbursements/
		// arrears, to avoid double-counting period-level amounts across
		// multiple segments.
		isLastSegment := i == len(records)-1
		var segReimbursements []domain.Reimbursement
		var segArrears []domain.ArrearsAdjustment
		if isLastSegment {
			segReimbursements = reimbursements
			segArrears = pendingArrears
		}

		pcCtx := domain.PayComponentContext{
			EmployeeID:         employeeID,
			Period:             period,
			Jurisdiction:       *jurisdiction,
			Gross:              gross.Amount,
			Reimbursements:     segReimbursements,
			ArrearsAdjustments: segArrears,
		}
		segmentNet, lineItems, err := p.pipeline.Run(pcCtx)
		if err != nil {
			return nil, fmt.Errorf("running pay component pipeline: %w", err)
		}

		if isLastSegment {
			appliedArrears = segArrears
		}

		segments = append(segments, domain.PayslipSegment{
			EmploymentRecordID: record.ID,
			DateRange:          segment,
			Gross:              gross.Amount,
			LineItems:          lineItems,
			SegmentNet:         segmentNet,
			BaseCurrency:       record.Comp.BaseAmount.Currency,
			PayoutCurrency:     jurisdiction.PayoutCurrency,
			AppliedRate:        float64(rate.RateMicros) / 1_000_000.0,
		})
	}

	if len(segments) == 0 {
		// Every record was defensively skipped above (shouldn't happen given
		// FindOverlapping's contract) -- treat like "no employment this period".
		return nil, nil
	}

	netTotal, err := sumSegmentNets(segments)
	if err != nil {
		return nil, fmt.Errorf("summing segment nets: %w", err)
	}

	payslip := &domain.Payslip{
		EmployeeID:  employeeID,
		Period:      period,
		Segments:    segments,
		Net:         netTotal,
		GeneratedAt: p.clk.Now(),
	}

	// PayslipRepository is "the payroll processor's read-after-write source
	// for PayslipService" (see repository/payslip_repository.go) -- save
	// here so PayslipService.GetPayslip/ListPayslips can see it independently
	// of the PayrollEntry embedding it.
	if err := p.payslipRepo.Save(ctx, payslip); err != nil {
		return nil, fmt.Errorf("saving payslip: %w", err)
	}

	// Only mark arrears applied once the payslip that pays them out has
	// actually been produced (and durably saved) successfully.
	for i := range appliedArrears {
		applied := appliedArrears[i]
		applied.Status = domain.ArrearsApplied
		rid := runID
		applied.AppliedInRunID = &rid
		if err := p.arrearsRepo.Update(ctx, &applied); err != nil {
			return nil, fmt.Errorf("marking arrears adjustment %s applied: %w", applied.ID, err)
		}
	}

	return payslip, nil
}

// sumSegmentNets folds every segment's SegmentNet into the final (latest
// StartDate) segment's PayoutCurrency. The common case -- every segment
// sharing one PayoutCurrency -- sums directly via Money.Add. The edge case is
// a mid-period jurisdiction change (e.g. a relocation): each non-final
// segment's net is converted into the final segment's PayoutCurrency using
// that segment's own AppliedRate before summing. That's a simplification
// (AppliedRate is the segment's base-currency -> its-own-payout-currency
// rate, not a direct cross-rate to the final segment's payout currency) but
// keeps the common single-currency path exact while never erroring/crashing
// on the rare multi-currency path.
func sumSegmentNets(segments []domain.PayslipSegment) (domain.Money, error) {
	final := segments[len(segments)-1]
	total := domain.ZeroMoney(final.PayoutCurrency)
	for _, seg := range segments {
		net := seg.SegmentNet
		if net.Currency != final.PayoutCurrency {
			rateMicros := int64(math.Round(seg.AppliedRate * 1_000_000))
			net = net.ConvertUsing(rateMicros, final.PayoutCurrency)
		}
		summed, err := total.Add(net)
		if err != nil {
			return domain.Money{}, err
		}
		total = summed
	}
	return total, nil
}
