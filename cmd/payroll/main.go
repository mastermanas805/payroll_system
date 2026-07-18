package main

import (
	"log/slog"
	"net/http"
	"os"

	"payroll_system/internal/api"
	"payroll_system/internal/config"
	"payroll_system/internal/domain"
	"payroll_system/internal/platform/clock"
	"payroll_system/internal/platform/idgen"
	"payroll_system/internal/platform/logging"
	"payroll_system/internal/service"
	"payroll_system/internal/sqlite"
)

func main() {
	cfg := config.Load()
	logger := logging.New(slog.LevelInfo)

	db, err := sqlite.Open(cfg.DBPath)
	if err != nil {
		logger.Error("open database", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	if err := sqlite.Migrate(db, cfg.MigrationsDir); err != nil {
		logger.Error("run migrations", "error", err)
		os.Exit(1)
	}

	txManager := sqlite.NewTxManager(db)

	// Database lane repositories (tracks 3a/3b/3c).
	employeeRepo := sqlite.NewEmployeeRepository(db)
	employmentRecordRepo := sqlite.NewEmploymentRecordRepository(db)
	jurisdictionRepo := sqlite.NewJurisdictionRepository(db)
	exchangeRateRepo := sqlite.NewExchangeRateRepository(db)
	timesheetRepo := sqlite.NewTimesheetRepository(db)
	reimbursementRepo := sqlite.NewReimbursementRepository(db)
	arrearsRepo := sqlite.NewArrearsAdjustmentRepository(db)
	payrollRepo := sqlite.NewPayrollRepository(db, txManager)
	payslipRepo := sqlite.NewPayslipRepository(db, txManager)

	realClock := clock.RealClock{}

	// Strategy map (track 2b) + deduction/addition pipeline (track 2c),
	// injected into PayrollProcessor as the frozen domain interfaces/types —
	// this is the only place their concrete implementations are wired in.
	strategies := map[domain.EmployeeType]domain.SalaryStrategy{
		domain.FullTimeSalaried: domain.FullTimeSalariedStrategy{},
		domain.HourlyContractor: domain.HourlyContractorStrategy{},
		domain.Intern:           domain.InternStrategy{},
	}
	pipeline := domain.PayComponentPipeline{
		Components: []domain.PayComponent{
			domain.TaxDeduction{},
			domain.PFDeduction{},
			domain.InsuranceDeduction{},
			domain.ReimbursementAddition{},
			domain.ArrearsAdjustmentAddition{},
		},
	}

	// Service lane (tracks 2a/2d).
	employmentSvc := service.NewEmploymentService(employeeRepo, employmentRecordRepo, payrollRepo, arrearsRepo, realClock)
	timesheetSvc := service.NewTimesheetService(timesheetRepo, realClock)
	jurisdictionSvc := service.NewJurisdictionService(jurisdictionRepo, exchangeRateRepo)
	reimbursementSvc := service.NewReimbursementService(reimbursementRepo)

	processor := service.NewPayrollProcessor(
		employeeRepo, employmentRecordRepo, jurisdictionRepo, exchangeRateRepo,
		timesheetRepo, reimbursementRepo, arrearsRepo, payrollRepo, payslipRepo,
		strategies, pipeline, realClock, idgen.New,
	)
	payrollSvc := service.NewPayrollService(employeeRepo, payrollRepo, processor, realClock, idgen.New)
	payslipSvc := service.NewPayslipService(payslipRepo)

	// API lane (tracks 1a/1b/1c) assembled behind the global middleware chain.
	router := api.NewRouter(api.Services{
		Employment:    employmentSvc,
		Timesheet:     timesheetSvc,
		Jurisdiction:  jurisdictionSvc,
		Reimbursement: reimbursementSvc,
		Payroll:       payrollSvc,
		Payslip:       payslipSvc,
	}, cfg.JWTSecret, logger)

	logger.Info("payroll server starting", "addr", cfg.HTTPAddr, "db", cfg.DBPath)
	if err := http.ListenAndServe(cfg.HTTPAddr, router); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
