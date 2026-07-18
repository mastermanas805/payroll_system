# Payroll System

## Functional Requirements

Company has employee types (full-time salaried, hourly contractor, intern). Run monthly payroll: compute gross, apply deductions (tax, PF, insurance), add approved reimbursements, generate payslips. Must support multiple countries and multiple currencies.

## Non-Functional Requirements

### Correctness & data integrity

- `Money` uses integer minor units, not floats — no rounding drift through the tax/PF/insurance pipeline.
- `EmploymentRecord` and `Payslip` history is append-only; corrections never rewrite the past (`ArrearsAdjustment` instead), so the audit trail is always reconstructable.

### Consistency & concurrency control

- Only one `PayrollRun` may be `InProgress` company-wide at a time — enforced via a singleton `payroll_run_lock` row taken with a `BEGIN IMMEDIATE` transaction in `internal/sqlite/payroll_repository.go`, for the duration of `RunPayroll`/`RetryPayrollRun`. SQLite is inherently single-writer per database file, so this is a correctness mechanism (not just an in-process mutex) without needing Postgres-style advisory locks — it also still holds if the process restarts mid-run, since the lock lives in the database file, not in memory.
- `EmploymentService`'s mutating calls (`OffboardEmployee`, `ReviseCompensation`, `RelocateJurisdiction`) check that same lock before applying a change. If a `PayrollRun` covering the affected period is `InProgress`, they fail fast with `ErrPayrollRunInProgress` rather than blocking indefinitely — a revision can never land half-applied mid-run.
- `RunPayroll` processes employees sequentially, no worker pool. Acceptable at the assumed scale (hundreds to low-thousands of employees); worth revisiting only if that scale assumption changes.

### Durability

`PayrollRun` / `PayrollEntry` state is written through the `PayrollRepository` interface (`internal/repository/payroll_repository.go`) rather than held only in process memory, backed by `internal/sqlite/payroll_repository.go`:

```go
type PayrollRepository interface {
    SaveRun(ctx context.Context, run *PayrollRun) error
    SaveEntry(ctx context.Context, runID string, entry *PayrollEntry) error
    LoadRun(ctx context.Context, runID string) (*PayrollRun, error)
}
```

An entry is marked `Success` only after its write commits to the SQLite database file — that write is the commit point (wrapped in the shared `TxManager` alongside its `Payslip` write, so the two never land separately). If the process crashes mid-run, `RetryPayrollRun` reloads the run from the repository and reprocesses whatever isn't durably `Success`, through the exact same path a normal per-employee failure retry would take.

### Idempotency

Crash-recovery and ordinary failed-entry retry resolve through the same mechanism — `PayrollRepository` plus `RetryPayrollRun` — so there's exactly one retry code path to reason about, not two.

### Security & access (assumed, not modeled in the interfaces above)

Mutating operations (`EmploymentService`, `PayrollService`, `JurisdictionService`) are restricted to an HR/admin actor; `PayslipService.GetPayslip` is restricted to the owning employee or HR. Out of scope for this exercise's code, but worth stating as an assumption rather than leaving implicit.

## Design Requirements

- Strategy per employee type for salary computation.
- Decorator or ordered pipeline for deductions/additions.
- `PayrollRun` as a batch entity with per-employee status.
- Payslip generation.

## Follow-ups

- Mid-month joiner/leaver proration.
- Retroactive salary revision.
- Idempotent re-run of a failed payroll run.
- One employee's failure not aborting the batch.

## Entities

### Employment (append-only timeline)

