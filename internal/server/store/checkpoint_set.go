package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func SetCheckpoint(db *sql.DB, now func() time.Time) rpc.CheckpointWriter {
	return func(ctx context.Context, params rpc.CheckpointParams, started time.Time, id json.RawMessage) (json.RawMessage, error) {
		return transition(ctx, db, now, started, id, params.SessionID, "checkpoint-set", "checkpoint-set", func(tx *sql.Tx, scope *transitionScope, at int64) (any, error) {
			report := params.Report
			view, _, err := loadWorkflowPlan(ctx, tx, params.SessionID)
			if err != nil {
				return nil, err
			}
			if view.Revision != report.Revision {
				return nil, rpc.ErrStaleRevision
			}
			previous, err := latestCheckpoint(ctx, tx, params.SessionID)
			if err != nil {
				return nil, err
			}
			if previous.EventID != report.IfEventID {
				return nil, rpc.ErrStaleCheckpoint
			}
			if previous.Report != nil && previous.Report.BaseCommit != report.BaseCommit {
				return nil, rpc.ErrSourceConflict
			}
			source, err := CurrentSource(ctx, tx, params.SessionID, report.Revision)
			if err != nil {
				return nil, err
			}
			return prepareCheckpoint(ctx, tx, scope, view, report, source)
		})
	}
}

func prepareCheckpoint(ctx context.Context, tx *sql.Tx, scope *transitionScope, view planView, report *rpc.CheckpointReport, source *rpc.Source) (*rpc.CheckpointResult, error) {
	if source != nil && source.Revision != report.BaseCommit {
		return nil, rpc.ErrSourceConflict
	}
	if report.TaskID != 0 {
		if _, err := view.taskDefinition(ctx, tx, report.TaskID); err != nil {
			if err == sql.ErrNoRows {
				return nil, rpc.ErrTaskNotFound
			}
			return nil, err
		}
		scope.TaskID = &report.TaskID
	}
	scope.actor = &report.Reporter
	scope.revision = &report.Revision
	return &rpc.CheckpointResult{StartResult: view.StartResult, Report: report}, nil
}

func saveCheckpoint(ctx context.Context, tx *sql.Tx, result *rpc.CheckpointResult, event int64) error {
	data, err := json.Marshal(result.Report)
	if err != nil {
		return err
	}
	result.EventID = event
	_, err = tx.ExecContext(ctx, "INSERT INTO checkpoints(event_id,session_id,revision,report) VALUES(?,?,?,?)", event, result.SessionID, result.Report.Revision, string(data))
	if err != nil || result.Report.VerifiedDigest == "" {
		return err
	}
	// A new digest can expose reports that were hidden when submitted.
	// Check the resulting task details before committing the checkpoint.
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT c.task_id FROM check_reports c
JOIN tasks t USING(session_id,task_id)
WHERE c.session_id=?1 AND c.revision=?2 AND t.state='open' AND json_extract(c.report,'$.source_digest')=?3
AND ?3 IS NOT (SELECT json_extract(report,'$.verified_digest') FROM checkpoints
 WHERE session_id=?1 AND revision=?2 AND event_id<?4 AND trim(json_extract(report,'$.verified_digest'))<>''
 ORDER BY event_id DESC LIMIT 1)`, result.SessionID, result.Report.Revision, result.Report.VerifiedDigest, event)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var task int64
		if err := rows.Scan(&task); err != nil {
			return err
		}
		if err := checkTaskSize(ctx, tx, result.SessionID, task, nil); err != nil {
			return err
		}
	}
	return rows.Err()
}
