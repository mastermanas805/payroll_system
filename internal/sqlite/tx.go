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

// WithinTx begins a *sql.Tx, runs fn against it, and commits if fn returns
// nil or rolls back otherwise. *sql.Tx already satisfies Querier's method
// set (ExecContext/QueryContext/QueryRowContext), so it's passed straight
// through with no adapter.
//
// This is a short-lived, per-call transaction — never a long-lived one held
// across an entire RunPayroll batch. Each SaveEntry call gets its own
// WithinTx, so each employee's write is an independently durable commit
// point: a crash mid-run leaves already-processed entries durably
// persisted, not rolled back together with the rest of the batch (see
// readme.md's Durability NFR).
func (m *txManager) WithinTx(ctx context.Context, fn func(q Querier) error) error {
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}
