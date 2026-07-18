#!/usr/bin/env python3
"""
Generates the Postman collection + environment for the Payroll System.

Regenerate after changing scenarios: `python3 postman/generate_collection.py`
writes payroll-collection.json and payroll-environment.json alongside this
script. Test scripts recompute expected payslip figures in JS (mirroring
Money.ApplyBps / MulFraction / ConvertUsing) rather than hardcoding numbers,
since hand-computing multi-step integer/rounding arithmetic is error-prone.
"""
import json
import uuid
import os

HERE = os.path.dirname(os.path.abspath(__file__))

# ---- shared JS snippets -----------------------------------------------

JWT_HELPERS = """
function base64url(wordArray) {
    let s = CryptoJS.enc.Base64.stringify(wordArray);
    return s.replace(/=+$/, '').replace(/\\+/g, '-').replace(/\\//g, '_');
}
function mintJWT(sub, role, secret) {
    const header = { alg: "HS256", typ: "JWT" };
    const now = Math.floor(Date.now() / 1000);
    const payload = { sub: sub, role: role, iat: now, exp: now + 3600 };
    const encHeader = base64url(CryptoJS.enc.Utf8.parse(JSON.stringify(header)));
    const encPayload = base64url(CryptoJS.enc.Utf8.parse(JSON.stringify(payload)));
    const signingInput = encHeader + "." + encPayload;
    const signature = base64url(CryptoJS.HmacSHA256(signingInput, secret));
    return signingInput + "." + signature;
}
""".strip("\n")

COLLECTION_PREREQUEST = JWT_HELPERS + """

const secret = pm.environment.get("jwt_secret") || "dev-secret-change-me";
const hrActorId = pm.environment.get("hr_actor_id") || "hr-1";
const token = mintJWT(hrActorId, "HR_ADMIN", secret);
pm.environment.set("hr_token", token);
pm.request.headers.upsert({ key: "Authorization", value: "Bearer " + token });
"""

MONEY_MATH_HELPERS = """
// Mirrors internal/domain/money.go exactly: ApplyBps truncates toward zero
// (plain integer division, no float ever enters this path); MulFraction and
// ConvertUsing round exactly once via Math.round, matching Go's math.Round
// usage at the single point a prorated/converted amount becomes a new Money.
function applyBps(amountMinor, bps) { return Math.trunc(amountMinor * bps / 10000); }
function mulFraction(amountMinor, numerator, denominator) { return Math.round(amountMinor * numerator / denominator); }
function convertUsing(amountMinor, rateMicros) { return Math.round(amountMinor * rateMicros / 1000000); }
function daysBetween(startISO, endISO) {
    const start = Date.parse(startISO + "T00:00:00Z");
    const end = Date.parse(endISO + "T00:00:00Z");
    return Math.round((end - start) / 86400000);
}
""".strip("\n")


def employee_prerequest(employee_id_var):
    return (
        JWT_HELPERS
        + f"""

const secret = pm.environment.get("jwt_secret") || "dev-secret-change-me";
const sub = pm.environment.get("{employee_id_var}");
const token = mintJWT(sub, "EMPLOYEE", secret);
pm.request.headers.upsert({{ key: "Authorization", value: "Bearer " + token }});
"""
    )


def no_auth_prerequest():
    return "pm.request.headers.remove('Authorization');"


def lines(script_text):
    return [l for l in script_text.split("\n")]


def event(prerequest=None, test=None):
    ev = []
    if prerequest:
        ev.append({"listen": "prerequest", "script": {"type": "text/javascript", "exec": lines(prerequest)}})
    if test:
        ev.append({"listen": "test", "script": {"type": "text/javascript", "exec": lines(test)}})
    return ev


def req(name, method, url, body=None, prerequest=None, test=None, query_note=None):
    item = {"name": name, "event": event(prerequest, test), "request": {
        "method": method,
        "header": ([{"key": "Content-Type", "value": "application/json"}] if body is not None else []),
        "url": url,
    }, "response": []}
    if body is not None:
        item["request"]["body"] = {"mode": "raw", "raw": json.dumps(body, indent=2),
                                    "options": {"raw": {"language": "json"}}}
    return item