- `Employee` — id, name, contact. Pure identity; never mutates type/comp/jurisdiction directly.
- `EmploymentRecord` — employeeID, `EmployeeType`, `Compensation`, `Jurisdiction`, `startDate`, `endDate` (nil = currently active). Any change to type, compensation, or jurisdiction closes the current record and opens a new one — history is never rewritten. This one mechanism covers type changes, raises, relocations, and mid-period joiner/leaver proration (the active record's date range vs. the pay period).
- `EmployeeType` enum — `FullTimeSalaried`, `HourlyContractor`, `Intern`.
- `Compensation` — value object: amount + base `Currency` (e.g. a company-wide USD comp band), shape depends on `EmployeeType` (annual salary / hourly rate / stipend).

### Rules & currency

- `Jurisdiction` — id, region, owns `TaxRule`, `PFRule`, `InsuranceRule`, and the payout `Currency` for that country.
- `Currency` — ISO code value type (e.g. `USD`, `INR`).
- `Money` — value object: integer minor-unit amount + `Currency`. Used for every money-bearing field instead of raw numbers.
- `TaxRule`/`PFRule` — a rate in basis points (1 bps = 0.01%), applied as integer math (`amount * bps / 10000`) so no float ever enters the deduction path. `InsuranceRule` is a flat per-period `Money` premium instead of a rate, since insurance typically isn't salary-proportional.
- `ExchangeRate` — fromCurrency, toCurrency, rate (stored as `rateMicros` = rate × 1,000,000, again to keep conversion as integer math), effectiveDate. Versioned, looked up per run and snapshotted rather than read live, so a later rate correction never changes a historical payslip.
- `Timesheet` / `HoursEntry` — hours logged in a period; feeds `HourlyContractorStrategy` only.

### Strategy (salary computation per employee type)

- `SalaryStrategy` interface — `ComputeGross(record EmploymentRecord, segment DateRange) GrossPay`. Converts `Compensation`'s base currency into the segment's `Jurisdiction` payout currency via the snapshotted `ExchangeRate`.
  - `FullTimeSalariedStrategy`
  - `HourlyContractorStrategy`
  - `InternStrategy`
- `GrossPay` — value object.

### Pipeline (deductions/additions, ordered)

- `PayComponent` interface — `Apply(amount, ctx) (newAmount, PayslipLineItem)`.
  - Deductions: `TaxDeduction`, `PFDeduction`, `InsuranceDeduction` (parameterized by the segment's `Jurisdiction` rules).
  - Additions: `ReimbursementAddition`, `ArrearsAdjustmentAddition`.
- `PayComponentPipeline` — ordered `[]PayComponent`. Fixed order is deductions first, then additions: tax/PF/insurance are computed against gross alone, and reimbursements/arrears are added only after — so neither ever becomes part of the taxable base.
- `Reimbursement` — id, employeeID, amount, category, period. Consumed as pre-approved only; no approval workflow modeled here.
- `ArrearsAdjustment` — id, employeeID, correctedRecordID, originPeriod, amount, reason, status (`Pending`/`Applied`), appliedInRunID. Captures a retroactive salary correction without ever touching the closed `EmploymentRecord` or the historical `Payslip`; gets paid out as an addition in the next open run.

### Payslip

- `Payslip` — employeeID, period, `[]PayslipSegment`, net, generatedAt.
- `PayslipSegment` — employmentRecordID, dateRange (sub-window within the period), gross, `[]PayslipLineItem`, segmentNet, `baseCurrency`, `payoutCurrency`, `appliedRate` (numeric value copied in for audit immutability). Multiple segments let one payslip cover, e.g., an employee offboarded mid-month and re-onboarded under a new `EmploymentRecord` in the same period.
- `PayslipLineItem` — label, amount (`Money`), kind (`Earning`/`Deduction`).

### Batch

- `PayrollRun` — id, `PayPeriod`, `RunStatus`, `[]PayrollEntry`, createdAt. One global run per period across the whole company, spanning all countries/currencies.
- `PayrollEntry` — employeeID, `EntryStatus` (`Pending`/`Success`/`Failed`), `*Payslip`, failureReason, attemptCount. Exactly one entry per employee per run, regardless of segment count.
- `PayPeriod` — month, year, start/end.
- `RunStatus` enum — `Pending`, `InProgress`, `Completed`, `PartiallyFailed`.
- `EntryStatus` enum — `Pending`, `Success`, `Failed`.

### Orchestration

- `PayrollProcessor` — per employee: finds the `EmploymentRecord`(s) overlapping the period, resolves `SalaryStrategy` + `Jurisdiction` rules per record, computes segment gross (converting currency via a snapshotted `ExchangeRate`), runs the deduction/addition pipeline, assembles segments into one `Payslip`, and sets the `PayrollEntry` status. Each employee is processed inside its own error boundary so one failure doesn't abort the batch. Re-running a `PayrollRun` only reprocesses entries still `Failed`/`Pending`; `Success` entries are left untouched.

## Key design decisions

- A type, compensation, or jurisdiction change is always modeled as closing the current `EmploymentRecord` and opening a new one — one uniform mechanism instead of separate "type change" and "salary revision" logic.
- Deduction rules (tax/PF/insurance) are configured per `Jurisdiction`, not hardcoded or per-employee.
- Reimbursements are consumed as already-approved; this system does not own an approval workflow.
- A `PayrollRun` is always the whole company for one period — never scoped to a department or country — with per-employee currency handled at the entry/segment level.
- Retroactive corrections never rewrite a closed `EmploymentRecord` or a historical `Payslip`; they're captured as a separate `ArrearsAdjustment` paid out in a later run.
- Compensation is denominated in a base currency (e.g. company-wide USD comp bands); payout currency comes from the employee's `Jurisdiction`. The `ExchangeRate` used is snapshotted onto the `PayslipSegment` at computation time, not re-resolved on read.
- No floats anywhere in the money path: `Money` amounts are integer minor units, deduction rates are integer basis points, and exchange rates are integer `rateMicros` — every conversion and deduction is exact integer math, with rounding (via `math.Round`) happening exactly once, at the point a prorated or converted amount is written into a new `Money`.
- The deduction/addition pipeline order is fixed, not configurable per employee: tax/PF/insurance always run against gross first, reimbursements and arrears are always added last — this is what keeps reimbursements and arrears out of the taxable base without needing a separate "is this taxable" flag on each component.
- Database target is SQLite (`modernc.org/sqlite`, pure Go driver), not Postgres — chosen for a single-process, zero-infra deployment. This changes how the "one `PayrollRun` in progress at a time" guarantee is implemented (a locked row via `BEGIN IMMEDIATE`, not a Postgres advisory lock) but not the guarantee itself; see the Consistency & concurrency control NFR.

## APIs

Go interfaces grouped by bounded context, in the same style as `splitwise/main.go`. `RunPayroll` is synchronous (blocks until the batch completes).

### `EmploymentService`

Manages the `Employee` / `EmploymentRecord` timeline.

```go
CreateEmployee(name string, contact ContactInfo) (*Employee, error)
OnboardEmployee(employeeID string, empType EmployeeType, comp Compensation, jurisdictionID string, effectiveDate time.Time) (*EmploymentRecord, error)
OffboardEmployee(employeeID string, effectiveDate time.Time) error
ReviseCompensation(employeeID string, newComp Compensation, effectiveDate time.Time) (*EmploymentRecord, error)
RelocateJurisdiction(employeeID string, jurisdictionID string, effectiveDate time.Time) (*EmploymentRecord, error)
GetCurrentEmploymentRecord(employeeID string) (*EmploymentRecord, error)
GetEmploymentHistory(employeeID string) ([]EmploymentRecord, error)
```

`OnboardEmployee` is reused for both first hire and re-onboarding after an offboard (same underlying "open a new record" operation). `ReviseCompensation` / `RelocateJurisdiction` close the current record and open a new one; if `effectiveDate` falls inside a period that already has a completed `PayrollRun`, this is where an `ArrearsAdjustment` is created internally — no separate public call for that.

### `TimesheetService`

Hours for `HourlyContractorStrategy`.

```go
SubmitHours(employeeID string, period PayPeriod, hours float64) error
GetHours(employeeID string, period PayPeriod) (*Timesheet, error)
```

### `JurisdictionService`

Country rule/config admin.

```go
CreateJurisdiction(name string, currency Currency, tax TaxRule, pf PFRule, insurance InsuranceRule) (*Jurisdiction, error)
UpdateRules(jurisdictionID string, tax TaxRule, pf PFRule, insurance InsuranceRule) error
GetJurisdiction(jurisdictionID string) (*Jurisdiction, error)
SetExchangeRate(from, to Currency, rate float64, effectiveDate time.Time) (*ExchangeRate, error)
GetExchangeRate(from, to Currency, asOf time.Time) (*ExchangeRate, error)
```

### `ReimbursementService`

Pre-approved reimbursements only.

```go
SubmitReimbursement(employeeID string, amount Money, category string, period PayPeriod) (*Reimbursement, error)
GetReimbursements(employeeID string, period PayPeriod) ([]Reimbursement, error)
```

### `PayrollService`

The batch run.

```go
RunPayroll(period PayPeriod) (*PayrollRun, error)
RetryPayrollRun(runID string) (*PayrollRun, error)
GetPayrollRun(runID string) (*PayrollRun, error)
GetPayrollRunByPeriod(period PayPeriod) (*PayrollRun, error)
GetEntryStatus(runID string, employeeID string) (*PayrollEntry, error)
```

`RunPayroll` iterates every employee's active `EmploymentRecord`(s) for the period, isolating per-employee errors into a `Failed` `PayrollEntry` rather than aborting the batch. `RetryPayrollRun` re-walks the same run's entries and only reprocesses ones still `Failed`/`Pending` — the idempotency guarantee is implicit in entry status, no separate idempotency key needed.

### `PayslipService`

Read side.

```go
GetPayslip(employeeID string, period PayPeriod) (*Payslip, error)
ListPayslips(employeeID string) ([]Payslip, error)
```

### Follow-ups → API mapping

- Mid-month joiner/leaver proration — internal to `RunPayroll`, derived from `EmploymentRecord` dates vs. the period; no dedicated endpoint.
- Retroactive salary revision — `ReviseCompensation` plus the auto-generated `ArrearsAdjustment`.
- Idempotent re-run of a failed run — `RetryPayrollRun`.
- One employee's failure not aborting the batch — `RunPayroll`'s per-employee error isolation, visible via `GetEntryStatus` / `PayrollEntry.failureReason`.

## Project Layout

A layered Go service: `internal/domain` has zero external imports; `internal/repository` defines interfaces ("ports") against domain types only; `internal/sqlite` is the only package that imports the SQLite driver and implements those interfaces ("adapters"); `internal/service` depends on domain + repository interfaces, **never** on `internal/sqlite` directly; `internal/dto` maps domain ↔ JSON; `internal/api` is the HTTP transport. `cmd/payroll/main.go` is the only place a concrete SQLite repository gets wired into a service.

DB tooling: `modernc.org/sqlite` (pure Go, no CGO, so the project builds anywhere without a C toolchain) via `database/sql`, hand-written SQL per repository method (no ORM), numbered SQL files under `migrations/` in SQLite dialect (`TEXT` primary keys for UUIDs, ISO-8601 `TEXT` for timestamps, `INTEGER` for Money's minor-unit amounts — no native `DECIMAL`/array/JSONB types to lean on). Domain structs carry no `json`/`db` tags — those live in `dto/` and `sqlite/` respectively, keeping persistence and API concerns out of business logic. Auth: `golang-jwt/jwt/v5` for the bearer-token middleware; IDs generated via `google/uuid`.

```
payroll_system/
├── go.mod
├── go.sum
├── readme.md
├── Makefile
├── migrations/
│   ├── 0001_create_jurisdictions.{up,down}.sql
│   ├── 0002_create_employees.{up,down}.sql
│   ├── 0003_create_employment_records.{up,down}.sql
│   ├── 0004_create_exchange_rates.{up,down}.sql
│   ├── 0005_create_timesheets.{up,down}.sql
│   ├── 0006_create_reimbursements.{up,down}.sql
│   ├── 0007_create_arrears_adjustments.{up,down}.sql
│   ├── 0008_create_payroll_runs.{up,down}.sql
│   ├── 0009_create_payroll_entries.{up,down}.sql
│   ├── 0010_create_payslips.{up,down}.sql
│   └── 0011_create_audit_log.{up,down}.sql        (proposed, not yet confirmed — see below)
│
├── cmd/
│   └── payroll/
│       └── main.go                                 (config → db handle → repos → services → handlers → http.Server)
│
└── internal/
    ├── config/
    │   └── config.go
    │
    ├── domain/                                      (zero external imports)
    │   ├── employee.go
    │   ├── employment_record.go
    │   ├── jurisdiction.go
    │   ├── money.go
    │   ├── exchange_rate.go
    │   ├── timesheet.go
    │   ├── salary_strategy.go
    │   ├── pay_component.go
    │   ├── deductions.go
    │   ├── additions.go
    │   ├── reimbursement.go
    │   ├── arrears_adjustment.go
    │   ├── payslip.go
    │   ├── payroll_run.go
    │   ├── audit_entry.go                           (proposed)
    │   └── errors.go
    │
    ├── repository/                                  (ports — interfaces only)
    │   ├── employee_repository.go
    │   ├── employment_record_repository.go
    │   ├── jurisdiction_repository.go
    │   ├── exchange_rate_repository.go
    │   ├── timesheet_repository.go
    │   ├── reimbursement_repository.go
    │   ├── payroll_repository.go
    │   ├── payslip_repository.go
    │   └── audit_log_repository.go                  (proposed)
    │
    ├── sqlite/                                      (adapters — only package importing the SQLite driver)
    │   ├── db.go                                     (opens the .db file via database/sql + modernc.org/sqlite)
    │   ├── tx.go                                     (TxManager / Unit of Work)
    │   ├── errors.go                                 (SQLite error code → domain error mapping)
    │   ├── employee_repository.go
    │   ├── employment_record_repository.go
    │   ├── jurisdiction_repository.go
    │   ├── exchange_rate_repository.go
    │   ├── timesheet_repository.go
    │   ├── reimbursement_repository.go
    │   ├── payroll_repository.go                     (owns the payroll_run_lock row, see NFR)
    │   ├── payslip_repository.go
    │   └── audit_log_repository.go                   (proposed)
    │
    ├── service/                                      (depends on domain + repository interfaces only)
    │   ├── employment_service.go
    │   ├── timesheet_service.go
    │   ├── jurisdiction_service.go
    │   ├── reimbursement_service.go
    │   ├── payroll_service.go
    │   ├── payroll_processor.go
    │   └── payslip_service.go
    │
    ├── dto/                                          (JSON shapes + domain↔dto mappers)
    │   ├── employee_dto.go
    │   ├── employment_dto.go
    │   ├── jurisdiction_dto.go
    │   ├── reimbursement_dto.go
    │   ├── payroll_run_dto.go
    │   ├── payslip_dto.go
    │   └── error_dto.go
    │
    ├── api/                                          (HTTP transport)
    │   ├── router.go
    │   ├── employment_handler.go
    │   ├── timesheet_handler.go
    │   ├── jurisdiction_handler.go
    │   ├── reimbursement_handler.go
    │   ├── payroll_handler.go
    │   ├── payslip_handler.go
    │   └── middleware.go                              (logging, recover, RBAC via authctx)
    │
    └── platform/                                     (cross-cutting utils, no business logic)
        ├── clock/clock.go                            (Clock interface — testable "now" for proration/effective dates)
        ├── idgen/idgen.go                             (centralized ID generation)
        ├── httpx/{response.go, errors.go}             (JSON responses, domain error → HTTP status mapping)
        ├── pagination/pagination.go                   (shared list-endpoint request/response types)
        ├── logging/logger.go                           (structured logger setup)
        ├── validate/validate.go                        (DTO validation helpers)
        └── authctx/authctx.go                          (Role type + context helpers backing the RBAC NFR)
```

Every file under `domain/`, `repository/`, `sqlite/`, `service/`, `dto/`, and `api/` is paired with a `_test.go`, omitted above for readability.

Explicitly **not** planned: a generic `BaseRepository[T]` CRUD abstraction over Go generics. The aggregates' query shapes differ enough (date-range lookups, status filters, currency joins) that a shared generic repo tends to produce a leaky abstraction rather than real reuse — `tx.go` + `errors.go` are the actual reuse mechanism, and each repository's queries stay hand-written.

Items marked **(proposed)** — the `AuditLog` repository/table/domain type — are additive beyond the original scope and not yet confirmed; drop them if you'd rather leave auditability at "history is append-only" without a dedicated who-did-what log.

## Team & Build Plan

Eleven independently-developed tracks across three swim lanes, integrated at the end — but only after one blocking foundation phase, since every track codes against interfaces that phase freezes. Two governance roles sit above the swim lanes to keep the parallel-agent model from drifting.

**Chosen execution mode**: this build is being implemented directly by a single continuous writer (not dispatched as real parallel subagents in isolated worktrees). The 11-agent/3-swim-lane breakdown below still describes the module boundaries and dependency order — Phase 0 first, then the service/API/database work in the same dependency-respecting order — it's just executed sequentially by one implementer rather than eleven. Switching to actual parallel subagents later is possible but would need `git init` plus re-briefing each agent from scratch, since a fresh subagent has no memory of this conversation.

### Governance: Product Manager & Team Lead

Neither role writes application code — both exist because splitting work into 11 independently-built tracks only stays coherent if someone owns scope decisions and someone owns interface/integration integrity.

**Product Manager**
- Owns the "why": resolves open scope questions before Phase 0 starts — the `(proposed)` `AuditLog` items in Project Layout are exactly the kind of call the PM makes, not something an execution agent should decide mid-build.
- Reviews the Phase 0 API contract table against the Functional/Non-Functional Requirements and Follow-ups sections before any Phase 1 agent is dispatched — a contract that's internally consistent but misses a Follow-up (e.g. no route needed to trigger retroactive revision) is far cheaper to catch here than after 11 agents have built against it.
- Writes the acceptance criteria / definition-of-done for each Phase 1 agent (e.g., "2b is done when all three `SalaryStrategy` impls pass the proration and mid-month join/leave test cases from Follow-ups").
- Final sign-off at Phase 2: checks the integrated system against the original requirements, not just against the frozen contract.

**Team Lead**
- Owns the "how": authors Phase 0's frozen interfaces and types directly — a single coordinated artifact, not something to split across agents.
- Is the sole point of change control during Phase 1: if any agent discovers it needs a different signature than what Phase 0 froze (e.g. `PayComponent` needs an extra parameter), that request goes through the Team Lead, who approves it and broadcasts the change to every other agent depending on that interface. An agent silently deciding this on its own is exactly what would break the "nobody imports anybody else's package" independence the plan relies on.
- Runs the sync points between phases: decides when enough of Phase 1 has landed to start Phase 2, and dispatches agents in stages if not all 11 can run truly concurrently (e.g. resource-constrained execution).
- Owns Phase 2 integration end-to-end: performs the wiring in `cmd/payroll/main.go`, runs the full test suite, and reconciles drift between tracks.

### Phase 0 — Contract & Auth Foundation (sequential, blocks everyone)

**1. API contract** — every route derived from the `APIs` section above:

| Method | Route | Service call | Auth |
|---|---|---|---|
| POST | `/employees` | `CreateEmployee` | HR_ADMIN |
| POST | `/employees/{id}/employment-records` | `OnboardEmployee` | HR_ADMIN |
| POST | `/employees/{id}/offboard` | `OffboardEmployee` | HR_ADMIN |
| POST | `/employees/{id}/compensation-revisions` | `ReviseCompensation` | HR_ADMIN |
| POST | `/employees/{id}/relocations` | `RelocateJurisdiction` | HR_ADMIN |
| GET | `/employees/{id}/employment-records/current` | `GetCurrentEmploymentRecord` | HR_ADMIN |
| GET | `/employees/{id}/employment-records` | `GetEmploymentHistory` | HR_ADMIN |
| PUT | `/employees/{id}/timesheets/{period}` | `SubmitHours` | HR_ADMIN |
| GET | `/employees/{id}/timesheets/{period}` | `GetHours` | HR_ADMIN |
| POST | `/jurisdictions` | `CreateJurisdiction` | HR_ADMIN |
| PATCH | `/jurisdictions/{id}/rules` | `UpdateRules` | HR_ADMIN |
| GET | `/jurisdictions/{id}` | `GetJurisdiction` | HR_ADMIN |
| POST | `/exchange-rates` | `SetExchangeRate` | HR_ADMIN |
| GET | `/exchange-rates` | `GetExchangeRate` | HR_ADMIN |
| POST | `/employees/{id}/reimbursements` | `SubmitReimbursement` | HR_ADMIN |
| GET | `/employees/{id}/reimbursements` | `GetReimbursements` | HR_ADMIN or self |
| POST | `/payroll-runs` | `RunPayroll` | HR_ADMIN |
| POST | `/payroll-runs/{id}/retry` | `RetryPayrollRun` | HR_ADMIN |
| GET | `/payroll-runs/{id}` | `GetPayrollRun` | HR_ADMIN |
| GET | `/payroll-runs` | `GetPayrollRunByPeriod` | HR_ADMIN |
| GET | `/payroll-runs/{id}/entries/{employeeId}` | `GetEntryStatus` | HR_ADMIN |
| GET | `/employees/{id}/payslips/{period}` | `GetPayslip` | HR_ADMIN or self |
| GET | `/employees/{id}/payslips` | `ListPayslips` | HR_ADMIN or self |

**2. Auth/authz middleware** (`internal/platform/authctx/`, `internal/api/middleware.go`) — JWT bearer tokens, stateless (no session store):
- `authctx.Actor{ID, Role}`, `authctx.WithActor(ctx, actor)`, `authctx.ActorFromContext(ctx)`.
- `Authenticate` — parses `Authorization: Bearer <jwt>`, validates signature/expiry, populates `authctx.Actor` from claims (`sub` = actor ID, `role` = `HR_ADMIN`/`EMPLOYEE`); 401 on failure.
- `RequireRole(roles ...Role)` — 403 if the actor's role isn't allowed.
- `RequireSelfOrRole(Role)` — for the payslip/reimbursement "self or HR" routes: allow if the actor's role matches, or `actor.ID` equals the `{id}` path param.

**3. Frozen types everyone codes against**: `internal/domain/*.go` structs (fields only, no logic yet), `internal/repository/*.go` interfaces (ports, signatures only), `internal/dto/*.go` structs with `json` tags matching the contract table above, the `SalaryStrategy` interface + `GrossPay` type, the `PayComponent` interface + `PayComponentPipeline` type, and the `TxManager`/`Querier` interface + `mapSQLiteError` function signature (bodies TBD — just the contract). These last three are what let the service and database lanes split further than one agent apiece.

### Phase 1 — Eleven agents across three swim lanes (parallel, start only after Phase 0 merges, dispatched by the Team Lead)

**API lane (3 agents)**

| Agent | Owns |
|---|---|
| 1a | `employment_handler.go`, `timesheet_handler.go` |
| 1b | `jurisdiction_handler.go`, `reimbursement_handler.go` |
| 1c | `payroll_handler.go`, `payslip_handler.go` |

Each builds its handlers per the contract table, applies the Phase-0 middleware, validates the request DTO, then calls a **stub service** (a throwaway struct satisfying the real service interface, returning canned DTOs) instead of real logic. `router.go` assembly is a short integration step at Phase 2, not its own agent.

**Service lane (5 agents)**

| Agent | Owns | Depends on |
|---|---|---|
| 2a | `EmploymentService`, `TimesheetService`, `JurisdictionService` | repository interfaces |
| 2b | `SalaryStrategy` impls (FullTime/Hourly/Intern) + currency conversion | domain types, `ExchangeRateRepository` interface |
| 2c | `PayComponent` pipeline, `deductions.go`, `additions.go`, `Reimbursement`/`ArrearsAdjustment` logic | domain types |
| 2d | `PayrollProcessor`, `PayrollService`, `PayslipService` | only the frozen interfaces from 2a/2b/2c — fakes them, doesn't wait for their code |
| 2e | `platform/{clock,idgen,logging,pagination}` | nothing — pure utility, fastest to finish |

Each implements the relevant rules from Follow-ups (proration, retroactive revision, idempotent retry, failure isolation) unit-tested against hand-written in-memory fakes — none of them touch SQLite.

**Database lane (3 agents)**

| Agent | Owns |
|---|---|
| 3a | Employee + EmploymentRecord + Jurisdiction + ExchangeRate repos, migrations 0001–0004 |
| 3b | Timesheet + Reimbursement + ArrearsAdjustment repos, migrations 0005–0007 |
| 3c | PayrollRun/Entry + Payslip repos, migrations 0008–0010, **and** the real `tx.go`/`errors.go` implementation + the `payroll_run_lock` row mechanism |

3a and 3b code their SQL against the `Querier`/error-mapping signatures frozen in Phase 0, so they don't wait on 3c to finish the real bodies.

All 11 depend only on Phase 0's frozen interfaces — none import each other's packages, so none can compile-break each other. Pushing further than this (splitting each repository or each strategy impl into its own agent) hits diminishing returns for a codebase this size: every extra agent needs one more frozen interface and one more integration seam, for tracks already down to single files.

### Phase 2 — Integration (owned by the Team Lead)

1. In `cmd/payroll/main.go`, swap the API lane's stub services for the service lane's real ones, and assemble `router.go` from 1a/1b/1c's route groups.
2. Swap the service lane's fake repositories for the database lane's real SQLite ones, in the same wiring.
3. Run the API lane's contract tests now hitting real logic + real DB, plus a new end-to-end suite covering the golden path and the four follow-up scenarios.
4. Reconcile whatever drifted (a DTO field assumed differently, an interface change one agent needed mid-build) — Phase 0's freeze and the Team Lead's change-control role minimize this, don't eliminate it.
5. Product Manager sign-off against the original Functional/Non-Functional Requirements and Follow-ups.
