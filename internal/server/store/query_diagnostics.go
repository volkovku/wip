package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

type queryObserverKey struct{}

// WithQueryObserver enables in-process timing for a single request. Only fixed
// operation names and error classes reach the observer, never driver messages.
func WithQueryObserver(ctx context.Context, report func(string, string, time.Time, time.Duration)) context.Context {
	return context.WithValue(ctx, queryObserverKey{}, report)
}

func observeQuery(ctx context.Context, operation string, err *error) func() {
	report, _ := ctx.Value(queryObserverKey{}).(func(string, string, time.Time, time.Duration))
	if report == nil {
		return func() {}
	}
	start := time.Now()
	return func() { report(operation, queryErrorClass(*err), start, time.Since(start)) }
}

func beginQueryTransaction(ctx context.Context, db *sql.DB, options *sql.TxOptions) (tx *sql.Tx, err error) {
	defer observeQuery(ctx, "begin", &err)()
	return db.BeginTx(ctx, options)
}

func queryErrorClass(err error) string {
	var driverErr *sqlite.Error
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.As(err, &driverErr):
		// Extended result codes retain the primary class in the low byte.
		switch driverErr.Code() & 0xff {
		case sqlite3.SQLITE_BUSY:
			return "sqlite-busy"
		case sqlite3.SQLITE_LOCKED:
			return "sqlite-locked"
		case sqlite3.SQLITE_CONSTRAINT:
			return "sqlite-constraint"
		case sqlite3.SQLITE_ERROR:
			return "sqlite-error"
		}
		return "sqlite-other"
	default:
		return "other"
	}
}
