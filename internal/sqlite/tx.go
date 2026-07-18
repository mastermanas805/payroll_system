package sqlite

import (
	"context"
	"database/sql"
)

// Querier is the common subset of *sql.DB and *sql.Tx that repositories code
// against, so a repository method works identically whether it's run
// standalone or inside a TxManager.WithinTx callback.
type Querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// TxManager is the Unit-of-Work boundary: fn runs inside a single
// transaction, committed if fn returns nil and rolled back otherwise. This is
// what lets a PayrollEntry write and its Payslip write commit atomically —
// the two never land separately.
type TxManager interface {
	WithinTx(ctx context.Context, fn func(q Querier) error) error
}

// txManager is the real modernc.org/sqlite-backed implementation, owned by
// track 3c.
type txManager struct {
	db *sql.DB
}

// NewTxManager constructs the real TxManager over db.
func NewTxManager(db *sql.DB) TxManager {
	return &txManager{db: db}
}

func (m *txManager) WithinTx(ctx context.Context, fn func(q Querier) error) error {
	// TODO(3c): begin a *sql.Tx, run fn, commit on nil / rollback on error.
	panic("txManager.WithinTx not yet implemented — owned by track 3c")
}
