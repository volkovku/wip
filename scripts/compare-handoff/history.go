package main

import (
	"fmt"
	"slices"

	"github.com/volkovku/wip/internal/rpc"
)

// Events are ordered by the isolated fixture's actions. A zero selector
// means that the corresponding member must be absent.
type eventRole struct {
	kind       string
	task, step int64
	actor      string
}

func eventRoles() []eventRole {
	roles := []eventRole{
		{"session-started", 0, 0, ""},
		{"plan-imported", 0, 0, ""},
		{"plan-approved", 0, 0, "owner"},
		{"checkpoint-set", 0, 0, "tdd"},
	}
	for task := int64(1); task <= 5; task++ {
		step := 2*task - 1
		roles = append(roles,
			eventRole{"task-started", task, 0, "tdd"},
			eventRole{"step-started", task, step, "tdd"},
			eventRole{"task-check", task, step + 1, "tdd"},
			eventRole{"checkpoint-set", 0, 0, "tdd"},
			eventRole{"step-finished", task, step, "tdd"},
			eventRole{"task-completed", task, 0, "tdd"})
	}
	return append(roles, []eventRole{
		{"checkpoint-set", 0, 0, "tdd"},
		{"plan-drafted", 0, 0, ""},
		{"plan-discarded", 0, 0, "owner"},
		{"task-started", 6, 0, "tdd"},
		{"step-started", 6, 11, "tdd"},
		{"session-verify", 0, 12, "tdd"},
		{"checkpoint-set", 0, 0, "tdd"},
		{"task-handoff", 6, 0, "tdd"},
		{"step-finished", 6, 11, ""},
		{"task-started", 6, 0, "tdd"},
		{"step-started", 6, 13, "tdd"},
		{"session-verify", 0, 14, "tdd"},
		{"session-verify", 0, 15, "tdd"},
		{"task-check", 6, 16, "tdd"},
		{"checkpoint-set", 0, 0, "tdd"},
		{"step-finished", 6, 13, "tdd"},
		{"task-completed", 6, 0, "tdd"},
		{"task-started", 7, 0, "review"},
		{"step-started", 7, 17, "review"},
		{"step-finished", 7, 17, "review"},
		{"task-completed", 7, 0, "review"},
		{"session-review", 0, 0, "review"},
		{"correction-add", 0, 0, "lead"},
		{"review-task-added", 8, 0, ""},
		{"review-task-added", 9, 0, ""},
		{"step-started", 8, 18, "tdd"},
		{"step-finished", 8, 18, "tdd"},
		{"correction-check", 0, 0, "tdd"},
		{"checkpoint-set", 0, 0, "tdd"},
		{"step-started", 9, 19, "tdd"},
		{"step-finished", 9, 19, "tdd"},
		{"correction-check", 0, 0, "tdd"},
		{"checkpoint-set", 0, 0, "tdd"},
		{"step-started", 0, 20, ""},
		{"session-verify", 0, 21, "tdd"},
		{"session-verify", 0, 22, "tdd"},
		{"step-finished", 0, 20, ""},
		{"review-task-added", 10, 0, ""},
		{"step-started", 10, 23, "review"},
		{"step-finished", 10, 23, "review"},
		{"session-review", 0, 0, "review"},
		{"delivery-task-added", 11, 0, ""},
		{"delivery-task-added", 12, 0, ""},
		{"step-started", 11, 24, "lead"},
		{"step-finished", 11, 24, ""},
		{"step-started", 12, 25, "tdd"},
		{"step-finished", 12, 25, ""},
		{"session-finished", 0, 0, "agent"},
	}...)
}

var timeline = eventRoles()

func selector(value *int64, want int64) bool {
	if want == 0 {
		return value == nil
	}
	return value != nil && *value == want
}

func historySelector(event rpc.Event) string {
	want := timeline[event.ID-1]
	if event.Kind != want.kind {
		return "kind"
	}
	if !selector(event.TaskID, want.task) {
		return "task_id"
	}
	if !selector(event.StepID, want.step) {
		return "step_id"
	}
	if event.Actor != want.actor {
		return "actor"
	}
	revision := int64(1)
	switch event.ID {
	case 1, 43, 68, 71, 79, 81:
		revision = 0
	case 36, 37:
		revision = 2
	}
	if !selector(event.Revision, revision) {
		return "revision"
	}
	outcome := ""
	if event.Kind == "step-finished" {
		outcome = "succeeded"
	}
	if event.ID == 43 {
		outcome = "interrupted"
	}
	if event.Outcome != outcome {
		return "outcome"
	}
	if event.Observed != (event.ID == 43) {
		return "finish_observed"
	}
	return ""
}