def folder(name, items, description=None):
    f = {"name": name, "item": items}
    if description:
        f["description"] = description
    return f


BASE = "{{base_url}}"

# ---- 00: Setup jurisdictions & exchange rates --------------------------

setup_items = [
    req("Create Jurisdiction: US (USD)", "POST", f"{BASE}/jurisdictions",
        body={"name": "United States", "currency": "USD", "taxBps": 2000, "pfBps": 1200,
              "insurancePremium": {"amountMinor": 5000, "currency": "USD"}},
        test="""
pm.test("201 Created", () => pm.response.to.have.status(201));
const j = pm.response.json();
pm.environment.set("us_jurisdiction_id", j.id);
pm.test("currency is USD", () => pm.expect(j.currency).to.eql("USD"));
"""),
    req("Create Jurisdiction: India (INR)", "POST", f"{BASE}/jurisdictions",
        body={"name": "India", "currency": "INR", "taxBps": 1000, "pfBps": 1200,
              "insurancePremium": {"amountMinor": 200000, "currency": "INR"}},
        test="""
pm.test("201 Created", () => pm.response.to.have.status(201));
const j = pm.response.json();
pm.environment.set("india_jurisdiction_id", j.id);
"""),
    req("Create Jurisdiction: Eurozone (EUR) - no rate set yet", "POST", f"{BASE}/jurisdictions",
        body={"name": "Eurozone", "currency": "EUR", "taxBps": 1500, "pfBps": 1000,
              "insurancePremium": {"amountMinor": 3000, "currency": "EUR"}},
        test="""
pm.test("201 Created", () => pm.response.to.have.status(201));
const j = pm.response.json();
pm.environment.set("eurozone_jurisdiction_id", j.id);
""",
        ),
    req("Set Exchange Rate USD -> INR (83.0)", "POST", f"{BASE}/exchange-rates",
        body={"from": "USD", "to": "INR", "rate": 83.0, "effectiveDate": "2026-01-01"},
        test="""
pm.test("201 Created", () => pm.response.to.have.status(201));
const r = pm.response.json();
pm.test("rate is 83.0", () => pm.expect(r.rate).to.eql(83));
"""),
]

# ---- 01: Onboard employees ---------------------------------------------

def onboard_body(emp_type, basis, amount_minor, currency, jurisdiction_var, effective_date):
    return {
        "employeeType": emp_type,
        "compensationBasis": basis,
        "compensation": {"amountMinor": amount_minor, "currency": currency},
        "jurisdictionId": "{{" + jurisdiction_var + "}}",
        "effectiveDate": effective_date,
    }


def create_and_onboard(label, name_var, email, emp_type, basis, amount_minor, currency,
                        jurisdiction_var, effective_date, extra_test=""):
    create = req(f"Create Employee: {label}", "POST", f"{BASE}/employees",
                  body={"name": label, "email": email, "phone": "555-0100"},
                  test=f"""
pm.test("201 Created", () => pm.response.to.have.status(201));
const e = pm.response.json();
pm.environment.set("{name_var}_id", e.id);
""")
    onboard = req(f"Onboard: {label} ({emp_type})", "POST",
                   f"{BASE}/employees/{{{{{name_var}_id}}}}/employment-records",
                   body=onboard_body(emp_type, basis, amount_minor, currency, jurisdiction_var, effective_date),
                   test=f"""
pm.test("201 Created", () => pm.response.to.have.status(201));
const r = pm.response.json();
pm.environment.set("{name_var}_record_id", r.id);
{extra_test}
""")
    return [create, onboard]


onboard_items = []
onboard_items += create_and_onboard("Alice", "alice", "alice@example.com",
                                     "FULL_TIME_SALARIED", "ANNUAL_SALARY", 12000000, "USD",
                                     "us_jurisdiction_id", "2026-07-01")
