package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

type role struct {
	action, actor string
	task, step    int64
	pending       int
}

func expected(p position) role {
	if p.phase == "A" {
		page := int64(1)
		for _, first := range []int{6, 11, 17, 22} {
			if p.row >= first {
				page++
			}
		}
		switch p.row {
		case 1, 6, 11, 17, 22:
			return role{"start", "agent", page, 0, 2}
		default:
			return role{"continue", "tdd", page, 2*page - 1, 2}
		}
	}
	switch p.row {
	case 2, 3, 4:
		return role{"start", "agent", 6, 0, 2}
	case 5:
		return role{"continue", "tdd", 6, 11, 2}
	case 6, 8, 9:
		return role{"continue", "tdd", 6, 11, 1}
	case 10:
		return role{"resume", "agent", 6, 0, 1}
	case 12, 13, 14:
		return role{"continue", "tdd", 6, 13, 1}
	case 15, 17:
		return role{"continue", "tdd", 6, 13, 0}
	case 18:
		return role{"start", "agent", 7, 0, 0}
	case 19, 20:
		return role{"continue", "review", 7, 17, 0}
	case 21:
		return role{"review", "agent", 0, 0, 0}
	case 22:
		return role{"correct", "agent", 8, 0, 0}
	case 24:
		return role{"correct", "agent", 8, 18, 0}
	case 26:
		return role{"correct", "agent", 9, 0, 2}
	case 28:
		return role{"correct", "agent", 9, 19, 2}
	case 30:
		return role{"verify", "agent", 0, 0, 2}
	case 31:
		return role{"review", "agent", 0, 0, 0}
	case 32:
		return role{"review", "agent", 10, 0, 0}
	case 33:
		return role{"review", "agent", 10, 23, 0}
	case 34:
		return role{"step-start", "agent", 11, 0, 0}
	case 35:
		return role{"step-finish", "lead", 11, 24, 0}
	case 36:
		return role{"step-start", "agent", 12, 0, 0}
	case 37:
		return role{"step-finish", "tdd", 12, 25, 0}
	case 38:
		return role{"session-finish", "agent", 0, 0, 0}
	}
	return role{}
}

func (run *trial) context(p position, row observation, c *rpc.SessionContext, obj fields) string {
	if c.Revision == nil || *c.Revision != 1 {
		return "reply.revision"
	}
	if c.Approval == nil || *c.Approval != "approved" {
		return "reply.approval"
	}
	if c.State != "open" {
		return "reply.state"
	}
	if c.Branch != "demo" {
		return "reply.branch"
	}
	if c.WorkingTree != filepath.Join(run.root, "reader") {
		return "reply.working_tree"
	}
	obj["working_tree"] = "fixture/reader"
	if c.Checkpoint == nil || c.Checkpoint.EventID != checkpointID(p) {
		return "reply.checkpoint"
	}
	if c.Checkpoint.Blocker != "" {
		return "reply.checkpoint.blocker"
	}
	if c.Checkpoint.TaskID != 0 || c.Checkpoint.TaskSnapshot != "" {
		return "reply.checkpoint.task_id"
	}
	if field := run.snapshot(obj["checkpoint"].(fields), "reply.checkpoint"); field != "" {
		return field
	}
	if c.Source == nil {
		return "reply.source"
	}
	if c.Source.Revision != "reader-start" {
		return "reply.source.source_revision"
	}
	if c.Checkpoint.VerifiedDigest != checkpointDigest(c.Checkpoint.EventID) {
		return "reply.checkpoint.verified_digest"
	}
	if c.Source.Digest != c.Checkpoint.VerifiedDigest {
		return "reply.source.source_digest"
	}
	if c.Draft != nil && (p.phase != "B" || p.row != 2 || c.Draft.Revision != 2 || c.Draft.Approval != "pending") ||
		p.phase == "B" && p.row == 2 && c.Draft == nil {
		return "reply.draft"
	}
	if c.OmittedClaims != 0 || len(c.Truncated) != 0 {
		return "reply.truncated"
	}
	if c.Checks.Required != 2 {
		return "reply.checks.required"
	}
	want := expected(p)
	if field := progress(c, want); field != "" {
		return field
	}
	if c.Action != want.action {
		return "reply.action"
	}
	if c.Actor != want.actor {
		return "reply.actor"
	}
	if c.Checks.Pending != want.pending {
		return "reply.checks.pending"
	}
	if (c.Checks.First == nil) != (want.pending == 0) {
		return "reply.checks.first"
	}
	if c.Checks.First != nil {
		first := c.Checks.First
		name := "Pages"
		if want.pending == 1 {
			name = "Layout"
		}
		if first.Name != name || first.Position != 3-want.pending {
			return "reply.checks.first"
		}
		outcome := "missing"
		if p.phase == "B" && p.row == 14 {
			outcome = "failed"
		}
		if first.Outcome != outcome {
			return "reply.checks.first.outcome"
		}
	}
	if field := run.selection(p, c, obj, want); field != "" {
		return field
	}
	if !clock(obj) {
		return "reply.work"
	}
	if row.command == plain {
		if c.View != nil {
			return "reply.view"
		}
		return ""
	}
	if c.View == nil {
		return "reply.view"
	}
	v := c.View
	if (row.command == task) != (v.Contract != nil) || (row.command == verify) != (v.Verify != nil) ||
		(row.command == review) != (v.Review != nil) || (row.command == delivery) != (v.Delivery != nil) {
		return "reply.view"
	}
	raw := obj["view"].(fields)
	if p.phase == "A" && p.row == 11 {
		if len(v.Omitted) != 1 || v.Omitted["details"] != 1 {
			return "reply.view.omitted"
		}
		if !slices.Equal(v.FollowUp, []string{"wip task-show 3 --session-id " + run.id + " --json"}) {
			return "reply.view.follow_up"
		}
		raw["follow_up"] = []any{"wip task-show 3 --session-id fixture --json"}
		run.lookupVersion = c.Task.Version
	} else if len(v.Omitted) > 0 || len(v.FollowUp) > 0 {
		return "reply.view.omitted"
	}
	switch row.command {
	case task:
		return contract(v.Contract, want)
	case verify:
		return run.verification(v.Verify, raw["verify"].(fields), want, p)
	case review:
		return run.review(v.Review, raw["review"].(fields), want)
	case delivery:
		return run.delivery(v.Delivery, raw["delivery"].(fields), want)
	}
	return ""
}