func (run *trial) historyPayload(e rpc.Event, raw fields) string {
	switch e.Kind {
	case "checkpoint-set":
		if e.Checkpoint == nil {
			return "checkpoint"
		}
		return run.checkpointReport(e.ID, e.Checkpoint, raw["checkpoint"].(fields), "checkpoint")
	case "task-handoff":
		if e.Report == nil || e.Report.Reporter != "tdd" || !slices.Equal(e.Report.Done, []string{"Pages"}) || !slices.Equal(e.Report.Remaining, []string{"Layout"}) {
			return "report"
		}
	case "session-review":
		r := e.Review
		if r == nil || r.Revision != 1 || r.Reporter != "review" {
			return "review"
		}
		if r.SourceRevision == nil || *r.SourceRevision != "reader-start" {
			return "review.source_revision"
		}
		if e.ID == 56 {
			if r.SourceDigest == nil || *r.SourceDigest != checkpointDigest(49) {
				return "review.source_digest"
			}
			if r.Decision != "changes_requested" || !slices.Equal(r.Findings, []string{"Replace draft title", "Append index"}) || r.Delivery != "" {
				return "review.decision"
			}
		} else {
			if r.SourceDigest == nil || *r.SourceDigest != checkpointDigest(67) {
				return "review.source_digest"
			}
			if r.Decision != "approved" || len(r.Findings) != 0 {
				return "review.decision"
			}
			return run.destination(raw["review"].(fields), "delivery", "review")
		}
	case "correction-add":
		batch := e.CorrectionBatch
		if batch == nil || batch.Revision != 1 || batch.Reporter != "lead" {
			return "correction_batch"
		}
		if batch.ReviewID != 56 {
			return "correction_batch.review_id"
		}
		if len(batch.Corrections) != 2 {
			return "correction_batch.corrections"
		}
		for i, fix := range batch.Corrections {
			if fix.Finding != int64(2-i) || fix.Check != []string{"Index", "Title"}[i] {
				return fmt.Sprintf("correction_batch.corrections[%d]", i)
			}
		}
	case "correction-check":
		fix := e.CorrectionCheck
		if fix == nil {
			return "correction_check"
		}
		if fix.ReviewID != 56 {
			return "correction_check.review_id"
		}
		if fix.Finding != 2-(e.ID-62)/4 {
			return "correction_check.finding"
		}
		return checkEvidence(e.ID, &fix.CheckReport, "correction_check")
	case "task-check", "session-verify":
		return checkEvidence(e.ID, e.CheckReport, "check_report")
	}
	return ""
}

func checkEvidence(id int64, report *rpc.CheckReport, path string) string {
	if report == nil {
		return path
	}
	if report.Revision != 1 || report.Reporter != "tdd" {
		return path + ".revision"
	}
	if report.SourceRevision == nil || *report.SourceRevision != "reader-start" {
		return path + ".source_revision"
	}
	name, source := "Layout", checkpointDigest(49)
	switch id {
	case 7, 13, 19, 25, 31:
		name, source = fmt.Sprintf("Page %d", (id-1)/6), checkpointDigest(id+1)
	case 40:
		name = "Pages"
	case 48:
		name = "Both checks passed."
	case 62:
		name, source = "Index", checkpointDigest(63)
	case 66:
		name, source = "Title", checkpointDigest(67)
	case 69:
		name, source = "Pages", checkpointDigest(67)
	case 70:
		source = checkpointDigest(67)
	}
	if report.SourceDigest == nil || *report.SourceDigest != source {
		return path + ".source_digest"
	}
	if report.Name != name {
		return path + ".name"
	}
	if report.CriterionID != 0 && id != 48 || id == 48 && report.CriterionID != 1 {
		return path + ".criterion_id"
	}
	want := "passed"
	if id == 46 {
		want = "failed"
	}
	if report.Outcome != want {
		return path + ".outcome"
	}
	if report.StartedAt != "2026-01-01T10:00:00Z" {
		return path + ".started_at"
	}
	if report.FinishedAt != "2026-01-01T10:00:01Z" {
		return path + ".finished_at"
	}
	return ""
}
