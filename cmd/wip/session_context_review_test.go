package main_test

import (
	"fmt"
	"github.com/volkovku/wip/internal/rpc"
	"slices"
	"strings"
	"testing"
)

func TestSessionContextReview(t *testing.T) {
	c := reviewSetup(t)
	defer output(t, c.cmd("server-stop"))
	c.run("task-done", "2")
	suite := strings.Replace(earlyPass, "./ui", "./...", 1)
	first := c.reviewEvent("session-verify", suite)
	decision := c.reviewEvent("session-review", bindSnapshot(changesReport, "A"))
	c.run("correction-add", reviewBatch(decision))
	for i, name := range []string{"Second", "First"} {
		c.run("task-add", "--review-task", "--review-id", fmt.Sprint(decision), "--finding", fmt.Sprint(2-i), "--summary", name)
	}
	review := func(id int64) *rpc.ContextReview {
		t.Helper()
		got := c.view("review", "--task-id", "1")
		if got.ReviewTaskID != id || got.Task.TaskID != 1 || got.View.Review == nil || got.Task.Claim != nil {
			t.Fatal(got)
		}
		return got.View.Review
	}
	r := review(3)
	if r.DecisionID != decision || r.Decision != "changes_requested" || len(r.Findings) != 2 || r.Findings[0].Number != 2 || r.Findings[0].Marker.TaskID != 3 || r.Findings[1].Number != 1 || r.Findings[1].Marker.TaskID != 4 || !slices.Equal(r.Verification, []int64{first}) {
		t.Fatal(r)
	}
	step := strings.TrimSpace(c.run("step-start", "Second", "--review-task", "3", "--actor", "tdd"))
	r = review(3)
	if r.Findings[0].Marker.Status != "active" || fmt.Sprint(r.Findings[0].Marker.Attempt.StepID) != step || r.Findings[0].Marker.Attempt.Actor != "tdd" {
		t.Fatal(r)
	}
	report := correctionPass(decision, 2, "second")
	failed := c.reviewEvent("correction-check", strings.Replace(report, "passed", "failed", 1))
	r = review(3)
	if r.Findings[0].EventID != failed || r.Findings[0].Outcome != "failed" || r.Findings[0].Marker.Status != "open" || r.Findings[0].Marker.Attempt.Outcome != "failed" {
		t.Fatal(r)
	}
	c.run("step-start", "Second", "--review-task", "3", "--actor", "tdd")
	passed := c.reviewEvent("correction-check", report)
	r = review(4)
	if r.Findings[0].EventID != passed || r.Findings[0].Outcome != "passed" || len(r.Verification) != 0 {
		t.Fatal(r)
	}
	c.run("step-start", "First", "--review-task", "4", "--actor", "tdd")
	c.run("correction-check", correctionPass(decision, 1, "first"))
	if got := c.view("review"); got.Action != "verify" || got.Checks.Pending != 1 {
		t.Fatal(got)
	}
	verified := c.reviewEvent("session-verify", strings.Replace(suite, `"A"`, `"B"`, 1))
	c.run("task-add", "--review-task", "--summary", "Review again")
	round := c.startRound(5, "Review again")
	r = review(5)
	if r.Round.TaskID != 5 || r.Round.Attempt.StepID != round || !slices.Equal(r.Verification, []int64{verified}) {
		t.Fatal(r)
	}
	clean := c.reviewEvent("session-review", bindSnapshot(approvalReport, "B"))
	r = review(0)
	if r.DecisionID != clean || r.Decision != "approved" || !r.Current || r.Round.TaskID != 5 || r.Round.Status != "closed" || len(r.Findings) != 0 {
		t.Fatal(r)
	}
	if text := c.run("session-context", "--view", "review"); !strings.Contains(text, "Review again") || !strings.Contains(text, fmt.Sprintf("Decision #%d", clean)) {
		t.Fatal(text)
	}
}

