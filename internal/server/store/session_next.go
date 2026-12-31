package store

import (
	"context"
	"database/sql"

	"github.com/volkovku/wip/internal/rpc"
)

func SessionNext(db *sql.DB) func(context.Context, string) (rpc.SessionNext, error) {
	return func(ctx context.Context, id string) (result rpc.SessionNext, err error) {
		defer observeQuery(ctx, "read", &err)()
		tx, err := beginQueryTransaction(ctx, db, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return rpc.SessionNext{}, err
		}
		defer tx.Rollback()
		w, err := readWorkflow(ctx, tx, id, 0)
		if err != nil {
			return rpc.SessionNext{}, err
		}
		return w.present(ctx, tx)
	}
}
