package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/plan"
)

func RecordCheck(db *sql.DB, now func() time.Time) rpc.CheckWriter {
	return func(ctx context.Context, params rpc.CheckParams, started time.Time, id json.RawMessage) (json.RawMessage, error) {
		command := "task-check"
		if params.TaskID == nil {
			command = "session-verify"
		}
		return transition(ctx, db, now, started, id, params.SessionID, command, command, func(tx *sql.Tx, scope *transitionScope, at int64) (any, error) {
			report := params.Report
			var view planView
			var err error
			if params.TaskID == nil {
				view, err = loadPlan(ctx, tx, rpc.PlanSelector{SessionID: params.SessionID})
			} else {
				w, _, taskErr := currentTask(ctx, tx, rpc.TaskStartParams{SessionID: params.SessionID, TaskID: *params.TaskID, IfVersion: params.IfVersion})
				view, err = w.view, taskErr
			}
			if err != nil {
				return nil, err
			}
			if view.Revision != report.Revision {
				return nil, rpc.ErrStaleRevision
			}
			if err := requireBase(ctx, tx, params.SessionID, report.SourceRevision); err != nil {
				return nil, err
			}
			if report.CriterionID != 0 {
				if params.TaskID == nil {
					return nil, rpc.ErrUnknownCriterion
				}
				task, err := view.taskDefinition(ctx, tx, *params.TaskID)
				if err != nil {
					return nil, err
				}
				title := fmt.Sprintf("Criterion %d", report.CriterionID)
				if !slices.ContainsFunc(task.Sections, func(s plan.Section) bool { return s.Title == title }) {
					return nil, rpc.ErrUnknownCriterion
				}
			}
			scope.invocation = params.InvocationID
			scope.actor = &report.Reporter
			scope.revision = &report.Revision
			scope.TaskID = params.TaskID
			scope.check = &report
			result := &rpc.CheckResult{StartResult: view.StartResult, Revision: report.Revision, TaskID: params.TaskID, CheckSummary: report.CheckSummary}
			if report.Outcome == "invalidated" {
				return result, validateInvalidation(ctx, tx, params)
			}
			start, err := time.Parse(time.RFC3339Nano, report.StartedAt)
			if err != nil {
				return nil, err
			}
			finish, err := time.Parse(time.RFC3339Nano, report.FinishedAt)
			if err != nil {
				return nil, err
			}
			outcome := "failed"
			if report.Outcome == "passed" {
				outcome = "succeeded"
			}
			err = tx.QueryRowContext(ctx, `INSERT INTO steps(session_id,task_id,name,started_at,finished_at,outcome)
VALUES (?,?,?,?,?,?) RETURNING step_id`, params.SessionID, params.TaskID, report.Name, start.UnixMicro(), finish.UnixMicro(), outcome).Scan(&scope.StepID)
			if err != nil {
				return nil, err
			}
			result.StepID = &scope.StepID
			return result, nil
		})
	}
}

