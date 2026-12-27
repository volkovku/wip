package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

type Invocation struct {
	ID                                         int64
	Command, Actor, Origin, Outcome, ErrorCode string
	TaskID, StepID                             *int64
	Started, Finished                          string
	DurationMS, ResponseBytes                  *int64
	Retrospective, AfterFinish                 bool
}

type InvocationTotals struct {
	Count                             int
	ByCommand, ByOutcome              map[string]int
	ServerMS, ClientMS, ResponseBytes int64
}

type InvocationLog struct {
	Rows        []Invocation
	Work, Other InvocationTotals
}

// ReadInvocations lists calls for one session, optionally limited to a task
// and invocation IDs strictly below before. Both filters apply to all totals.
func ReadInvocations(ctx context.Context, db *sql.DB, session string, task, before *int64) (InvocationLog, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return InvocationLog{}, err
	}
	defer tx.Rollback()
	var exists bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sessions WHERE session_id=?)", session).Scan(&exists); err != nil {
		return InvocationLog{}, err
	}
	if !exists {
		return InvocationLog{}, rpc.ErrSessionNotFound
	}
	return readInvocations(ctx, tx, session, task, before)
}

func readInvocations(ctx context.Context, tx *sql.Tx, session string, task, before *int64) (InvocationLog, error) {
	rows, err := tx.QueryContext(ctx, `SELECT invocation_id, command, coalesce(actor_id,''), task_id, step_id, started_at, finished_at, duration_ms, origin, outcome, coalesce(error_code,''), response_bytes, retrospective, after_finish
 FROM command_invocations WHERE session_id=? AND (? IS NULL OR task_id=?) AND (? IS NULL OR invocation_id<?) ORDER BY invocation_id`, session, task, task, before, before)
	if err != nil {
		return InvocationLog{}, err
	}
	defer rows.Close()
	log := InvocationLog{}
	for rows.Next() {
		var call Invocation
		var start int64
		var finish sql.NullInt64
		if err := rows.Scan(&call.ID, &call.Command, &call.Actor, &call.TaskID, &call.StepID, &start, &finish, &call.DurationMS, &call.Origin, &call.Outcome, &call.ErrorCode, &call.ResponseBytes, &call.Retrospective, &call.AfterFinish); err != nil {
			return InvocationLog{}, err
		}
		call.Started = time.UnixMicro(start).UTC().Format(time.RFC3339Nano)
		if finish.Valid {
			call.Finished = time.UnixMicro(finish.Int64).UTC().Format(time.RFC3339Nano)
		}
		log.Rows = append(log.Rows, call)
		if call.Retrospective || call.AfterFinish {
			log.Other.add(call)
		} else {
			log.Work.add(call)
		}
	}
	return log, rows.Err()
}

func (totals *InvocationTotals) add(call Invocation) {
	if totals.Count == 0 {
		totals.ByCommand = make(map[string]int)
		totals.ByOutcome = make(map[string]int)
	}
	totals.Count++
	totals.ByCommand[call.Command]++
	totals.ByOutcome[call.Outcome]++
	if call.DurationMS != nil {
		if call.Origin == "client" {
			totals.ClientMS += *call.DurationMS
		} else {
			totals.ServerMS += *call.DurationMS
		}
	}
	if call.ResponseBytes != nil {
		totals.ResponseBytes += *call.ResponseBytes
	}
}
