package store

import (
	"context"
	"database/sql"

	"github.com/volkovku/wip/internal/rpc"
)

// WaitPlan subscribes before the first read so even a concurrent decision is
// observed. Changes can coalesce. Each wakeup reads a fresh SQLite snapshot.
func WaitPlan(db *sql.DB, subscribe func(string) (<-chan struct{}, func()), stopping <-chan struct{}) rpc.PlanWaiter {
	return func(ctx context.Context, selector rpc.PlanSelector) (rpc.PlanWaitResult, error) {
		changed, unsubscribe := subscribe(selector.SessionID)
		defer unsubscribe()
		for {
			result, err := readDecision(ctx, db, selector)
			if err != nil || result.Decision != "pending" {
				return result, err
			}
			select {
			case <-ctx.Done():
				return rpc.PlanWaitResult{}, ctx.Err()
			case <-stopping:
				return rpc.PlanWaitResult{}, context.Canceled
			case <-changed:
			}
		}
	}
}

func readDecision(ctx context.Context, db *sql.DB, selector rpc.PlanSelector) (rpc.PlanWaitResult, error) {
	var result rpc.PlanWaitResult
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	selected, err := loadPlan(ctx, tx, selector)
	if err != nil {
		return result, err
	}
	result = rpc.PlanWaitResult{SessionID: selected.SessionID, Revision: selected.Revision, Decision: selected.Approval, Reason: selected.reason}
	if selector.Answers && len(selected.answers) > 0 {
		result.Decision = "answered"
		result.Reason = ""
		result.Answers = selected.answers
		return result, nil
	}
	if selected.Approval == "discarded" || selected.Approval == "rejected" {
		return result, nil
	}
	latest, err := loadPlan(ctx, tx, rpc.PlanSelector{SessionID: selector.SessionID})
	if err != nil {
		return result, err
	}
	if selector.Answers && !selected.questions {
		return rpc.PlanWaitResult{}, rpc.ErrQuestions
	}
	if selected.Revision != latest.Revision && selected.Revision != latest.ActiveRevision {
		result.Decision = "superseded"
	} else if len(selected.answers) > 0 {
		result.Decision = "answered"
	}
	return result, nil
}
