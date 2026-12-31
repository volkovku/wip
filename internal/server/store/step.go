package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

// An immediate transaction serializes the scope check, change and history with competing writers.
func transition(ctx context.Context, db *sql.DB, now func() time.Time, started time.Time, id json.RawMessage, session, command, kind string, change func(*sql.Tx, *transitionScope, int64) (any, error)) (response json.RawMessage, err error) {
	defer observeQuery(ctx, "transition", &err)()
	tx, err := beginQueryTransaction(ctx, db, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	step, activity, err := openTransitionScope(ctx, tx, session)
	if err != nil {
		return nil, err
	}
	at := now().UnixMicro()
	if command == "session-finish" {
		at = max(activity, at)
	}
	payload, err := change(tx, &step, at)
	if err != nil {
		return nil, err
	}
	invocation := step.invocation
	if invocation == 0 {
		invocation = rpc.InvocationID(ctx)
	}
	if invocation == 0 {
		err = tx.QueryRowContext(ctx, `INSERT INTO command_invocations(session_id,task_id,step_id,actor_id,command,started_at,origin,outcome)
 VALUES (?,?,?,?,?,?,'server','running') RETURNING invocation_id`, session, step.TaskID, step.stepID(), step.actor, command, started.UnixMicro()).Scan(&invocation)
		if err != nil {
			return nil, err
		}
	}
	if command == "task-start" {
		_, err = tx.ExecContext(ctx, `INSERT INTO events(session_id,task_id,actor_id,invocation_id,recorded_at,kind,revision)
 VALUES (?,?,?,?,?,'task-started',?)`, session, step.TaskID, step.actor, invocation, at, step.revision)
		if err != nil {
			return nil, err
		}
	}
	eventStep := step.stepID()
	if step.finishedReview != nil {
		review := step.finishedReview
		_, err = tx.ExecContext(ctx, `INSERT INTO events(session_id,task_id,step_id,actor_id,invocation_id,recorded_at,kind,revision)
 VALUES (?,?,?,?,?,?,'step-finished',?)`, session, review.TaskID, review.ReviewAttempt.StepID, review.ReviewAttempt.Actor, invocation, at, step.revision)
		if err != nil {
			return nil, err
		}
	}
	if command == "task-done" && step.StepID != 0 {
		_, err = tx.ExecContext(ctx, `INSERT INTO events(session_id,task_id,step_id,actor_id,invocation_id,recorded_at,kind,revision)
 VALUES (?,?,?,?,?,?,'step-finished',?)`, session, step.TaskID, step.StepID, step.actor, invocation, at, step.revision)
		if err != nil {
			return nil, err
		}
		eventStep = nil
	}
	for _, task := range step.reopened {
		_, err = tx.ExecContext(ctx, `INSERT INTO events(session_id,task_id,actor_id,invocation_id,recorded_at,kind,revision,reason) VALUES (?, ?, 'system', ?, ?, 'task-reopened', ?, 'Task obligations changed')`, session, task, invocation, at, step.revision)
		if err != nil {
			return nil, err
		}
	}
	var event int64
	err = tx.QueryRowContext(ctx, `INSERT INTO events(session_id,task_id,step_id,actor_id,invocation_id,recorded_at,kind,revision,reason,handoff_id,text) VALUES (?,?,?,?,?,?,?,?,?,?,?) RETURNING event_id`, session, step.TaskID, eventStep, step.actor, invocation, at, kind, step.revision, step.reason, step.handoffID, step.text).Scan(&event)
	if err != nil {
		return nil, err
	}
	if note, ok := payload.(*rpc.NoteResult); ok {
		note.EventID = event
	}
	if update, ok := payload.(*rpc.TaskUpdate); ok {
		update.Version = event
	}
	if update, ok := payload.(*rpc.SessionUpdate); ok {
		update.EventID = event
	}
	if checkpoint, ok := payload.(*rpc.CheckpointResult); ok {
		if err := saveCheckpoint(ctx, tx, checkpoint, event); err != nil {
			return nil, err
		}
	}
	if activity, ok := payload.(*rpc.ReviewActivityResult); ok {
		if err := saveActivity(ctx, tx, activity, step.activity, event); err != nil {
			return nil, err
		}
		if step.TaskID != nil {
			if err := checkTaskSize(ctx, tx, session, *step.TaskID, nil); err != nil {
				return nil, err
			}
		}
	}
	if kind == "review-task-added" || kind == "step-started" && step.activity != nil {
		record := &rpc.ReviewActivityResult{StartResult: rpc.StartResult{SessionID: session, ProjectID: step.ProjectID}, TaskID: step.TaskID, Revision: *step.revision}
		if err := saveActivity(ctx, tx, record, step.activity, event); err != nil {
			return nil, err
		}
	}
	if review, ok := payload.(*rpc.ReviewResult); ok {
		if err := saveReview(ctx, tx, review, step.review, event); err != nil {
			return nil, err
		}
	}
	if check, ok := payload.(*rpc.CheckResult); ok {
		if err := saveCheck(ctx, tx, check, step.check, event); err != nil {
			return nil, err
		}
	}
	if err := interruptStaleReview(ctx, tx, &step, at, invocation, kind); err != nil {
		return nil, err
	}
	if len(step.editedTasks) > 1 {
		if err := checkPlanTaskSizes(ctx, tx, session, step.revision); err != nil {
			return nil, err
		}
	} else if len(step.editedTasks) == 1 {
		if err := checkTaskSize(ctx, tx, session, step.editedTasks[0], step.revision); err != nil {
			return nil, err
		}
	}
	if command == "task-start" || command == "task-block" || command == "task-handoff" || command == "task-check" {
		if err := checkTaskSize(ctx, tx, session, *step.TaskID, nil); err != nil {
			return nil, err
		}
	}
	result, err := json.Marshal(payload)
	if err != nil || !rpc.ResultFits(id, result) {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE sessions SET last_activity_at=max(last_activity_at,?) WHERE session_id=?", at, session); err != nil {
		return nil, err
	}
	end := now()
	var updated int64
	err = tx.QueryRowContext(ctx, `UPDATE command_invocations SET task_id=?,step_id=?,finished_at=?,duration_ms=?,outcome='succeeded',response_bytes=? WHERE session_id=? AND invocation_id=? AND outcome='running' RETURNING invocation_id`, step.TaskID, step.stepID(), max(end.UnixMicro(), started.UnixMicro()), max(0, end.Sub(started).Milliseconds()), len(result), session, invocation).Scan(&updated)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

func openTransitionScope(ctx context.Context, tx *sql.Tx, session string) (transitionScope, int64, error) {
	scope := transitionScope{StepIdentity: rpc.StepIdentity{SessionID: session}}
	var finished sql.NullInt64
	var activity int64
	err := tx.QueryRowContext(ctx, "SELECT project_id,finished_at,last_activity_at FROM sessions WHERE session_id=?", session).Scan(&scope.ProjectID, &finished, &activity)
	if errors.Is(err, sql.ErrNoRows) {
		return scope, 0, rpc.ErrSessionNotFound
	}
	if err != nil {
		return scope, 0, err
	}
	if finished.Valid {
		return scope, 0, rpc.ErrScopeClosed
	}
	return scope, activity, nil
}

type transitionScope struct {
	finishedReview *taskState
	reopened       []int64
	activity       json.RawMessage
	editedTasks    []int64
	text           *string
	invocation     int64
	rpc.StepIdentity
	reason    *string
	actor     *string
	revision  *int64
	handoffID *int64
	check     *rpc.CheckReport
	review    *rpc.ReviewReport
}

func (s transitionScope) stepID() any {
	if s.StepID == 0 {
		return nil
	}
	return s.StepID
}