onboard_items += create_and_onboard("Dinesh", "dinesh", "dinesh@example.com",
                                     "FULL_TIME_SALARIED", "ANNUAL_SALARY", 10000000, "USD",
                                     "india_jurisdiction_id", "2026-07-01")
onboard_items += create_and_onboard("Priya", "priya", "priya@example.com",
                                     "HOURLY_CONTRACTOR", "HOURLY_RATE", 5000, "USD",
                                     "us_jurisdiction_id", "2026-07-01")
onboard_items.append(req("Submit Timesheet: Priya (period 1, 160 hours)", "PUT",
                          f"{BASE}/employees/{{{{priya_id}}}}/timesheets/2026-07",
                          body={"hours": 160},
                          test="""pm.test("200 OK", () => pm.response.to.have.status(200));"""))
onboard_items += create_and_onboard("Rahul", "rahul", "rahul@example.com",
                                     "INTERN", "STIPEND", 200000, "USD",
                                     "us_jurisdiction_id", "2026-07-01")
onboard_items += create_and_onboard("Erik", "erik", "erik@example.com",
                                     "FULL_TIME_SALARIED", "ANNUAL_SALARY", 9000000, "USD",
                                     "eurozone_jurisdiction_id", "2026-07-01")

# ---- 02: Reimbursements -------------------------------------------------

reimbursement_items = [
    req("Submit Reimbursement: Alice (period 1)", "POST",
        f"{BASE}/employees/{{{{alice_id}}}}/reimbursements",
        body={"amount": {"amountMinor": 10000, "currency": "USD"}, "category": "Travel", "period": "2026-07"},
        test="""
pm.test("201 Created", () => pm.response.to.have.status(201));
const r = pm.response.json();
pm.test("amount matches", () => pm.expect(r.amount.amountMinor).to.eql(10000));
"""),
    req("Get Reimbursements: Alice (period 1)", "GET",
        f"{BASE}/employees/{{{{alice_id}}}}/reimbursements?period=2026-07",
        test="""
pm.test("200 OK", () => pm.response.to.have.status(200));
const list = pm.response.json();
pm.test("exactly one reimbursement", () => pm.expect(list.length).to.eql(1));
"""),
]

# ---- Payslip assertion helper -------------------------------------------

def payslip_test(period_start, period_end, segment_start, segment_end,
                  basis, base_amount_minor, base_currency,
                  tax_bps, pf_bps, insurance_minor, insurance_currency,
                  rate_micros, payout_currency,
                  reimbursement_minor=0, arrears_minor=0, hours=None, hourly_rate_minor=None,
                  expect_status=200):
    return MONEY_MATH_HELPERS + f"""

pm.test("status is {expect_status}", () => pm.response.to.have.status({expect_status}));
const p = pm.response.json();

const periodDays = daysBetween("{period_start}", "{period_end}");
const segmentDays = daysBetween("{segment_start}", "{segment_end}");
let grossBase;
"""+ (f"""grossBase = Math.round({hourly_rate_minor} * {hours});""" if hours is not None else (
        f"""grossBase = mulFraction({base_amount_minor}, segmentDays, 12 * periodDays);""" if basis == "ANNUAL_SALARY" else
        f"""grossBase = mulFraction({base_amount_minor}, segmentDays, periodDays);"""
    )) + f"""
const gross = convertUsing(grossBase, {rate_micros});
const tax = applyBps(gross, {tax_bps});
const pf = applyBps(gross, {pf_bps});
const insurance = {insurance_minor};
const reimbursement = {reimbursement_minor};
const arrears = {arrears_minor};
const expectedNet = gross - tax - pf - insurance + reimbursement + arrears;

const seg = p.segments[0];
pm.test("gross matches computed expectation", () => pm.expect(seg.gross.amountMinor).to.eql(gross));
pm.test("tax line item matches", () => pm.expect(seg.lineItems[0].amount.amountMinor).to.eql(tax));
pm.test("PF line item matches", () => pm.expect(seg.lineItems[1].amount.amountMinor).to.eql(pf));
pm.test("insurance line item matches", () => pm.expect(seg.lineItems[2].amount.amountMinor).to.eql(insurance));
pm.test("reimbursement line item matches", () => pm.expect(seg.lineItems[3].amount.amountMinor).to.eql(reimbursement));
pm.test("arrears line item matches", () => pm.expect(seg.lineItems[4].amount.amountMinor).to.eql(arrears));
pm.test("net matches computed expectation", () => pm.expect(p.net.amountMinor).to.eql(expectedNet));
pm.test("payout currency is {payout_currency}", () => pm.expect(p.net.currency).to.eql("{payout_currency}"));
"""