func saveCheck(ctx context.Context, tx *sql.Tx, result *rpc.CheckResult, report *rpc.CheckReport, event int64) error {
	result.EventID = event
	if result.TaskID != nil {
		result.Version = &result.EventID
	}
	raw, err := json.Marshal(report)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO check_reports(event_id,session_id,revision,task_id,name_key,report)
VALUES (?,?,?,?,?,?)`, event, result.SessionID, result.Revision, result.TaskID, plan.CheckName(report.Name), string(raw))
	return err
}

func validateInvalidation(ctx context.Context, tx *sql.Tx, params rpc.CheckParams) error {
	id, report := params.SessionID, params.Report
	name := plan.CheckName(report.Name)
	var verified bool
	if params.TaskID == nil {
		if err := tx.QueryRowContext(ctx, "SELECT "+hasVerifiedCheckpoint, id, report.Revision).Scan(&verified); err != nil {
			return err
		}
	}
	var lateDigest *string
	if verified {
		w, err := readWorkflow(ctx, tx, id, 0)
		if err != nil {
			return err
		}
		// All forms of a current invalidation refer to the same visible result.
		if report.SourceDigest == nil || strings.Trim(*report.SourceDigest, " ") == "" || *report.SourceDigest == w.source.Digest {
			for _, current := range w.reports {
				if plan.CheckName(current.Name) == name && current.Outcome != "invalidated" {
					return nil
				}
			}
			return rpc.ErrNoCheck
		}
		// A late invalidation can only refer to an attempt on its own digest.
		lateDigest = report.SourceDigest
	}
	after, err := latestReopen(ctx, tx, id, params.TaskID)
	if err != nil {
		return err
	}
	var last string
	err = tx.QueryRowContext(ctx, `SELECT json_extract(report,'$.outcome') FROM check_reports
WHERE session_id=?1 AND revision=?2 AND task_id IS ?3 AND event_id>?4 AND coalesce(json_extract(report,'$.criterion_id'),0)=?5 AND (?5<>0 OR name_key=?6)
AND (?7 IS NULL OR json_extract(report,'$.source_digest')=?7)
ORDER BY event_id DESC LIMIT 1`, id, report.Revision, params.TaskID, after, report.CriterionID, name, lateDigest).Scan(&last)
	if err == sql.ErrNoRows || last == "invalidated" {
		return rpc.ErrNoCheck
	}
	return err
}

const hasVerifiedCheckpoint = `EXISTS (
 SELECT 1 FROM checkpoints WHERE session_id=?1 AND revision=?2 AND trim(json_extract(report,'$.verified_digest'))<>''
)`

func latestChecks(ctx context.Context, tx *sql.Tx, session string, revision int64, task *int64) ([]rpc.CheckSummary, error) {
	var reports []rpc.CheckSummary
	err := readChecks(ctx, tx, session, revision, task, false, 0, func(_, _ int64, summary rpc.CheckSummary, _ rpc.Source) {
		reports = append(reports, summary)
	})
	return reports, err
}

func (s *Session) readTaskChecks(ctx context.Context, tx *sql.Tx, taskIndex map[int64]int) error {
	return readChecks(ctx, tx, s.Status.SessionID, *s.Status.Workflow.Revision, nil, true, 0, func(_, task int64, summary rpc.CheckSummary, _ rpc.Source) {
		if i, ok := taskIndex[task]; ok {
			s.Tasks[i].Reports = append(s.Tasks[i].Reports, summary)
		}
	})
}

func readChecks(ctx context.Context, tx *sql.Tx, session string, revision int64, task *int64, allTasks bool, sourceBoundary int64, accept func(int64, int64, rpc.CheckSummary, rpc.Source)) error {
	scope := "task_id IS ?"
	args := []any{session, revision, task}
	if !allTasks && task == nil {
		scope += " AND (event_id>? OR NOT " + hasVerifiedCheckpoint + ")"
		args = append(args, sourceBoundary)
		scope += ` AND event_id>coalesce((SELECT max(a.event_id) FROM review_activity a JOIN events e USING(event_id) WHERE a.session_id=?1 AND a.revision=?2 AND a.task_id IS NULL AND e.kind='correction-check'),0)`
	}
	if allTasks {
		scope = `task_id IS NOT NULL AND event_id>coalesce((SELECT max(e.event_id) FROM events e WHERE e.session_id=check_reports.session_id AND e.kind='task-reopened' AND e.task_id=check_reports.task_id),0)`
		args = args[:2]
	} else {
		after, err := latestReopen(ctx, tx, session, task)
		if err != nil {
			return err
		}
		scope += " AND event_id>?"
		args = append(args, after)
	}
	where := "session_id=? AND revision=? AND " + scope
	if allTasks || task != nil {
		where = `event_id IN (SELECT max(event_id) FROM check_reports WHERE ` + where + `
GROUP BY task_id,json_extract(report,'$.criterion_id'),CASE WHEN json_extract(report,'$.criterion_id') IS NULL THEN name_key END)`
	}
	rows, err := tx.QueryContext(ctx, `SELECT event_id,coalesce(task_id,0),coalesce(json_extract(report,'$.criterion_id'),0),json_extract(report,'$.name'),json_extract(report,'$.outcome'),json_extract(report,'$.reporter'),json_extract(report,'$.finished_at'),coalesce(json_extract(report,'$.source_revision'),''),coalesce(json_extract(report,'$.source_digest'),'')
FROM check_reports WHERE `+where+` ORDER BY event_id DESC`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var eventID, taskID int64
		var summary rpc.CheckSummary
		var source rpc.Source
		if err := rows.Scan(&eventID, &taskID, &summary.CriterionID, &summary.Name, &summary.Outcome, &summary.Reporter, &summary.FinishedAt, &source.Revision, &source.Digest); err != nil {
			return err
		}
		accept(eventID, taskID, summary, source)
	}
	return rows.Err()
}