func TestSessionContextReviewEarly(t *testing.T) {
	c := reviewSetup(t)
	defer output(t, c.cmd("server-stop"))
	request := c.reviewEvent("task-review", "1", earlyRequest)
	c.run("task-add", "--review-task", "--summary", "Check focus")
	step := c.startRound(3, "Check focus")
	got := c.view("review", "--task-id", "2")
	r := got.View.Review
	if got.Action != "task-review" || got.ReviewTaskID != 3 || got.Task.TaskID != 2 || r.Target != 1 || r.RequestID != request || r.Round.TaskID != 3 || r.Round.Attempt.StepID != step || r.DecisionID != 0 {
		t.Fatal(got, r)
	}
	c.run("task-reopen", "1", "--reason", "Repeat checks")
	got = c.view("review", "--task-id", "3")
	if got.Action != "start" || got.View.Review.Round == nil || !got.View.Review.Round.Superseded || got.View.Review.Round.Attempt.Outcome != "interrupted" || got.View.Review.Current {
		t.Fatal(got)
	}
	if text := c.run("session-context", "--view", "review", "--task-id", "3"); strings.Contains(text, "request #0") || !strings.Contains(text, "superseded") {
		t.Fatal(text)
	}
	c.run("task-check", "1", earlyPass)
	c.run("task-done", "1")
	request = c.reviewEvent("task-review", "1", earlyRequest)
	replacement := c.view("review", "--task-id", "3")
	if replacement.Action != "task-review" || replacement.Task.TaskID != 3 || !replacement.Task.ReviewSuperseded || replacement.View.Review.RequestID != request || replacement.View.Review.Round != nil {
		t.Fatal(replacement)
	}
	if text := c.run("session-context", "--view", "review", "--task-id", "3"); !strings.Contains(text, fmt.Sprintf("request #%d", request)) || strings.Contains(text, "superseded") {
		t.Fatal(text)
	}
	approval := c.reviewEvent("task-review", "1", reviewReply(request, "A", "approved", "[]"))
	r = c.view("review", "--task-id", "1").View.Review
	if r.DecisionID != approval || r.Target != 1 || r.RequestID != request || r.Round != nil || !r.Current {
		t.Fatal(r)
	}
	c.run("task-start", "2", "--actor", "review")
	got = c.view("review")
	if got.Action != "continue" || got.Task.Claim.Actor != "review" || got.View.Review.Round != nil {
		t.Fatal(got)
	}
}

func TestSessionContextReviewRequestSource(t *testing.T) {
	c := reviewSetup(t)
	defer output(t, c.cmd("server-stop"))
	request := c.reviewEvent("task-review", "1", earlyRequest)
	got := c.view("review", "--task-id", "2")
	if got.Source != nil || got.View.Review.RequestID != request || got.View.Review.Source == nil || got.View.Review.Source.Digest != "A" || got.View.Review.Source.Revision != "base" {
		t.Fatal(got)
	}
	c.saveSnapshot(0, "B")
	got = c.view("review")
	if got.Actor != "agent" || got.View.Review.Current || got.Source.Digest != "B" || got.View.Review.Source.Digest != "A" {
		t.Fatal(got)
	}
}

