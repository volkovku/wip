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
				view, _, err = loadWorkflowPlan(ctx, tx, params.SessionID)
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
			if params.TaskID == nil {
				w, err := readWorkflow(ctx, tx, params.SessionID, 0)
				if err != nil {
					return nil, err
				}
				if err := w.validateTestingReport(report); err != nil {
					return nil, err
				}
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
			return prepareCheck(ctx, tx, scope, view, params)
		})
	}
}

func prepareCheck(ctx context.Context, tx *sql.Tx, scope *transitionScope, view planView, params rpc.CheckParams) (*rpc.CheckResult, error) {
	report := params.Report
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
	var digest sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT json_extract(report,'$.verified_digest') FROM checkpoints
WHERE session_id=? AND revision=? AND trim(json_extract(report,'$.verified_digest'))<>'' ORDER BY event_id DESC LIMIT 1`, id, report.Revision).Scan(&digest); err != nil && err != sql.ErrNoRows {
		return err
	}
	var lateDigest *string
	if digest.Valid {
		var reports []rpc.CheckSummary
		if params.TaskID == nil {
			w, err := readWorkflow(ctx, tx, id, 0)
			if err != nil {
				return err
			}
			digest.String = w.source.Digest
			reports = w.reports
		} else {
			var err error
			reports, err = latestChecks(ctx, tx, id, report.Revision, params.TaskID)
			if err != nil {
				return err
			}
		}
		// All forms of a current invalidation refer to the same visible result.
		if report.SourceDigest == nil || strings.Trim(*report.SourceDigest, " ") == "" || *report.SourceDigest == digest.String {
			for _, current := range reports {
				if current.CriterionID == report.CriterionID && (current.CriterionID != 0 || plan.CheckName(current.Name) == name) && current.Outcome != "invalidated" {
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

// A task can report focused checks for a new snapshot before saving it.
// On returning to an earlier digest, only checks after the switch count.
// Consecutive checkpoints for the same digest share one run.
const taskCheckSources = `WITH snapshots AS (
 SELECT event_id, json_extract(report,'$.base_commit') AS base,
 json_extract(report,'$.verified_digest') AS digest,
 lag(event_id) OVER (ORDER BY event_id) AS previous_event,
 lag(json_extract(report,'$.verified_digest')) OVER (ORDER BY event_id) AS previous
 FROM checkpoints WHERE session_id=?1 AND revision=?2 AND trim(json_extract(report,'$.verified_digest'))<>''
), runs AS (
 SELECT event_id,base,digest,
 CASE WHEN row_number() OVER (PARTITION BY digest ORDER BY event_id)>1 THEN event_id
 ELSE coalesce(previous_event,0) END AS boundary
 FROM snapshots WHERE digest IS NOT previous
) `

// Before the first checkpoint an invalidation targets the latest result for
// the item, regardless of its source. While another digest is current, an
// explicit invalidation of a pending result targets its latest complete pair.
const pendingInvalidation = `(
 SELECT json_extract(p.report,'$.source_revision')=r.base AND json_extract(p.report,'$.source_digest')=r.digest
 FROM check_reports p WHERE p.session_id=?1 AND p.revision=?2 AND p.task_id=check_reports.task_id
 AND p.event_id>r.boundary AND p.event_id<check_reports.event_id
 AND json_extract(p.report,'$.criterion_id') IS json_extract(check_reports.report,'$.criterion_id')
 AND (json_extract(p.report,'$.criterion_id') IS NOT NULL OR p.name_key=check_reports.name_key)
 AND (r.boundary=0 OR (json_extract(p.report,'$.source_revision')=r.base AND json_extract(p.report,'$.source_digest')=r.digest))
 ORDER BY p.event_id DESC LIMIT 1
)`

// Freeze closed task summaries at completion. Select applicable reports
// before grouping by check name or criterion so late results stay in history.
const taskCheckFilter = ` AND coalesce((
 SELECT coalesce(check_reports.event_id>r.boundary
 AND CASE WHEN json_extract(report,'$.outcome')<>'invalidated' THEN
 json_extract(report,'$.source_revision')=r.base AND json_extract(report,'$.source_digest')=r.digest
 WHEN check_reports.event_id>r.event_id THEN
 trim(coalesce(json_extract(report,'$.source_digest'),''))='' OR json_extract(report,'$.source_digest')=r.digest
 WHEN r.boundary=0 OR json_extract(report,'$.source_digest')=r.digest THEN ` + pendingInvalidation + `
 ELSE 0 END,0)
 FROM runs r WHERE NOT EXISTS (
 SELECT 1 FROM events e WHERE e.session_id=?1 AND e.revision=?2 AND e.task_id=check_reports.task_id
 AND e.kind='task-completed' AND e.event_id>check_reports.event_id AND e.event_id<r.event_id
 ) ORDER BY r.event_id DESC LIMIT 1
),1)`

func latestChecks(ctx context.Context, tx *sql.Tx, session string, revision int64, task *int64) ([]rpc.CheckSummary, error) {
	var reports []rpc.CheckSummary
	err := readChecks(ctx, tx, session, revision, task, false, 0, 0, func(_, _ int64, summary rpc.CheckSummary, _ rpc.Source) {
		reports = append(reports, summary)
	})
	return reports, err
}

func (s *Session) readTaskChecks(ctx context.Context, tx *sql.Tx, taskIndex map[int64]int) error {
	return readChecks(ctx, tx, s.Status.SessionID, *s.Status.Workflow.Revision, nil, true, 0, 0, func(_, task int64, summary rpc.CheckSummary, _ rpc.Source) {
		if i, ok := taskIndex[task]; ok {
			s.Tasks[i].Reports = append(s.Tasks[i].Reports, summary)
		}
	})
}

func readChecks(ctx context.Context, tx *sql.Tx, session string, revision int64, task *int64, allTasks bool, sourceBoundary, testingTask int64, accept func(int64, int64, rpc.CheckSummary, rpc.Source)) error {
	var prefix string
	scope := "task_id IS ?"
	args := []any{session, revision, task}
	if !allTasks && task == nil {
		scope += " AND (event_id>? OR NOT " + hasVerifiedCheckpoint + ")"
		args = append(args, sourceBoundary)
		if testingTask != 0 {
			scope += ` AND (json_extract(report,'$.testing_step_id') IN (SELECT step_id FROM steps WHERE session_id=?1 AND task_id=?)
 OR json_extract(report,'$.outcome')='invalidated' AND event_id>(SELECT event_id FROM events WHERE session_id=?1 AND task_id=? AND kind='testing-task-added'))`
			args = append(args, testingTask, testingTask)
		}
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
	where := "session_id=?1 AND revision=?2 AND " + scope
	if allTasks || task != nil {
		prefix = taskCheckSources
		where += taskCheckFilter
		where = `event_id IN (SELECT max(event_id) FROM check_reports WHERE ` + where + `
GROUP BY task_id,json_extract(report,'$.criterion_id'),CASE WHEN json_extract(report,'$.criterion_id') IS NULL THEN name_key END)`
	}
	rows, err := tx.QueryContext(ctx, prefix+`SELECT event_id,coalesce(task_id,0),coalesce(json_extract(report,'$.criterion_id'),0),json_extract(report,'$.name'),json_extract(report,'$.outcome'),json_extract(report,'$.reporter'),json_extract(report,'$.finished_at'),coalesce(json_extract(report,'$.source_revision'),''),coalesce(json_extract(report,'$.source_digest'),'')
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