func (run *trial) selection(p position, c *rpc.SessionContext, obj fields, want role) string {
	if (want.task == 0) != (c.Task == nil) {
		return "reply.task"
	}
	if want.task > 0 && want.task <= 7 {
		if c.TaskID == nil || *c.TaskID != want.task {
			return "reply.task_id"
		}
	} else if c.TaskID != nil {
		return "reply.task_id"
	}
	if want.task == 0 {
		if c.ReviewTaskID != 0 {
			return "reply.review_task_id"
		}
		if c.DeliveryTask != nil {
			return "reply.delivery_task"
		}
		if len(c.Claims) != 0 {
			return "reply.claims"
		}
		return ""
	}
	t := c.Task
	if t.TaskID != want.task {
		return "reply.task.task_id"
	}
	if t.Summary != taskSummary(want.task) {
		return "reply.task.summary"
	}
	if t.Version != expectedVersion(p) {
		return "reply.task.version"
	}
	if t.OmittedPrerequisites != 0 {
		return "reply.task.omitted_prerequisites"
	}
	if t.ReviewSuperseded {
		return "reply.task.review_superseded"
	}
	if t.ReviewTarget != 0 {
		return "reply.task.review_target"
	}
	if want.task != 8 && want.task != 9 {
		if t.ReviewID != 0 {
			return "reply.task.review_id"
		}
		if t.Finding != 0 {
			return "reply.task.finding"
		}
	}
	if t.BlockReason != nil || len(t.UnmetPrerequisites) > 0 {
		return "reply.task.block_reason"
	}
	if want.step == 0 && t.Status != "open" || want.step != 0 && t.Status != "active" {
		return "reply.task.status"
	}
	raw := obj["task"].(fields)
	if !clock(raw) {
		return "reply.task.work"
	}
	marker := want.task >= 8 && want.task <= 10
	if marker != t.ReviewTask || marker && c.ReviewTaskID != want.task || !marker && c.ReviewTaskID != 0 {
		return "reply.review_task_id"
	}
	if marker && want.task < 10 {
		if t.ReviewID != 56 {
			return "reply.task.review_id"
		}
		if t.Finding != 10-want.task {
			return "reply.task.finding"
		}
	}
	if marker && want.step != 0 {
		if t.ReviewAttempt == nil || t.ReviewAttempt.StepID != want.step {
			return "reply.task.review_attempt.step_id"
		}
		actor := "tdd"
		if want.task == 10 {
			actor = "review"
		}
		if t.ReviewAttempt.Actor != actor || t.ReviewAttempt.Outcome != "" || t.ReviewAttempt.FinishedAt != "" {
			return "reply.task.review_attempt"
		}
		if !timestamp(raw["review_attempt"].(fields), "started_at") {
			return "reply.task.review_attempt.started_at"
		}
	} else if t.ReviewAttempt != nil {
		return "reply.task.review_attempt"
	}
	if want.task >= 11 {
		if c.DeliveryTask == nil || c.DeliveryTask.TaskID != want.task {
			return "reply.delivery_task.task_id"
		}
		if c.DeliveryTask.Status != t.Status {
			return "reply.delivery_task.status"
		}
		if c.DeliveryTask.ReviewTask || c.DeliveryTask.ReviewSuperseded || c.DeliveryTask.ReviewID != 0 || c.DeliveryTask.Finding != 0 || c.DeliveryTask.ReviewTarget != 0 || c.DeliveryTask.ReviewAttempt != nil {
			return "reply.delivery_task.review_task"
		}
		if c.DeliveryTask.Summary != t.Summary {
			return "reply.delivery_task.summary"
		}
		if !clock(obj["delivery_task"].(fields)) {
			return "reply.delivery_task.work"
		}
		if field := run.deliveryTask(c.DeliveryTask, obj["delivery_task"].(fields), "reply.delivery_task", want); field != "" {
			return field
		}
		if field := run.deliveryTask(&t.TaskSummary, raw, "reply.task", want); field != "" {
			return field
		}
	} else if c.DeliveryTask != nil || t.Delivery != nil {
		return "reply.delivery_task"
	}
	if want.step == 0 || marker {
		if t.Claim != nil {
			return "reply.task.claim"
		}
		if len(c.Claims) != 0 {
			return "reply.claims"
		}
	} else {
		if t.Claim == nil || t.Claim.StepID != want.step {
			return "reply.task.claim.step_id"
		}
		if t.Claim.Actor != want.actor {
			return "reply.task.claim.actor"
		}
		if len(c.Claims) != 1 || c.Claims[0].TaskID != want.task || c.Claims[0].Claim != *t.Claim {
			return "reply.claims"
		}
	}
	return ""
}

