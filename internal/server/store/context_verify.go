package store

import (
	"context"
	"database/sql"
	"fmt"
	"maps"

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
		if !selected.ReviewTask && selected.Delivery == nil && selected.Testing == nil {
			def, err := w.view.taskDefinition(ctx, tx, selected.TaskID)
			if err != nil {
				return err
			}
			reports = map[string]rpc.ContextCheck{}
			err = readChecks(ctx, tx, w.view.SessionID, w.view.Revision, &selected.TaskID, false, 0, 0, func(eventID, _ int64, report rpc.CheckSummary, _ rpc.Source) {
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
	counts := map[string]int{}
	if rpc.SupportsNamedSteps(ctx) {
		result.NamedSteps, counts, err = namedSteps(ctx, tx, w.view.SessionID)
		if err != nil {
			return err
		}
	}
	steps := result.NamedSteps
	if view.Fits() && (steps == nil || len(steps.Open) == counts["named_steps.open"] && len(steps.Recent) == counts["named_steps.recent"]) {
		return nil
	}
	full := *result
	result.Task = []rpc.ContextCheck{}
	result.Session = []rpc.ContextCheck{}
	// Prefix fitting decrements omission counts. Each candidate must start
	// from the original totals, including steps beyond the loading limit.
	view.Omitted = maps.Clone(counts)
	if len(full.Session) > 0 {
		view.Omitted["session"] = len(full.Session)
	}
	if len(full.Task) > 0 {
		view.Omitted["task"] = len(full.Task)
	}
	history := fmt.Sprintf("wip session-history --session-id %s --json", w.view.SessionID)
	planQuery := fmt.Sprintf("wip plan-show --revision %d --session-id %s --json", w.view.Revision, w.view.SessionID)
	view.FollowUp = []string{planQuery, history}
	if selected != nil {
		view.FollowUp = append(view.FollowUp, fmt.Sprintf("wip task-show %d --session-id %s --json", selected.TaskID, w.view.SessionID))
	}
	if steps == nil {
		fitPrefix(view, "session", &result.Session, full.Session)
		fitPrefix(view, "task", &result.Task, full.Task)
		return nil
	}

	// Budget each prefix with the routes its actual omissions require.
	// Never reserve check queries for a view with complete checks.
	checkQueries := view.FollowUp
	fits := func() bool {
		view.FollowUp = checkQueries
		if view.Omitted["session"] == 0 && view.Omitted["task"] == 0 {
			view.FollowUp = []string{history}
		}
		if len(view.Omitted) == 0 {
			view.FollowUp = nil
		}
		return view.Fits()
	}
	open, recent := steps.Open, steps.Recent
	steps.Open = []rpc.ContextNamedStep{}
	steps.Recent = []rpc.ContextNamedStep{}
	fitPrefixWith(view, "named_steps.open", &steps.Open, open, fits)
	if len(full.Session) > 0 || len(full.Task) > 0 {
		// Complete checks can cost less than their recovery commands. Try
		// them even when the open prefix already fits in full.
		candidate := *view
		candidate.Omitted = maps.Clone(counts)
		candidate.FollowUp = []string{history}
		complete := full
		complete.NamedSteps = &rpc.ContextNamedSteps{Open: steps.Open, Recent: steps.Recent}
		candidate.Verify = &complete
		fitPrefix(&candidate, "named_steps.open", &complete.NamedSteps.Open, open)
		if len(complete.NamedSteps.Open) >= len(steps.Open) && candidate.Fits() {
			steps.Open = complete.NamedSteps.Open
			view.Omitted = candidate.Omitted
			result.Session, result.Task = full.Session, full.Task
		}
	}
	if view.Omitted["session"] > 0 || view.Omitted["task"] > 0 {
		fitPrefixWith(view, "session", &result.Session, full.Session, fits)
		fitPrefixWith(view, "task", &result.Task, full.Task, fits)
	}
	fitPrefixWith(view, "named_steps.recent", &steps.Recent, recent, fits)
	fits()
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
