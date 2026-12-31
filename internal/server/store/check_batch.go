package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/plan"
)

func RecordCheckBatch(db *sql.DB, now func() time.Time) rpc.CheckBatchWriter {
	return func(ctx context.Context, params rpc.CheckBatchParams, started time.Time, id json.RawMessage) (result json.RawMessage, changed bool, err error) {
		defer observeQuery(ctx, "transition", &err)()
		input, err := json.Marshal(params)
		if err != nil {
			return nil, false, err
		}
		key := sha256.Sum256([]byte(params.Report.Key))
		binding := sha256.Sum256(input)
		tx, err := beginQueryTransaction(ctx, db, nil)
		if err != nil {
			return nil, false, err
		}
		defer tx.Rollback()

		// Replay precedes the open-session, task-version and current-source checks.
		var previous []byte
		var saved string
		err = tx.QueryRowContext(ctx, "SELECT input_hash,result FROM check_batches WHERE session_id=? AND key_hash=?", params.SessionID, key[:]).Scan(&previous, &saved)
		if err == nil {
			scope := transitionScope{StepIdentity: rpc.StepIdentity{SessionID: params.SessionID, TaskID: params.TaskID}}
			invocation, err := transitionInvocation(ctx, tx, scope, "check-batch", started)
			if err != nil {
				return nil, false, err
			}
			if string(previous) != string(binding[:]) {
				return nil, false, rpc.ErrBatchConflict
			}
			result, err = finishTransition(ctx, tx, now, started, id, scope, invocation, 0, json.RawMessage(saved), false)
			return result, false, err
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, false, err
		}
		scope, _, err := openTransitionScope(ctx, tx, params.SessionID)
		if err != nil {
			return nil, false, err
		}
		scope.TaskID = params.TaskID
		invocation, err := transitionInvocation(ctx, tx, scope, "check-batch", started)
		if err != nil {
			return nil, false, err
		}
		at := now().UnixMicro()
		result, err = recordBatch(ctx, tx, params, invocation, at)
		if err != nil {
			return nil, false, err
		}
		if len(result) > rpc.CheckBatchResultLimit {
			return nil, false, rpc.ErrInvalidBatch
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO check_batches(session_id,key_hash,input_hash,result) VALUES(?,?,?,?)", params.SessionID, key[:], binding[:], string(result))
		if err != nil {
			return nil, false, err
		}
		result, err = finishTransition(ctx, tx, now, started, id, scope, invocation, at, result, true)
		return result, result != nil, err
	}
}

func recordBatch(ctx context.Context, tx *sql.Tx, params rpc.CheckBatchParams, invocation, at int64) (json.RawMessage, error) {
	session, batch := params.SessionID, params.Report
	view, _, err := loadWorkflowPlan(ctx, tx, session)
	if err != nil {
		return nil, err
	}
	if view.Revision != batch.Revision {
		return nil, rpc.ErrStaleRevision
	}
	if view.Approval != "approved" {
		return nil, rpc.ErrApprovalRequired
	}
	var verified rpc.Source
	err = tx.QueryRowContext(ctx, `SELECT json_extract(report,'$.base_commit'),json_extract(report,'$.verified_digest') FROM checkpoints
WHERE session_id=? AND revision=? AND trim(json_extract(report,'$.verified_digest'))<>'' ORDER BY event_id DESC LIMIT 1`, session, view.Revision).Scan(&verified.Revision, &verified.Digest)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, rpc.ErrCheckpointNotFound
	}
	if err != nil {
		return nil, err
	}
	source, err := CurrentSource(ctx, tx, session, view.Revision)
	if err != nil {
		return nil, err
	}
	if source == nil || source.Revision != batch.SourceRevision || source.Digest != batch.SourceDigest || verified.Revision != batch.SourceRevision || verified.Digest != batch.SourceDigest {
		return nil, rpc.ErrStaleSource
	}

	var sections []plan.Section
	kind := "session-verify"
	if params.TaskID == nil {
		var def struct{ Shared []plan.Section }
		if err := json.Unmarshal([]byte(view.definition), &def); err != nil {
			return nil, err
		}
		sections = def.Shared
	} else {
		kind = "task-check"
		_, state, err := currentTask(ctx, tx, rpc.TaskStartParams{SessionID: session, TaskID: *params.TaskID, IfVersion: params.IfVersion})
		if err != nil {
			return nil, err
		}
		if state.Delivery != nil || state.ReviewTask {
			return nil, rpc.ErrInvalidBatch
		}
		task, err := view.taskDefinition(ctx, tx, *params.TaskID)
		if err != nil {
			return nil, err
		}
		sections = task.Sections
	}
	reports, err := validateBatch(ctx, tx, params, sections)
	if err != nil {
		return nil, err
	}

	result := rpc.CheckBatchResult{StartResult: view.StartResult, Revision: batch.Revision, TaskID: params.TaskID}
	for i, report := range reports {
		scope := transitionScope{StepIdentity: rpc.StepIdentity{SessionID: session, ProjectID: view.ProjectID}}
		check, err := prepareCheck(ctx, tx, &scope, view, report)
		if err != nil {
			return nil, err
		}
		var event int64
		err = tx.QueryRowContext(ctx, `INSERT INTO events(session_id,task_id,step_id,actor_id,invocation_id,recorded_at,kind,revision)
 VALUES(?,?,?,?,?,?,?,?) RETURNING event_id`, session, params.TaskID, scope.stepID(), scope.actor, invocation, at, kind, batch.Revision).Scan(&event)
		if err != nil {
			return nil, err
		}
		if err := saveCheck(ctx, tx, check, scope.check, event); err != nil {
			return nil, err
		}
		if err := interruptStaleReview(ctx, tx, &scope, at, invocation, kind); err != nil {
			return nil, err
		}
		result.Items = append(result.Items, rpc.CheckBatchReference{Position: i + 1, EventID: event, StepID: check.StepID, Outcome: check.Outcome})
		result.Version = check.Version
	}
	if params.TaskID != nil {
		if err := checkTaskSize(ctx, tx, session, *params.TaskID, nil); err != nil {
			return nil, err
		}
	}
	return json.Marshal(result)
}

