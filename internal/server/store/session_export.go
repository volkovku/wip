package store

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/plan"
)

func ExportSession(db *sql.DB) rpc.SessionExporter {
	return func(ctx context.Context, id string) (rpc.SessionExport, error) {
		tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return rpc.SessionExport{}, err
		}
		defer tx.Rollback()
		status, w, next, err := readStatus(ctx, tx, id)
		if err != nil {
			return rpc.SessionExport{}, err
		}
		report := rpc.SessionExport{
			Work: status.Work, ActiveCorrections: []rpc.CorrectionState{}, AgentReports: true, CurrentSource: w.source, Evidence: []rpc.ExportEvidence{},
			StartResult: next.StartResult, Branch: status.Branch, WorkingTree: status.WorkingTree, State: status.State,
			Next: next, Tasks: make([]rpc.ExportTask, 0, len(w.tasks)), Decisions: []rpc.ExportDecision{},
		}
		if next.Revision != nil {
			var def plan.Definition
			if err := json.Unmarshal([]byte(w.view.definition), &def); err != nil {
				return report, err
			}
			if err := loadDependencies(ctx, tx, id, w.view.Revision, &def); err != nil {
				return report, err
			}
			report.Plan = &rpc.ExportPlanDefinition{Revision: w.view.Revision, Approval: w.view.Approval, Markdown: def.Markdown(w.view.PlanRevision)}
		}
		current, err := w.currentEvidence(ctx, tx)
		if err != nil {
			return report, err
		}
		events, err := readTimeline(ctx, tx, id, nil, true)
		if err != nil {
			return report, err
		}
		handoffs, err := latestHandoffs(ctx, tx, id, w.tasks)
		if err != nil {
			return report, err
		}
		for _, event := range events {
			switch entry := exportEntry(event).(type) {
			case rpc.ExportCheckpoint:
				entry.EarlierRevision = entry.Report.Revision != w.view.Revision
				report.Checkpoint = &entry
			case rpc.ExportDecision:
				report.Decisions = append(report.Decisions, entry)
			case rpc.ExportEvidence:
				entry.Current = current[event.ID]
				report.Evidence = append(report.Evidence, entry)
			}
		}
		report.ActiveCorrections = append(report.ActiveCorrections, w.finalFindings.items...)
		attempts, err := w.testingAttempts(ctx, tx)
		if err != nil {
			return report, err
		}
		for _, state := range w.tasks {
			report.ActiveCorrections = append(report.ActiveCorrections, state.corrections.items...)
			task := rpc.ExportTask{TaskSummary: state.TaskSummary, BlockReason: state.blockReason, UnmetPrerequisites: state.unmet, Handoff: handoffs[state.TaskID]}
			task.TestingAttempts = attempts[state.TaskID]
			if state.stepID.Valid {
				task.Claim = &rpc.Claim{Actor: state.holder, StepID: state.stepID.Int64}
			}
			report.Tasks = append(report.Tasks, task)
		}
		return report, nil
	}
}

// Use the same selection as task-show and session completion. A closed task
// may retain reports from an earlier source even after the final suite changes.
func (w workflow) currentEvidence(ctx context.Context, tx *sql.Tx) (map[int64]bool, error) {
	current := map[int64]bool{}
	if w.identity.Revision == nil {
		return current, nil
	}
	if w.finalFindings.reviewID != 0 {
		current[w.finalFindings.reviewID] = true
	}
	if w.reviewCurrent {
		current[w.reviewEvent] = true
	}
	for _, id := range w.applicableEvents {
		current[id] = true
	}
	tasks := map[int64]bool{}
	for _, task := range w.tasks {
		tasks[task.TaskID] = true
		if task.corrections.reviewID != 0 {
			current[task.corrections.reviewID] = true
		}
		if task.review != nil && matchesRequest(task.review, w.source, w.sourceBoundary) && (w.checkpointBase == "" || w.checkpointBase == task.review.Report.SourceRevision) {
			current[task.review.EventID] = true
		}
	}
	err := readChecks(ctx, tx, w.view.SessionID, w.view.Revision, nil, true, 0, 0, func(event, task int64, _ rpc.CheckSummary, _ rpc.Source) {
		if tasks[task] {
			current[event] = true
		}
	})
	return current, err
}

// Older handoffs predate event links. Use the same handoff IDs as task-show.
func latestHandoffs(ctx context.Context, tx *sql.Tx, id string, tasks []taskState) (map[int64]*rpc.Handoff, error) {
	rows, err := tx.QueryContext(ctx, `SELECT task_id,json_object('reporter',reporter,'done',json(done),'remaining',json(remaining),'decisions',json(decisions),'uncertainties',json(uncertainties))
 FROM task_handoffs WHERE session_id=? AND handoff_id IN (SELECT max(handoff_id) FROM task_handoffs WHERE session_id=? GROUP BY task_id)`, id, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	handoffs := map[int64]*rpc.Handoff{}
	active := map[int64]bool{}
	for _, task := range tasks {
		if task.handoff {
			active[task.TaskID] = true
		}
	}
	var size rpc.ExportBudget
	for rows.Next() {
		var task int64
		var raw []byte
		if err := rows.Scan(&task, &raw); err != nil {
			return nil, err
		}
		if !active[task] {
			continue
		}
		handoffs[task], err = rpc.ParseHandoff(raw)
		if err != nil {
			return nil, err
		}
		if err := size.Add(handoffs[task]); err != nil {
			return nil, err
		}
	}
	return handoffs, rows.Err()
}

// Export only the workflow data, without invocation metadata.
func exportEntry(event Event) any {
	switch event.Kind {
	case "checkpoint-set":
		return rpc.ExportCheckpoint{EventID: event.ID, Report: event.Checkpoint}
	case "decision-added":
		return rpc.ExportDecision{EventID: event.ID, TaskID: event.TaskID, Actor: event.Actor, Text: event.Text, Reason: event.Reason}
	default:
		return rpc.ExportEvidence{
			EventID: event.ID, TaskID: event.TaskID, Revision: *event.Revision,
			Check: event.CheckReport, TaskReview: event.TaskReview, Review: event.Review,
			Correction: event.CorrectionBatch, CorrectionCheck: event.CorrectionCheck,
		}
	}
}