func contract(c *rpc.ContextContract, want role) string {
	if c.TaskID != want.task {
		return "reply.view.contract.task_id"
	}
	if c.Revision != 1 {
		return "reply.view.contract.revision"
	}
	if len(c.UnmetPrerequisites) != 0 {
		return "reply.view.contract.unmet_prerequisites"
	}
	if want.task == 1 && len(c.Requires) != 0 || want.task > 1 && !slices.Equal(c.Requires, []int64{want.task - 1}) {
		return "reply.view.contract.requires"
	}
	if len(c.SharedRequirements) != 0 || len(c.Requirements) != 0 || c.Examples != nil {
		return "reply.view.contract.requirements"
	}
	if want.task > 5 && (len(c.Checks) != 0 || c.Details != "") {
		return "reply.view.contract.checks"
	}
	if want.task != 6 && len(c.Criteria) != 0 {
		return "reply.view.contract.criteria"
	}
	if !slices.Equal(c.SessionChecks, []string{"Pages", "Layout"}) {
		return "reply.view.contract.session_checks"
	}
	if want.task <= 5 {
		name := fmt.Sprintf("Page %d", want.task)
		if !slices.Equal(c.Checks, []string{name}) {
			return "reply.view.contract.checks"
		}
		if want.task == 3 && c.Details != "" || want.task != 3 && c.Details != "Append "+name+"." {
			return "reply.view.contract.details"
		}
	}
	if want.task == 6 && (len(c.Criteria) != 1 || c.Criteria[0].ID != 1 || c.Criteria[0].Text != "Both checks passed.") {
		return "reply.view.contract.criteria"
	}
	if want.action == "resume" {
		if c.Handoff == nil || c.Handoff.Reporter != "tdd" || len(c.Handoff.Decisions) != 0 || len(c.Handoff.Uncertainties) != 0 || !slices.Equal(c.Handoff.Done, []string{"Pages"}) || !slices.Equal(c.Handoff.Remaining, []string{"Layout"}) {
			return "reply.view.contract.handoff"
		}
	} else if c.Handoff != nil {
		return "reply.view.contract.handoff"
	}
	return ""
}

func (run *trial) verification(v *rpc.ContextVerify, raw fields, want role, p position) string {
	if field := run.ordinarySteps(v.NamedSteps, raw, p); field != "" {
		return field
	}
	if v.Revision != 1 {
		return "reply.view.verify.revision"
	}
	if v.TaskID != want.task {
		return "reply.view.verify.task_id"
	}
	if len(v.Session) != 2 {
		return "reply.view.verify.session"
	}
	events := [2]int64{}
	if p.phase == "B" {
		switch p.row {
		case 6, 13:
			events[0] = 40
		case 14:
			events = [2]int64{40, 46}
		case 15:
			events = [2]int64{40, 47}
		case 31:
			events = [2]int64{69, 70}
		}
	}
	for i, check := range v.Session {
		path := fmt.Sprintf("reply.view.verify.session[%d]", i)
		if check.Position != i+1 || check.Name != []string{"Pages", "Layout"}[i] {
			return path + ".name"
		}
		if check.EventID != events[i] {
			return path + ".event_id"
		}
		outcome := "passed"
		if events[i] == 0 {
			outcome = "missing"
		}
		if events[i] == 46 {
			outcome = "failed"
		}
		if check.Outcome != outcome {
			return path + ".outcome"
		}
	}
	if p.phase == "A" {
		if len(v.Task) != 1 || v.Task[0].Name != fmt.Sprintf("Page %d", want.task) || v.Task[0].Outcome != "missing" || v.Task[0].Position != 1 {
			return "reply.view.verify.task"
		}
		if v.Task[0].EventID != 0 {
			return "reply.view.verify.task[0].event_id"
		}
	} else if len(v.Task) > 0 {
		return "reply.view.verify.task"
	}
	return ""
}