func TestSessionContextReviewReopenedCorrection(t *testing.T) {
	c := reviewSetup(t)
	defer output(t, c.cmd("server-stop"))
	c.run("task-done", "2")
	c.run("session-verify", strings.Replace(earlyPass, "./ui", "./...", 1))
	decision := c.reviewEvent("session-review", bindSnapshot(changesReport, "A"))
	c.run("correction-add", reviewBatch(decision))
	c.run("task-add", "--review-task", "--review-id", fmt.Sprint(decision), "--finding", "2", "--summary", "Second")
	c.run("task-reopen", "2", "--reason", "Repeat checks")
	c.run("task-done", "2")
	for _, args := range [][]string{nil, {"--task-id", "1"}} {
		got := c.view("review", args...)
		review := got.View.Review
		if got.Action != "correct" || got.ReviewTaskID != 3 || review.DecisionID != decision || review.Current || review.Decision != "changes_requested" || review.Source.Digest != "A" || len(review.Findings) != 2 || review.Findings[0].Number != 2 || review.Findings[0].Marker.TaskID != 3 {
			t.Fatal(got, review)
		}
	}
	c.run("task-add", "--review-task", "--review-id", fmt.Sprint(decision), "--finding", "1", "--summary", "First")
	c.run("step-start", "Second", "--review-task", "3", "--actor", "tdd")
	second := c.reviewEvent("correction-check", correctionPass(decision, 2, "second"))
	c.run("step-start", "First", "--review-task", "4", "--actor", "tdd")
	first := c.reviewEvent("correction-check", correctionPass(decision, 1, "first"))
	checkCompleted := func(action string, round int64) {
		t.Helper()
		for _, args := range [][]string{nil, {"--task-id", "1"}} {
			got := c.view("review", args...)
			review := got.View.Review
			if got.Action != action || got.ReviewTaskID != round || review.DecisionID != decision || review.Current || review.Decision != "changes_requested" || review.Source == nil || *review.Source != (rpc.Source{Revision: "base", Digest: "A"}) || len(review.Findings) != 2 {
				t.Fatal(got, review)
			}
			for i, event := range []int64{second, first} {
				finding := review.Findings[i]
				if finding.Number != int64(2-i) || finding.EventID != event || finding.Outcome != "passed" || finding.Marker == nil || finding.Marker.TaskID != int64(3+i) || finding.Marker.Status != "closed" || finding.Marker.Attempt.Outcome != "succeeded" {
					t.Fatal(finding)
				}
			}
			if round != 0 && (review.Round == nil || review.Round.TaskID != round || review.Round.Status != "open") {
				t.Fatal(review)
			}
		}
	}
	checkCompleted("verify", 0)
	c.run("session-verify", strings.NewReplacer("./ui", "./...", `"A"`, `"B"`).Replace(earlyPass))
	checkCompleted("review", 0)
	c.run("task-add", "--review-task", "--summary", "Review again")
	checkCompleted("review", 5)
	c.startRound(5, "Review again")
	clean := c.reviewEvent("session-review", bindSnapshot(approvalReport, "B"))
	if r := c.view("review").View.Review; r.DecisionID != clean || !r.Current || len(r.Findings) != 0 {
		t.Fatal(r)
	}
}

func TestSessionContextReviewLegacyFindings(t *testing.T) {
	c := reviewSetup(t)
	defer output(t, c.cmd("server-stop"))
	request := c.reviewEvent("task-review", "1", earlyRequest)
	decision := c.reviewEvent("task-review", "1", reviewReply(request, "A", "approved", `["Check focus"]`))
	r := c.view("review", "--task-id", "1").View.Review
	if r.Decision != "approved" || r.DecisionID != decision || r.RequestID != request || len(r.Findings) != 1 || r.Findings[0].Number != 1 || r.Findings[0].Text != "Check focus" || r.Findings[0].Marker != nil {
		t.Fatal(r)
	}
	c.run("task-done", "2")
	c.run("session-verify", strings.Replace(earlyPass, "./ui", "./...", 1))
	legacy := strings.Replace(bindSnapshot(approvalReport, "A"), "[]", `["Check layout","Corrected"]`, 1)
	decision = c.reviewEvent("session-review", legacy)
	got := c.view("review")
	r = got.View.Review
	if got.Action != "session-finish" || r.DecisionID != decision || r.Decision != "approved" || len(r.Findings) != 2 || r.Findings[1].Number != 2 || r.Findings[1].Text != "Corrected" {
		t.Fatal(got, r)
	}
	c.run("session-review", strings.Replace(legacy, "Check layout", strings.Repeat("<界", 4000), 1))
	got = c.view("review")
	if got.View.Omitted["findings"] != 2 || len(got.View.FollowUp) == 0 {
		t.Fatal(got.View)
	}
}
