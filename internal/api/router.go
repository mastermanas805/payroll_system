package api

import (
	"log/slog"
	"net/http"

	"payroll_system/internal/service"
)

// Services bundles every service-lane dependency router.go needs to wire.
type Services struct {
	Employment    service.EmploymentService
	Timesheet     service.TimesheetService
	Jurisdiction  service.JurisdictionService
	Reimbursement service.ReimbursementService
	Payroll       service.PayrollService
	Payslip       service.PayslipService
}

// NewRouter assembles every route group from the API lane (1a/1b/1c) behind
// the global middleware chain: request logging (outermost, so it sees every
// response including auth failures), panic recovery, then JWT authentication
// (populates authctx.Actor before any route-specific RequireRole/
// RequireSelfOrRole check, which each Register*Routes call already wired in
// at registration time).
func NewRouter(svcs Services, jwtSecret []byte, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()

	RegisterEmploymentRoutes(mux, svcs.Employment)
	RegisterTimesheetRoutes(mux, svcs.Timesheet)
	RegisterJurisdictionRoutes(mux, svcs.Jurisdiction)
	RegisterReimbursementRoutes(mux, svcs.Reimbursement)
	RegisterPayrollRoutes(mux, svcs.Payroll)
	RegisterPayslipRoutes(mux, svcs.Payslip)

	var handler http.Handler = mux
	handler = Authenticate(jwtSecret)(handler)
	handler = Recover(logger)(handler)
	handler = RequestLogging(logger)(handler)
	return handler
}
