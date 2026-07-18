package sqlite

// mapSQLiteError maps a raw error returned by modernc.org/sqlite (e.g. a
// UNIQUE constraint violation) onto the domain sentinel errors in
// internal/domain/errors.go. Owned by track 3c; every other repository in
// this package calls it so callers only ever see domain errors.
func mapSQLiteError(err error) error {
	// TODO(3c): inspect the sqlite.Error code and map e.g. SQLITE_CONSTRAINT_UNIQUE
	// -> domain.ErrAlreadyExists, sql.ErrNoRows -> domain.ErrNotFound.
	return err
}
