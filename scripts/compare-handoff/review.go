package main

import (
	"fmt"
	"github.com/volkovku/wip/internal/rpc"
	"slices"
	"time"
)

func (run *trial) review(v *rpc.ContextReview, raw fields, want role) string {
	if v.Revision != 1 {
		return "reply.view.review.revision"
	}
	if v.Target != 0 {
		return "reply.view.review.target"
	}
	if v.RequestID != 0 {
		return "reply.view.review.request_id"
	}
	if want.task != 10 && v.Round != nil {
		return "reply.view.review.round"
	}
	if want.task == 0 && (v.Source != nil || v.Decision != "") {
		return "reply.view.review.source"
	}
	var verification []int64
	switch want.task {
	case 0, 8:
		verification = []int64{47, 40}
	case 10:
		verification = []int64{70, 69}
	}
	if !slices.Equal(v.Verification, verification) {
		return "reply.view.review.verification"
	}
	if v.Current != (want.task == 8) {
		return "reply.view.review.current"
	}
	if want.task == 0 {
		if v.DecisionID != 0 || len(v.Findings) != 0 {
			return "reply.view.review.decision_id"
		}
		return ""
	}
	if v.DecisionID != 56 || v.Decision != "changes_requested" {
		return "reply.view.review.decision_id"
	}
	if v.Source == nil || v.Source.Revision != "reader-start" || v.Source.Digest != run.testingDigest {
		return "reply.view.review.source"
	}
	if len(v.Findings) != 2 {
		return "reply.view.review.findings"
	}
	for i, finding := range v.Findings {
		path := fmt.Sprintf("reply.view.review.findings[%d]", i)
		if finding.Number != int64(2-i) {
			return path + ".number"
		}
		marker := finding.Marker
		if marker == nil || marker.TaskID != int64(8+i) {
			return path + ".marker.task_id"
		}
		if marker.Summary != taskSummary(marker.TaskID) {
			return path + ".marker.summary"
		}
		if finding.Text != [2]string{"Append index", "Replace draft title"}[i] {
			return path + ".text"
		}
		if marker.Superseded {
			return path + ".marker.superseded"
		}
		if marker.TaskID >= want.task {
			if marker.Status != "open" || marker.Attempt != nil || finding.EventID != 0 || finding.Outcome != "" {
				return path + ".marker"
			}
			continue
		}
		if finding.EventID != int64(62+4*i) {
			return path + ".event_id"
		}
		if finding.Outcome != "passed" || marker.Status != "closed" {
			return path + ".outcome"
		}
		if marker.Attempt == nil || marker.Attempt.StepID != int64(18+i) {
			return path + ".marker.attempt.step_id"
		}
		if marker.Attempt.Actor != "tdd" || marker.Attempt.Outcome != "succeeded" {
			return path + ".marker.attempt"
		}
		start, _ := time.Parse(time.RFC3339Nano, marker.Attempt.StartedAt)
		finish, _ := time.Parse(time.RFC3339Nano, marker.Attempt.FinishedAt)
		if finish.Before(start) {
			return path + ".marker.attempt.finished_at"
		}
		attempt := raw["findings"].([]any)[i].(fields)["marker"].(fields)["attempt"].(fields)
		for _, key := range []string{"started_at", "finished_at"} {
			if !timestamp(attempt, key) {
				return path + ".marker.attempt." + key
			}
		}
	}
	if want.task == 10 && (v.Round == nil || v.Round.TaskID != 10 || v.Round.Summary != taskSummary(10) || v.Round.Status != "open" || v.Round.Attempt != nil || v.Round.Superseded) {
		return "reply.view.review.round"
	}
	return ""
}

func (run *trial) delivery(v *rpc.ContextDelivery, raw fields, want role) string {
	if v.Revision != 1 {
		return "reply.view.delivery.revision"
	}
	if v.ReviewID != 75 {
		return "reply.view.delivery.review_id"
	}
	if v.Apply.TaskID != 11 {
		return "reply.view.delivery.apply.task_id"
	}
	if v.Testing.TaskID != 12 {
		return "reply.view.delivery.testing.task_id"
	}
	if v.Apply.Summary != taskSummary(11) {
		return "reply.view.delivery.apply.summary"
	}
	if v.Testing.Summary != taskSummary(12) {
		return "reply.view.delivery.testing.summary"
	}
	if v.Testing.Attempt != nil {
		return "reply.view.delivery.testing.attempt"
	}
	if len(v.Testing.Previous) != 0 {
		return "reply.view.delivery.testing.previous"
	}
	if len(v.Apply.Previous) != 0 {
		return "reply.view.delivery.apply.previous"
	}
	if want.task == 11 {
		if v.Apply.Status != "open" || v.Apply.Attempt != nil || v.Testing.Status != "blocked" {
			return "reply.view.delivery.apply"
		}
	} else {
		if v.Apply.Status != "closed" || v.Apply.Attempt == nil || v.Apply.Attempt.StepID != 24 || v.Apply.Attempt.Actor != "lead" || v.Apply.Attempt.Outcome != "succeeded" {
			return "reply.view.delivery.apply.attempt"
		}
		if v.Testing.Status != "open" || v.Testing.Attempt != nil {
			return "reply.view.delivery.testing"
		}
	}
	return run.destination(raw, "destination", "reply.view.delivery")
}

func (run *trial) deliveryTask(t *rpc.TaskSummary, raw fields, path string, want role) string {
	d := t.Delivery
	if d == nil || d.ReviewID != 75 {
		return path + ".delivery.review_id"
	}
	if d.StepID != want.step {
		return path + ".delivery.step_id"
	}
	data := raw["delivery"].(fields)
	if d.ElapsedUS != 0 {
		return path + ".delivery.elapsed_us"
	}
	if d.FinishedAt != "" || d.Outcome != "" {
		return path + ".delivery.finished_at"
	}
	if want.step == 0 && (d.StartedAt != "" || d.Actor != "") {
		return path + ".delivery.started_at"
	}
	if want.step > 0 && (d.Actor != want.actor || !timestamp(data, "started_at")) {
		return path + ".delivery.started_at"
	}
	return run.destination(data, "destination", path+".delivery")
}