# ---- 03: Payroll Run 1 (golden path + failure isolation) ---------------

run1_items = [
    req("Run Payroll: Period 1 (2026-07)", "POST", f"{BASE}/payroll-runs",
        body={"period": "2026-07"},
        test="""
pm.test("201 Created", () => pm.response.to.have.status(201));
const run = pm.response.json();
pm.environment.set("run1_id", run.id);
pm.test("status is PARTIALLY_FAILED (Erik has no USD->EUR rate yet)",
    () => pm.expect(run.status).to.eql("PARTIALLY_FAILED"));
const erik = run.entries.find(e => e.employeeId === pm.environment.get("erik_id"));
pm.test("Erik's entry is FAILED", () => pm.expect(erik.status).to.eql("FAILED"));
pm.test("Erik's failureReason is non-empty", () => pm.expect(erik.failureReason).to.not.be.empty);
const alice = run.entries.find(e => e.employeeId === pm.environment.get("alice_id"));
pm.test("Alice's entry is SUCCESS despite Erik's failure (batch isolation)",
    () => pm.expect(alice.status).to.eql("SUCCESS"));
["dinesh_id","priya_id","rahul_id"].forEach(v => {
    const id = pm.environment.get(v);
    const entry = run.entries.find(e => e.employeeId === id);
    pm.test(v + " entry is SUCCESS", () => pm.expect(entry.status).to.eql("SUCCESS"));
});
"""),
    req("Get Payslip: Alice (period 1) - golden path math", "GET",
        f"{BASE}/employees/{{{{alice_id}}}}/payslips/2026-07",
        test=payslip_test("2026-07-01", "2026-08-01", "2026-07-01", "2026-08-01",
                           "ANNUAL_SALARY", 12000000, "USD",
                           2000, 1200, 5000, "USD",
                           1000000, "USD", reimbursement_minor=10000)),
    req("Get Payslip: Dinesh (period 1) - currency conversion USD->INR", "GET",
        f"{BASE}/employees/{{{{dinesh_id}}}}/payslips/2026-07",
        test=payslip_test("2026-07-01", "2026-08-01", "2026-07-01", "2026-08-01",
                           "ANNUAL_SALARY", 10000000, "USD",
                           1000, 1200, 200000, "INR",
                           83000000, "INR")),
    req("Get Payslip: Priya (period 1) - hourly rate x hours", "GET",
        f"{BASE}/employees/{{{{priya_id}}}}/payslips/2026-07",
        test=payslip_test("2026-07-01", "2026-08-01", "2026-07-01", "2026-08-01",
                           "HOURLY_RATE", None, "USD",
                           2000, 1200, 5000, "USD",
                           1000000, "USD", hours=160, hourly_rate_minor=5000)),
    req("Get Payslip: Rahul (period 1) - stipend basis", "GET",
        f"{BASE}/employees/{{{{rahul_id}}}}/payslips/2026-07",
        test=payslip_test("2026-07-01", "2026-08-01", "2026-07-01", "2026-08-01",
                           "STIPEND", 200000, "USD",
                           2000, 1200, 5000, "USD",
                           1000000, "USD")),
    req("Get Entry Status: Erik (period 1) - should be FAILED", "GET",
        f"{BASE}/payroll-runs/{{{{run1_id}}}}/entries/{{{{erik_id}}}}",
        test="""
pm.test("200 OK", () => pm.response.to.have.status(200));
const entry = pm.response.json();
pm.test("status is FAILED", () => pm.expect(entry.status).to.eql("FAILED"));
"""),
]

