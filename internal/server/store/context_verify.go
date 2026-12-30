package store

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/plan"
)

func (w workflow) contextVerify(ctx context.Context, tx *sql.Tx, selected *taskState, view *rpc.ContextView) error {
	shared, err := w.sharedSections(ctx, tx)
	if err != nil {
		return err
	}
	session := plan.RequiredCheckItems(shared)
	reports := map[string]rpc.ContextCheck{}
	for i, report := range w.applicable {
		reports[plan.CheckName(report.Name)] = rpc.ContextCheck{EventID: w.applicableEvents[i], Outcome: report.Outcome}
	}
	result := &rpc.ContextVerify{Revision: w.view.Revision, Session: checkEvidence(session, reports), Task: []rpc.ContextCheck{}}
	view.Verify = result
	if selected != nil {
		result.TaskID = selected.TaskID
		if !selected.ReviewTask && selected.Delivery == nil {
			def, err := w.view.taskDefinition(ctx, tx, selected.TaskID)
			if err != nil {
				return err
			}
			reports = map[string]rpc.ContextCheck{}
			err = readChecks(ctx, tx, w.view.SessionID, w.view.Revision, &selected.TaskID, false, 0, func(eventID, _ int64, report rpc.CheckSummary, _ rpc.Source) {
				if report.CriterionID == 0 {
					reports[plan.CheckName(report.Name)] = rpc.ContextCheck{EventID: eventID, Outcome: report.Outcome}
				}
			})
			if err != nil {
				return err
			}
			result.Task = checkEvidence(plan.RequiredCheckItems(def.Sections), reports)
		}
	}
	if view.Fits() {
		return nil
	}
	full := *result
	result.Task = nil
	result.Session = nil
	view.Omitted = map[string]int{"session": len(full.Session), "task": len(full.Task)}
	view.FollowUp = []string{fmt.Sprintf("wip plan-show --revision %d --session-id %s --json", w.view.Revision, w.view.SessionID), fmt.Sprintf("wip session-history --session-id %s --json", w.view.SessionID)}
	if selected != nil {
		view.FollowUp = append(view.FollowUp, fmt.Sprintf("wip task-show %d --session-id %s --json", selected.TaskID, w.view.SessionID))
	}
	fitPrefix(view, "session", &result.Session, full.Session)
	fitPrefix(view, "task", &result.Task, full.Task)
	return nil
}

func checkEvidence(names []rpc.PendingCheck, reports map[string]rpc.ContextCheck) []rpc.ContextCheck {
	checks := make([]rpc.ContextCheck, 0, len(names))
	for _, item := range names {
		check := reports[item.Name]
		check.Name = item.Name
		check.Position = item.Position
		if check.EventID == 0 {
			check.Outcome = "missing"
		}
		checks = append(checks, check)
	}
	return checks
}