func validateBatch(ctx context.Context, tx *sql.Tx, params rpc.CheckBatchParams, sections []plan.Section) ([]rpc.CheckParams, error) {
	names := map[string]bool{}
	for _, name := range plan.RequiredChecks(sections) {
		names[name] = true
	}
	criteria := map[string]bool{}
	for _, section := range sections {
		criteria[section.Title] = true
	}
	seen := map[string]bool{}
	var w workflow
	if params.TaskID == nil {
		var err error
		w, err = readWorkflow(ctx, tx, params.SessionID, 0)
		if err != nil {
			return nil, err
		}
	} else if params.Report.TestingStepID != 0 {
		return nil, rpc.ErrInvalidBatch
	}
	reports := make([]rpc.CheckParams, 0, len(params.Report.Reports))
	for i, item := range params.Report.Reports {
		identity := "check " + item.Name
		if item.CriterionID > 0 {
			identity = fmt.Sprintf("Criterion %d", item.CriterionID)
			if params.TaskID == nil || !criteria[identity] {
				return nil, &rpc.BatchItemError{Position: i + 1, Reason: "unknown task criterion"}
			}
		} else if !names[item.Name] {
			return nil, &rpc.BatchItemError{Position: i + 1, Reason: "unknown check name"}
		}
		if seen[identity] {
			return nil, &rpc.BatchItemError{Position: i + 1, Reason: "duplicate report identity"}
		}
		seen[identity] = true
		report := rpc.CheckParams{SessionID: params.SessionID, TaskID: params.TaskID, Report: item.Report(params.Report)}
		if params.TaskID == nil {
			if err := w.validateTestingReport(report.Report); err != nil {
				if errors.Is(err, errTestingReporter) {
					return nil, &rpc.BatchItemError{Position: i + 1, Reason: errTestingReporter.Error()}
				}
				return nil, err
			}
		}
		if item.Outcome == "invalidated" {
			if err := validateInvalidation(ctx, tx, report); err != nil {
				if errors.Is(err, rpc.ErrNoCheck) {
					return nil, &rpc.BatchItemError{Position: i + 1, Reason: "no current result to invalidate"}
				}
				return nil, err
			}
		}
		reports = append(reports, report)
	}
	return reports, nil
}