# ---- 04: Fix & retry Erik's failure -------------------------------------

fix_retry_items = [
    req("Set Exchange Rate USD -> EUR (0.92, backdated so July's lookup finds it)", "POST",
        f"{BASE}/exchange-rates",
        body={"from": "USD", "to": "EUR", "rate": 0.92, "effectiveDate": "2026-01-01"},
        test="""pm.test("201 Created", () => pm.response.to.have.status(201));"""),
    req("Retry Payroll Run 1 (Erik should now succeed)", "POST",
        f"{BASE}/payroll-runs/{{{{run1_id}}}}/retry",
        test="""
pm.test("200 OK", () => pm.response.to.have.status(200));
const run = pm.response.json();
pm.test("status is COMPLETED now", () => pm.expect(run.status).to.eql("COMPLETED"));
const erik = run.entries.find(e => e.employeeId === pm.environment.get("erik_id"));
pm.test("Erik's entry is SUCCESS after retry", () => pm.expect(erik.status).to.eql("SUCCESS"));
pm.test("Erik's attemptCount is 2 (reprocessed once)", () => pm.expect(erik.attemptCount).to.eql(2));
const alice = run.entries.find(e => e.employeeId === pm.environment.get("alice_id"));
pm.test("Alice's attemptCount is still 1 (Success entries untouched by retry)",
    () => pm.expect(alice.attemptCount).to.eql(1));
"""),
    req("Get Payslip: Erik (period 1) - converted via USD->EUR after retry", "GET",
        f"{BASE}/employees/{{{{erik_id}}}}/payslips/2026-07",
        test=payslip_test("2026-07-01", "2026-08-01", "2026-07-01", "2026-08-01",
                           "ANNUAL_SALARY", 9000000, "USD",
                           1500, 1000, 3000, "EUR",
                           920000, "EUR")),
]

# ---- 05: Retroactive revision (arrears) --------------------------------

revision_items = [
    req("Revise Compensation: Alice (raise, effective mid-completed-period-1)", "POST",
        f"{BASE}/employees/{{{{alice_id}}}}/compensation-revisions",
        body={"compensationBasis": "ANNUAL_SALARY",
              "compensation": {"amountMinor": 13200000, "currency": "USD"},
              "effectiveDate": "2026-07-16"},
        test="""
pm.test("201 Created", () => pm.response.to.have.status(201));
const r = pm.response.json();
pm.environment.set("alice_new_record_id", r.id);
pm.test("new compensation amount is 13,200,000", () => pm.expect(r.compensation.amountMinor).to.eql(13200000));
pm.test("new record starts 2026-07-16", () => pm.expect(r.startDate).to.eql("2026-07-16"));
// Not directly observable via API here (no arrears endpoint) - the next
// RunPayroll call (period 2, next request folder) will pay this out as an
// "Arrears Adjustment" line item, which is where we assert the exact amount.
"""),
]

# ---- 06: Mid-month proration + arrears payout (period 2) --------------

