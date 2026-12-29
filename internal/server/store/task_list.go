package store

import (
	"context"
	"database/sql"

	"github.com/volkovku/wip/internal/rpc"
)

func TaskList(db *sql.DB) func(context.Context, string) (rpc.TaskList, error) {
	return func(ctx context.Context, id string) (rpc.TaskList, error) {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return rpc.TaskList{}, err
		}
		defer tx.Rollback()
		w, err := readWorkflow(ctx, tx, id, 0)
		if err != nil {
			return rpc.TaskList{}, err
		}
		if w.identity.Revision == nil {
			return rpc.TaskList{}, rpc.ErrPlanNotFound
		}
		if _, err := w.present(ctx, tx); err != nil {
			return rpc.TaskList{}, err
		}
		if err := w.attachWork(ctx, tx); err != nil {
			return rpc.TaskList{}, err
		}
		result := rpc.TaskList{QueryIdentity: w.identity, Tasks: make([]rpc.TaskSummary, 0, len(w.tasks))}
		for _, task := range w.tasks {
			result.Tasks = append(result.Tasks, task.TaskSummary)
		}
		return result, nil
	}
}
