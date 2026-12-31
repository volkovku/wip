package store

import (
	"fmt"

	"github.com/volkovku/wip/internal/rpc"
)

func (w workflow) contextReview(next rpc.SessionNext, selected *taskState, view *rpc.ContextView) {
	review := &rpc.ContextReview{
		Revision:     w.view.Revision,
		Verification: append([]int64{}, w.applicableEvents...),
		Findings:     []rpc.ContextFinding{},
	}
	view.Review = review
	// A selector changes only the compact task. Follow the workflow first,
	// including correction batches with no marker on older revisions.
	target := int64(0)
	if next.Action == "task-review" && next.TaskID != nil {
		target = *next.TaskID
	}
	if next.Action == "correct" {
		for _, task := range w.tasks {
			if task.corrections.pending() != nil {
				target = task.TaskID
				break
			}
		}
	}
	if next.ReviewTaskID != 0 {
		for _, task := range w.tasks {
			if task.TaskID == next.ReviewTaskID {
				target = task.ReviewTarget
				break
			}
		}
	} else if next.TestingTask == nil && next.Action != "review" && next.Action != "verify" && next.Action != "correct" && next.Action != "task-review" && selected != nil {
		if selected.ReviewTask {
			target = selected.ReviewTarget
		} else if selected.review != nil {
			target = selected.TaskID
		}
	}
	review.Target = target
	var findings findingState
	if target != 0 {
		for _, task := range w.tasks {
			if task.TaskID != target || task.review == nil {
				continue
			}
			request := task.review
			review.Current = matchesRequest(request, w.source, w.sourceBoundary) && (w.checkpointBase == "" || w.checkpointBase == request.Report.SourceRevision)
			review.Source = &rpc.Source{Revision: request.Report.SourceRevision, Digest: request.Report.SourceDigest}
			review.RequestID = request.EventID
			if request.Report.Decision != "" {
				review.RequestID = request.Report.RequestID
				review.DecisionID = request.EventID
				review.Decision = request.Report.Decision
				findings = task.corrections
				if request.Report.Decision == "approved" {
					findings.findings = *request.Report.Findings
				}
			}
			break
		}
	} else {
		findings = w.finalFindings
		report := w.review
		review.DecisionID = w.reviewEvent
		// Reopening invalidates the decision for completion. Keep its correction
		// evidence linked until the next decision replaces the batch.
		if report == nil && findings.finalReport != nil {
			report = findings.finalReport
			review.DecisionID = findings.reviewID
		}
		if report != nil {
			if report.SourceRevision != nil {
				review.Source = &rpc.Source{Revision: *report.SourceRevision, Digest: *report.SourceDigest}
			}
			review.Decision = report.Decision
			if report.Decision == "approved" {
				findings.findings = report.Findings
			}
			review.Current = w.reviewCurrent && next.Action != "verify"
		}
	}
	markers := map[int64]*rpc.ContextMarker{}
	for _, task := range w.tasks {
		if !task.ReviewTask || task.ReviewTarget != target {
			continue
		}
		marker := &rpc.ContextMarker{TaskID: task.TaskID, Summary: task.Summary, Status: task.Status, Superseded: task.ReviewSuperseded, Attempt: task.ReviewAttempt}
		if task.Finding != 0 {
			if task.ReviewID == review.DecisionID {
				markers[task.Finding] = marker
			}
			continue
		}
		if task.TaskID == next.ReviewTaskID || task.ReviewID != 0 && task.ReviewID == review.DecisionID || task.Status != "closed" && next.ReviewTaskID == 0 || selected != nil && selected.TaskID == task.TaskID && task.ReviewSuperseded && review.RequestID == 0 {
			review.Round = marker
		}
	}
	if len(findings.items) > 0 {
		for _, item := range findings.items {
			finding := rpc.ContextFinding{Number: item.Finding, Text: item.Text, Marker: markers[item.Finding], EventID: findings.events[item.Finding]}
			if item.Latest != nil {
				finding.Outcome = item.Latest.Outcome
			}
			review.Findings = append(review.Findings, finding)
		}
	} else {
		for i, text := range findings.findings {
			review.Findings = append(review.Findings, rpc.ContextFinding{Number: int64(i + 1), Text: text})
		}
	}
	if view.Fits() {
		return
	}
	full := *review
	review.Findings = nil
	review.Verification = nil
	review.Round = nil
	review.Source = nil
	view.Omitted = map[string]int{"findings": len(full.Findings), "verification": len(full.Verification)}
	if full.Source != nil {
		view.Omitted["source"] = 1
	}
	if full.Round != nil {
		view.Omitted["round"] = 1
	}
	session := w.view.SessionID
	history := fmt.Sprintf("wip session-history --session-id %s --json", session)
	if target != 0 {
		history = fmt.Sprintf("wip session-history %d --session-id %s --json", target, session)
	}
	view.FollowUp = []string{history}
	if target != 0 {
		view.FollowUp = append(view.FollowUp, fmt.Sprintf("wip session-history --session-id %s --json", session))
	}
	view.FollowUp = append(view.FollowUp, fmt.Sprintf("wip task-list --session-id %s --json", session))
	if next.ReviewTaskID != 0 {
		view.FollowUp = append(view.FollowUp, fmt.Sprintf("wip task-show %d --session-id %s --json", next.ReviewTaskID, session))
	}
	fitField(view, "source", &review.Source, full.Source)
	fitField(view, "round", &review.Round, full.Round)
	fitPrefix(view, "findings", &review.Findings, full.Findings)
	fitPrefix(view, "verification", &review.Verification, full.Verification)
}
