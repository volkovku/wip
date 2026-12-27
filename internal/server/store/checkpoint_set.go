package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/volkovku/wip/internal/rpc"
	"time"
)

func SetCheckpoint(db *sql.DB, now func() time.Time) rpc.CheckpointWriter {
	return func(ctx context.Context, params rpc.CheckpointParams, started time.Time, id json.RawMessage) (json.RawMessage, error) {
		return transition(ctx, db, now, started, id, params.SessionID, "checkpoint-set", "checkpoint-set", func(tx *sql.Tx, scope *transitionScope, at int64) (any, error) {
			report := params.Report
			view, err := loadPlan(ctx, tx, rpc.PlanSelector{SessionID: params.SessionID})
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
		})
	}
}

func saveCheckpoint(ctx context.Context, tx *sql.Tx, result *rpc.CheckpointResult, event int64) error {
	data, err := json.Marshal(result.Report)
	if err != nil {
		return err
	}
	result.EventID = event
	_, err = tx.ExecContext(ctx, "INSERT INTO checkpoints(event_id,session_id,revision,report) VALUES(?,?,?,?)", event, result.SessionID, result.Report.Revision, string(data))
	return err
}
