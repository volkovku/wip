package main_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestReviewTaskDecisionBoundary(t *testing.T) {
	t.Parallel()
	c := reviewSetup(t)
	defer output(t, c.cmd("server-stop"))
	c.run("task-done", "2")
	suite := strings.Replace(earlyPass, "./ui", "./...", 1)
	c.run("session-verify", suite)
	c.run("task-add", "--review-task", "--summary", "Full review #1")
	origin := strings.TrimSuffix(strings.TrimSpace(output(t, c.cmd("server-start"))), "/rpc")
	plan := origin + "/dashboard/session/" + c.id + "/plan"
	preview := c.run("plan-preview")
	unchanged := func() {
		t.Helper()
		if page := dashboardPage(t, plan+"?revision=latest", 200, "Revision 1 · Approval approved"); strings.Contains(page, "Approve plan") || c.run("plan-preview") != preview || strings.Contains(c.run("session-next", "--json"), `"draft"`) {
			t.Fatal("an in-scope correction changed the plan")
		}
	}
	unchanged()
	decision := c.reviewEvent("session-review", bindSnapshot(changesReport, "A"))
	c.run("correction-add", reviewBatch(decision))
	for _, finding := range []int{2, 1} {
		c.run("task-add", "--review-task", "--summary", fmt.Sprintf("Fix %d", finding), "--review-id", fmt.Sprint(decision), "--finding", fmt.Sprint(finding))
	}
	unchanged()
	c.run("correction-check", correctionPass(decision, 2, "second"))
	c.run("correction-check", correctionPass(decision, 1, "first"))
	c.expectNext("verify")
	step := strings.TrimSpace(c.run("step-start", "Final testing #2"))
	c.run("session-verify", strings.Replace(suite, `"A"`, `"B"`, 1))
	c.run("step-finish", step, "--outcome", "succeeded")
	c.run("task-add", "--review-task", "--summary", "Full review #2")
	c.expectNext("review", `"review_task_id":6`)
	unchanged()
	c.run("session-review", bindSnapshot(`{"reporter":"Lin","revision":1,"decision":"changes_requested","findings":["Conflicting keyboard behavior"]}`, "B"))
	c.run("session-pause", "--reason", "Choose whether Escape clears the selection or closes the panel")
	c.run("plan-edit", "--description", "Clear the selection with Escape and keep the panel open. Closing the panel instead keeps the selection and hides the panel.")
	c.run("task-add", "--summary", "Handle Escape in the open panel")
	c.run("criterion-add", "7", "Escape clears the selection and leaves the panel open.")
	c.expectNext("session-resume", `"revision":1`, `"draft"`)
	if validation := c.run("plan-validate", "--json"); !strings.Contains(validation, `"status":"ready"`) {
		t.Fatal(validation)
	}
	dashboardPage(t, plan+"?revision=latest", 200, "Approve plan", "Clear the selection", "Closing the panel instead")
	if page := dashboardPage(t, plan+"?revision=1", 200, "Approval approved"); strings.Contains(page, "Approve plan") {
		t.Fatal("a pending draft exposed approval on the original plan")
	}
}

func TestDeliveryEarlyReview(t *testing.T) {
	t.Parallel()
	c := reviewSetup(t)
	defer output(t, c.cmd("server-stop"))
	c.run("task-done", "2")
	suite := strings.Replace(earlyPass, "./ui", "./...", 1)
	c.run("session-verify", suite)
	c.run("session-review", bindSnapshot(approvalReport, "A"), "--delivery", "/missing")
	before := c.run("session-export")
	c.expectNext("step-start", "Apply changes")
	request := c.reviewEvent("task-review", "1", earlyRequest)
	c.run("task-add", "--review-task", "--summary", "Early review #1")
	c.expectNext("task-review", `"review_task_id":5`)
	c.run("session-status", "--json")
	c.exportSession()
	c.reviewEvent("task-review", "1", reviewReply(request, "A", "approved", "[]"))
	c.expectNext("step-start", "Apply changes")
	request = c.reviewEvent("task-review", "1", strings.Replace(earlyRequest, "resize", "focus", 1))
	c.run("task-add", "--review-task", "--summary", "Early review #2")
	decision := c.reviewEvent("task-review", "1", reviewReply(request, "A", "changes_requested", `["One","Two"]`))
	c.run("correction-add", reviewBatch(decision))
	c.run("task-add", "--review-task", "--summary", "Fix two", "--review-id", fmt.Sprint(decision), "--finding", "2")
	c.expectNext("correct")
	c.run("session-status", "--json")
	c.exportSession()
	c.run("correction-check", correctionPass(decision, 2, "second"))
	c.run("correction-check", correctionPass(decision, 1, "first"))
	risk := strings.NewReplacer("resize", "focus", `"A"`, `"B"`).Replace(earlyRequest)
	request = c.reviewEvent("task-review", "1", risk)
	c.reviewEvent("task-review", "1", reviewReply(request, "B", "approved", "[]"))
	c.expectNext("verify")
	c.run("session-verify", strings.Replace(suite, `"A"`, `"B"`, 1))
	c.expectNext("review")
	c.run("session-review", bindSnapshot(approvalReport, "B"), "--delivery", "/missing")
	c.reject("stale", "step-start", "Apply changes", "--delivery-task", "3", "--actor", "lead")
	c.expectNext("step-start", "Apply changes")
	if before == c.run("session-export") {
		t.Fatal("review and correction evidence missing")
	}
}

func TestDeliveryStableExport(t *testing.T) {
	t.Parallel()
	c := newEditor(t, "# Goal\n## Task 1 One")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	c.run("session-review", bindSnapshot(approvalReport, "A"), "--delivery", "/missing")
	c.run("step-start", "Apply changes", "--delivery-task", "2", "--actor", "lead")
	before := c.run("session-export")
	// Cross a whole-second display boundary while the delivery step stays open.
	time.Sleep(time.Second)
	if c.run("session-export") != before {
		t.Fatal("elapsed wall time changed the export without a workflow event")
	}
}
