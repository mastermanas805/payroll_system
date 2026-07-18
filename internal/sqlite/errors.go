package sqlite

import (
	"database/sql"
	"errors"
	"strings"

	sqlitedriver "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"payroll_system/internal/domain"
)

// mapSQLiteError maps a raw error returned by modernc.org/sqlite (e.g. a
// UNIQUE constraint violation) onto the domain sentinel errors in
// internal/domain/errors.go. Owned by track 3c; every other repository in
// this package calls it so callers only ever see domain errors.
func mapSQLiteError(err error) error {
	if err == nil {
		return nil
	}

	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrNotFound
	}

	var sqliteErr *sqlitedriver.Error
	if errors.As(err, &sqliteErr) {
		code := sqliteErr.Code()
		// modernc.org/sqlite's Error.Code() returns the *extended* SQLite
		// result code (e.g. SQLITE_CONSTRAINT_PRIMARYKEY = 1555,
		// SQLITE_CONSTRAINT_UNIQUE = 2067) when it's available, so check
		// those first. As a defense-in-depth fallback matching the
		// driver's own documented behavior (see modernc.org/sqlite's
		// conn.go: "the match check tries the full extended code first
		// and falls back to the primary code (rc & 0xff)"), also treat
		// any masked-to-primary SQLITE_CONSTRAINT code as a constraint
		// violation.
		if code == sqlite3.SQLITE_CONSTRAINT_UNIQUE || code == sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY {
			return domain.ErrAlreadyExists
		}
		// A FOREIGN KEY violation means the caller referenced an ID that
		// doesn't exist (e.g. onboarding an employee against a
		// jurisdictionID that was never created) — that's a "not found"
		// on the referenced row, not a duplicate. Checked before the
		// generic masked fallback below, since both share the primary
		// SQLITE_CONSTRAINT code and would otherwise be indistinguishable.
		if code == sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY {
			return domain.ErrNotFound
		}
		if code&0xff == sqlite3.SQLITE_CONSTRAINT {
			return domain.ErrAlreadyExists
		}
	}

	// Pragmatic fallback: if for any reason the error isn't a *sqlite.Error
	// (e.g. it's been wrapped by something upstream and errors.As can't
	// unwrap it), still recognize the well-known SQLite error text so a
	// duplicate-key insert doesn't leak a raw driver error to callers.
	msg := err.Error()
	if strings.Contains(msg, "FOREIGN KEY constraint failed") {
		return domain.ErrNotFound
	}
	if strings.Contains(msg, "UNIQUE constraint failed") || strings.Contains(msg, "PRIMARY KEY constraint failed") {
		return domain.ErrAlreadyExists
	}

	return err
}
