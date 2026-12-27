package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/plan"
)

func CompleteTask(db *sql.DB, now func() time.Time) rpc.TaskWriter {
	return func(ctx context.Context, params rpc.TaskChange, started time.Time, id json.RawMessage) (json.RawMessage, error) {
		return transition(ctx, db, now, started, id, params.SessionID, "task-done", "task-completed", func(tx *sql.Tx, scope *transitionScope, at int64) (any, error) {
			w, state, err := currentTask(ctx, tx, params.TaskStartParams)
			if err != nil {
				return nil, err
			}
			if err := w.checkEligibility(state); err != nil {
				return nil, err
			}
			if err := w.view.requireEvidence(ctx, tx, params.TaskID); err != nil {
				return nil, err
			}
			scope.invocation = params.InvocationID
			scope.TaskID = &params.TaskID
			scope.actor = &params.Actor
			scope.revision = &w.view.Revision
			if state.stepID.Valid {
				scope.StepID = state.stepID.Int64
				err = tx.QueryRowContext(ctx, `UPDATE steps SET finished_at=?,outcome='succeeded',finish_observed=0
 WHERE session_id=? AND step_id=? AND finished_at IS NULL RETURNING step_id`, at, params.SessionID, scope.StepID).Scan(&scope.StepID)
				if err != nil {
					return nil, err
				}
			}
			var closed int64
			err = tx.QueryRowContext(ctx, `UPDATE tasks SET state='closed' WHERE session_id=? AND task_id=? AND state='open' RETURNING task_id`, params.SessionID, params.TaskID).Scan(&closed)
			if errors.Is(err, sql.ErrNoRows) {
				return nil, rpc.ErrScopeClosed
			}
			if err != nil {
				return nil, err
			}
			return &rpc.TaskUpdate{StartResult: w.view.StartResult, TaskID: params.TaskID, Revision: w.view.Revision}, nil
		})
	}
}

func (view planView) requireEvidence(ctx context.Context, tx *sql.Tx, id int64) error {
	task, err := view.taskDefinition(ctx, tx, id)
	if err != nil {
		return err
	}
	reports, err := latestChecks(ctx, tx, view.SessionID, view.Revision, &id)
	if err != nil {
		return err
	}
	criteria := map[string]string{}
	var verified bool
	if err := tx.QueryRowContext(ctx, "SELECT "+hasVerifiedCheckpoint, view.SessionID, view.Revision).Scan(&verified); err != nil {
		return err
	}
	for _, report := range reports {
		if report.CriterionID != 0 {
			criteria[fmt.Sprintf("Criterion %d", report.CriterionID)] = report.Outcome
		}
	}
	for _, section := range task.Sections {
		if section.Title == "Checks" {
			position, name, state := plan.FirstPendingCheck(section.Body, reports)
			if state != "" {
				item := fmt.Sprintf("check #%d %q", position, excerpt(name, 256))
				return view.pendingEvidence(id, item, state, verified)
			}
		} else if number, ok := strings.CutPrefix(section.Title, "Criterion "); ok {
			state := criteria[section.Title]
			if state == "" {
				state = "missing"
			}
			if state != "passed" {
				return view.pendingEvidence(id, "criterion_id "+number, state, verified)
			}
		}
	}
	return nil
}

func (view planView) pendingEvidence(id int64, item, state string, verified bool) error {
	hint := ""
	if verified {
		hint = " with source_revision and source_digest from the verified checkpoint"
	}
	return fmt.Errorf("%w. Task #%d revision %d %s is %s. Supply a passing report%s with wip task-check %d --session-id %s <report>", rpc.ErrTaskEvidencePending, id, view.Revision, item, state, hint, id, view.SessionID)
}