period2_items = [
    req("Create Employee: Bob (mid-month joiner)", "POST", f"{BASE}/employees",
        body={"name": "Bob MidJoiner", "email": "bob@example.com", "phone": "555-0200"},
        test="""
pm.test("201 Created", () => pm.response.to.have.status(201));
pm.environment.set("bob_id", pm.response.json().id);
"""),
    req("Onboard: Bob effective 2026-08-21 (11 of 31 days)", "POST",
        f"{BASE}/employees/{{{{bob_id}}}}/employment-records",
        body=onboard_body("FULL_TIME_SALARIED", "ANNUAL_SALARY", 12000000, "USD",
                           "us_jurisdiction_id", "2026-08-21"),
        test="""pm.test("201 Created", () => pm.response.to.have.status(201));"""),
    req("Run Payroll: Period 2 (2026-08)", "POST", f"{BASE}/payroll-runs",
        body={"period": "2026-08"},
        test="""
pm.test("201 Created", () => pm.response.to.have.status(201));
const run = pm.response.json();
pm.environment.set("run2_id", run.id);
pm.test("status is COMPLETED", () => pm.expect(run.status).to.eql("COMPLETED"));
"""),
    req("Get Payslip: Bob (period 2) - mid-month join proration", "GET",
        f"{BASE}/employees/{{{{bob_id}}}}/payslips/2026-08",
        test=payslip_test("2026-08-01", "2026-09-01", "2026-08-21", "2026-09-01",
                           "ANNUAL_SALARY", 12000000, "USD",
                           2000, 1200, 5000, "USD",
                           1000000, "USD")),
    req("Get Payslip: Alice (period 2) - raised salary + arrears payout", "GET",
        f"{BASE}/employees/{{{{alice_id}}}}/payslips/2026-08",
        test=MONEY_MATH_HELPERS + """

pm.test("200 OK", () => pm.response.to.have.status(200));
const p = pm.response.json();

// Full August month at the NEW (raised) annual salary of 13,200,000.
const periodDays = daysBetween("2026-08-01", "2026-09-01");
const grossBase = mulFraction(13200000, periodDays, 12 * periodDays); // full month => amount/12
const gross = convertUsing(grossBase, 1000000);
const tax = applyBps(gross, 2000);
const pf = applyBps(gross, 1200);
const insurance = 5000;

// Arrears formula (AnnualSalary basis divides the delta by 12 first, same
// convention as FullTimeSalariedStrategy): delta over the remaining days of
// the ALREADY-COMPLETED July period the revision fell inside.
const delta = 13200000 - 12000000;
const julyDays = daysBetween("2026-07-01", "2026-08-01");
const remainingJulyDays = daysBetween("2026-07-16", "2026-08-01");
const arrears = mulFraction(delta, remainingJulyDays, 12 * julyDays);

const expectedNet = gross - tax - pf - insurance + 0 + arrears;

const seg = p.segments[0];
pm.test("gross reflects the raised salary", () => pm.expect(seg.gross.amountMinor).to.eql(gross));
pm.test("arrears line item pays out the pending adjustment",
    () => pm.expect(seg.lineItems[4].amount.amountMinor).to.eql(arrears));
pm.test("arrears amount is non-zero", () => pm.expect(arrears).to.be.above(0));
pm.test("net matches computed expectation (raise + arrears)", () => pm.expect(p.net.amountMinor).to.eql(expectedNet));
"""),
]

# ---- 07: Access control --------------------------------------------------

access_items = [
    req("No token -> 401", "GET", f"{BASE}/jurisdictions/{{{{us_jurisdiction_id}}}}",
        prerequest=no_auth_prerequest(),
        test="""pm.test("401 Unauthorized", () => pm.response.to.have.status(401));"""),
    req("Employee self-access to own payslip -> 200", "GET",
        f"{BASE}/employees/{{{{alice_id}}}}/payslips/2026-07",
        prerequest=employee_prerequest("alice_id"),
        test="""pm.test("200 OK (self access allowed)", () => pm.response.to.have.status(200));"""),
    req("Employee cross-access to another's payslip -> 403", "GET",
        f"{BASE}/employees/{{{{alice_id}}}}/payslips/2026-07",
        prerequest=employee_prerequest("dinesh_id"),
        test="""pm.test("403 Forbidden (cross-employee access denied)", () => pm.response.to.have.status(403));"""),
    req("Non-admin employee attempting an admin action -> 403", "POST", f"{BASE}/jurisdictions",
        body={"name": "Nope", "currency": "USD", "taxBps": 0, "pfBps": 0,
              "insurancePremium": {"amountMinor": 0, "currency": "USD"}},
        prerequest=employee_prerequest("alice_id"),
        test="""pm.test("403 Forbidden (EMPLOYEE role cannot create a jurisdiction)", () => pm.response.to.have.status(403));"""),
]

# ---- 08: Idempotency checks ----------------------------------------------

