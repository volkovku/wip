package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"reflect"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

// Usage writes share the dispatcher's journal but have no workflow transition.
func AddUsage(db *sql.DB, now func() time.Time) rpc.UsageWriter {
	return func(ctx context.Context, params rpc.UsageParams, started time.Time, id json.RawMessage) (json.RawMessage, error) {
		raw, err := json.Marshal(params.Report)
		if err != nil {
			return nil, err
		}
		report, err := rpc.ParseUsage(raw)
		if err != nil {
			return nil, err
		}
		tx, err := beginQueryTransaction(ctx, db, nil)
		if err != nil {
			return nil, err
		}
		defer tx.Rollback()
		session := params.SessionID
		receipt := rpc.UsageReceipt{StartResult: rpc.StartResult{SessionID: session}, Revision: report.Revision}
		err = tx.QueryRowContext(ctx, "SELECT project_id FROM sessions WHERE session_id=?", session).Scan(&receipt.ProjectID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, rpc.ErrSessionNotFound
		}
		if err != nil {
			return nil, err
		}
		receipt.Replayed, err = usageReplay(ctx, tx, session, &report)
		if err != nil {
			return nil, err
		}
		if !receipt.Replayed {
			if err := usageStep(ctx, tx, session, &report); err != nil {
				return nil, err
			}
			if err := insertUsage(ctx, tx, session, report); err != nil {
				return nil, err
			}
		}
		result, err := json.Marshal(receipt)
		if err != nil || !rpc.ResultFits(id, result) {
			return nil, err
		}
		invocation := rpc.InvocationID(ctx)
		if invocation == 0 {
			err = tx.QueryRowContext(ctx, `INSERT INTO command_invocations(session_id,actor_id,command,started_at,origin,outcome,after_finish)
 SELECT session_id,?,'usage-add',?,'server','running',finished_at IS NOT NULL FROM sessions WHERE session_id=? RETURNING invocation_id`, report.Actor, started.UnixMicro(), session).Scan(&invocation)
			if err != nil {
				return nil, err
			}
		}
		if err := completeInvocation(ctx, tx, session, invocation, report.TaskID, report.StepID, started, now(), len(result)); err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return result, nil
	}
}

func usageStep(ctx context.Context, tx *sql.Tx, session string, report *rpc.UsageReport) error {
	if report.StepID == nil {
		return nil
	}
	var task, revision *int64
	err := tx.QueryRowContext(ctx, `SELECT task_id,(SELECT revision FROM events WHERE session_id=s.session_id AND step_id=s.step_id AND revision IS NOT NULL ORDER BY event_id LIMIT 1)
 FROM steps s WHERE session_id=? AND step_id=?`, session, report.StepID).Scan(&task, &revision)
	if errors.Is(err, sql.ErrNoRows) {
		return rpc.ErrStepNotFound
	}
	if err != nil {
		return err
	}
	if report.TaskID != nil && (task == nil || *report.TaskID != *task) {
		return rpc.ErrProtocol
	}
	if revision != nil && *revision != report.Revision {
		return rpc.ErrStaleRevision
	}
	report.TaskID = task
	return nil
}

func usageReplay(ctx context.Context, tx *sql.Tx, session string, report *rpc.UsageReport) (bool, error) {
	existing := rpc.UsageReport{WorkerID: report.WorkerID, SampleID: report.SampleID}
	var observed int64
	err := tx.QueryRowContext(ctx, `SELECT revision,actor,observed_at,task_id,step_id,stage,input_tokens,cached_input_tokens,output_tokens,coalesce(reason,'')
 FROM usage_samples WHERE session_id=? AND worker_id=? AND sample_id=?`, session, report.WorkerID, report.SampleID).Scan(&existing.Revision, &existing.Actor, &observed, &existing.TaskID, &existing.StepID, &existing.Stage, &existing.Input, &existing.Cached, &existing.Output, &existing.Reason)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	existing.ObservedAt = time.UnixMicro(observed).UTC().Format(time.RFC3339Nano)
	// An omitted task was inferred from this same step when the sample was saved.
	if report.TaskID == nil && report.StepID != nil && existing.StepID != nil && *report.StepID == *existing.StepID {
		report.TaskID = existing.TaskID
	}
	if !reflect.DeepEqual(existing, *report) {
		return false, rpc.ErrUsageConflict
	}
	return true, nil
}

func insertUsage(ctx context.Context, tx *sql.Tx, session string, report rpc.UsageReport) error {
	view, _, err := loadWorkflowPlan(ctx, tx, session)
	if err != nil {
		return err
	}
	if view.finished {
		return rpc.ErrScopeClosed
	}
	if report.Revision != view.Revision {
		return rpc.ErrStaleRevision
	}
	if report.TaskID != nil {
		var valid bool
		err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tasks t WHERE session_id=?1 AND task_id=?2
 AND (NOT EXISTS(SELECT 1 FROM retired_tasks WHERE session_id=t.session_id AND task_id=t.task_id)
 OR EXISTS(SELECT 1 FROM events WHERE session_id=t.session_id AND task_id=t.task_id AND revision=?3 AND kind IN ('review-task-added','delivery-task-added','testing-task-added'))))`, session, report.TaskID, report.Revision).Scan(&valid)
		if err != nil {
			return err
		}
		if !valid {
			return rpc.ErrTaskNotFound
		}
	}
	var ordinal int64
	if err := tx.QueryRowContext(ctx, "SELECT coalesce(max(ordinal),0)+1 FROM usage_samples WHERE session_id=?", session).Scan(&ordinal); err != nil {
		return err
	}
	if ordinal > 1_000_000 {
		return rpc.ErrUsageLimit
	}
	observed, err := time.Parse(time.RFC3339Nano, report.ObservedAt)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO usage_samples(session_id,ordinal,revision,actor,worker_id,sample_id,observed_at,task_id,step_id,stage,input_tokens,cached_input_tokens,output_tokens,reason)
 VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,nullif(?,''))`, session, ordinal, report.Revision, report.Actor, report.WorkerID, report.SampleID, observed.UnixMicro(), report.TaskID, report.StepID, report.Stage, report.Input, report.Cached, report.Output, report.Reason)
	return err
}