func timestamp(obj fields, key string) bool {
	stamp := stringField(obj, key)
	t, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil || t.Nanosecond()%1000 != 0 || t.UTC().Format(time.RFC3339Nano) != stamp {
		return false
	}
	obj[key] = "timestamp"
	return true
}

func clock(obj fields) bool {
	work, ok := obj["work"].(fields)
	if !ok {
		return true
	}
	elapsed, err := work["elapsed_us"].(json.Number).Int64()
	if err != nil || elapsed < 0 {
		return false
	}
	work["elapsed_us"] = json.Number("0")
	return work["running_since"] == nil || timestamp(work, "running_since")
}

// Task versions identify the latest task event, including the handoff at
// B9. Check each context independently, even when both trials repeat a read.
func expectedVersion(p position) int64 {
	if p.phase == "A" {
		return [...]int64{
			3, 6, 6, 0, 7,
			3, 12, 12, 0, 13,
			3, 0, 18, 18, 0, 19,
			3, 24, 24, 0, 25,
			3, 30, 30, 0, 31, 0,
		}[p.row-1]
	}
	return [...]int64{
		0, 3, 3, 3, 39, 39, 0, 39, 42,
		43, 0, 45, 45, 45, 45, 0, 48,
		3, 53, 53, 0,
		58, 0, 60, 0,
		59, 0, 64, 0,
		0, 0, 72, 73,
		76, 78, 77, 80, 0, 0, 0,
	}[p.row-1]
}

func progress(c *rpc.SessionContext, want role) string {
	completed, total := int(want.task)-1, 7
	switch want.task {
	case 0:
		completed = 7
		switch c.Checkpoint.EventID {
		case 67:
			completed, total = 9, 9
			if want.action == "session-finish" {
				completed, total = 12, 12
			}
		}
	case 8, 9:
		total = 9
	case 10:
		total = 10
	case 11, 12:
		total = 12
	}
	if c.Completed != completed {
		return "reply.completed"
	}
	if c.Total != total {
		return "reply.total"
	}
	blocked := 0
	if want.task >= 1 && want.task <= 7 || want.task == 11 {
		blocked = total - int(want.task)
	}
	if c.Blocked != blocked {
		return "reply.blocked"
	}
	if len(c.Blockers) != min(blocked, 3) || c.OmittedBlockers != max(0, blocked-3) {
		return "reply.blockers"
	}
	for i, block := range c.Blockers {
		if block.TaskID != want.task+int64(i+1) {
			return fmt.Sprintf("reply.blockers[%d].task_id", i)
		}
		if block.Reason != "Unmet prerequisites" {
			return fmt.Sprintf("reply.blockers[%d].reason", i)
		}
	}
	return ""
}

func taskSummary(id int64) string {
	if id <= 5 {
		return fmt.Sprintf("Page %d", id)
	}
	return [...]string{"Final testing #1", "Full review #1", "Index", "Title", "Full review #2", "Apply changes", "Destination testing"}[id-6]
}

// A3 is the first verify view. The capability must stay consistent across
// both phases, including trials captured before named steps were available.
func (run *trial) ordinarySteps(steps *rpc.ContextNamedSteps, raw fields, p position) string {
	const path = "reply.view.verify.named_steps"
	if p.phase == "A" && p.row == 3 {
		run.namedSteps = steps != nil
	}
	if (steps != nil) != run.namedSteps {
		return path
	}
	if steps == nil {
		return ""
	}
	if len(steps.Recent) != 0 {
		return path + ".recent"
	}
	if p.phase != "B" || p.row != 31 {
		if len(steps.Open) != 0 {
			return path + ".open"
		}
		return ""
	}
	if len(steps.Open) != 1 {
		return path + ".open"
	}
	step := steps.Open[0]
	if step.StepID != 20 {
		return path + ".open[0].step_id"
	}
	if step.Name != "Final testing #2" {
		return path + ".open[0].name"
	}
	if step.TaskID != nil {
		return path + ".open[0].task_id"
	}
	if step.State != "open" {
		return path + ".open[0].state"
	}
	open := raw["named_steps"].(fields)["open"].([]any)
	if _, present := open[0].(fields)["outcome"]; present {
		return path + ".open[0].outcome"
	}
	return ""
}