idempotency_items = [
    req("Run Payroll: Period 1 again -> returns the SAME run, not a duplicate", "POST",
        f"{BASE}/payroll-runs",
        body={"period": "2026-07"},
        test="""
pm.test("201 (route always creates-or-returns)", () => pm.response.to.have.status(201));
const run = pm.response.json();
pm.test("same run id as before", () => pm.expect(run.id).to.eql(pm.environment.get("run1_id")));
"""),
    req("Retry Payroll Run 1 again -> fully-Success run is untouched", "POST",
        f"{BASE}/payroll-runs/{{{{run1_id}}}}/retry",
        test="""
pm.test("200 OK", () => pm.response.to.have.status(200));
const run = pm.response.json();
pm.test("still COMPLETED", () => pm.expect(run.status).to.eql("COMPLETED"));
const erik = run.entries.find(e => e.employeeId === pm.environment.get("erik_id"));
pm.test("Erik's attemptCount unchanged at 2 (no entries left to reprocess)",
    () => pm.expect(erik.attemptCount).to.eql(2));
"""),
]

collection = {
    "info": {
        "_postman_id": str(uuid.uuid4()),
        "name": "Payroll System - Full Simulation",
        "description": (
            "End-to-end simulation of the Payroll System: multi-jurisdiction/"
            "multi-currency payroll, all three SalaryStrategy types, "
            "mid-month join proration, per-employee failure isolation, "
            "idempotent retry, retroactive compensation revision (arrears), "
            "and RBAC (self/role/401/403). Every payslip assertion "
            "recomputes the expected figures in JS from the same formulas "
            "as internal/domain/money.go, rather than hardcoding numbers.\n\n"
            "Run top-to-bottom (folders are ordered and causally dependent) "
            "against a FRESH database: `rm -f payroll.db && go run ./cmd/payroll`.\n\n"
            "CLI: `newman run postman/payroll-collection.json -e postman/payroll-environment.json`"
        ),
        "schema": "https://schema.getpostman.com/json/collection/v2.1.0/collection.json",
    },
    "event": [
        {"listen": "prerequest", "script": {"type": "text/javascript", "exec": lines(COLLECTION_PREREQUEST)}}
    ],
    "variable": [
        {"key": "base_url", "value": "http://localhost:8099"},
    ],
    "item": [
        folder("00 - Setup: Jurisdictions & Exchange Rates", setup_items),
        folder("01 - Onboard Employees (all 3 SalaryStrategy types)", onboard_items),
        folder("02 - Reimbursements", reimbursement_items),
        folder("03 - Payroll Run 1: golden path + failure isolation", run1_items,
               description="Erik has no USD->EUR rate yet, so his entry FAILS "
                            "while everyone else SUCCEEDS in the same run - "
                            "proves one employee's failure doesn't abort the batch."),
        folder("04 - Fix & Retry: idempotent retry of a Failed entry", fix_retry_items),
        folder("05 - Retroactive Compensation Revision (Arrears)", revision_items),
        folder("06 - Period 2: mid-month proration + arrears payout", period2_items),
        folder("07 - Access Control (401 / 403 / self-access)", access_items),
        folder("08 - Idempotency: re-running an already-Completed run", idempotency_items),
    ],
}

environment = {
    "id": str(uuid.uuid4()),
    "name": "Payroll System - Local",
    "values": [
        {"key": "base_url", "value": "http://localhost:8099", "type": "default", "enabled": True},
        {"key": "jwt_secret", "value": "dev-secret-change-me", "type": "secret", "enabled": True},
        {"key": "hr_actor_id", "value": "hr-1", "type": "default", "enabled": True},
    ],
    "_postman_variable_scope": "environment",
}

with open(os.path.join(HERE, "payroll-collection.json"), "w") as f:
    json.dump(collection, f, indent=2)

with open(os.path.join(HERE, "payroll-environment.json"), "w") as f:
    json.dump(environment, f, indent=2)

print("wrote payroll-collection.json and payroll-environment.json")
