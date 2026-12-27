package main_test

import (
	"fmt"
	"strings"
	"testing"
)

func (c editorCLI) saveSnapshot(previous int64, source string) int64 {
	c.t.Helper()
	return c.reviewEvent("checkpoint-set", fmt.Sprintf(`{"reporter":"Ada","revision":1,"if_event_id":%d,"base_commit":"base","initial_snapshot":"/missing/start","verified_snapshot":"/missing/%s","verified_digest":"%s","check_refs":[],"environment":{},"next_action":"Review the link contract"}`, previous, source, source))
}

// A delayed reply must match both the verified source and the task attempt.
func TestEarlyReviewAcrossCheckpointAndReopen(t *testing.T) {
	c := newEditor(t, "# Keep links\n## Task 1 Define the contract\n## Task 2 Wire it up\n")
	request := func(source string) int64 {
		t.Helper()
		return c.reviewEvent("task-review", "1", fmt.Sprintf(`{"reporter":"Ada","revision":1,"source_revision":"base","source_digest":"%s","risk":"Check the link contract"}`, source))
	}
	reply := func(requestID int64, source string) string {
		return reviewReply(requestID, source, "approved", "[]")
	}
	stale := func(report string) {
		t.Helper()
		before := c.run("session-history", "--json")
		c.reject("", "task-review", "1", report)
		if c.run("session-history", "--json") != before {
			t.Fatal("a stale early review changed history")
		}
	}
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	first := c.saveSnapshot(0, "A")
	a := request("A")
	second := c.saveSnapshot(first, "B")
	c.expectNext("task-review", `"actor":"agent"`, "fresh task-review", "link contract")
	stale(reply(a, "A"))
	stale(earlyRequest)
	third := c.saveSnapshot(second, "A")
	c.expectNext("task-review", `"actor":"agent"`, "fresh task-review")
	stale(reply(a, "A"))
	a = request("A")
	c.expectNext("task-review", `"actor":"reviewer"`, fmt.Sprintf("Request #%d", a))
	c.saveSnapshot(third, "B")
	stale(reply(a, "A"))
	b := request("B")
	c.run("task-reopen", "1", "--reason", "Recheck the public contract")
	c.run("task-done", "1")
	output(t, c.cmd("server-stop"))
	output(t, c.cmd("server-start"))
	stale(reply(b, "B"))
	current := request("B")
	c.run("task-review", "1", reply(current, "B"))
	c.expectNext("start", `"task_id":2`)
	output(t, c.cmd("server-stop"))
}

// Correcting a finding changes the source. It must not erase the finding,
// even if the worker has already recorded a new checkpoint and passing suite.
func TestFinalCorrectionWithCheckpoint(t *testing.T) {
	c := newEditor(t, "# Keep links\n## Checks\n- Build\n## Task 1 Link handling\n")
	const pass = `{"reporter":"Ada","revision":1,"name":"Build","outcome":"passed","started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:00:09Z","source_revision":"base","source_digest":"%s"}`
	const approve = `{"reporter":"Ben","revision":1,"decision":"approved","findings":[],"source_revision":"base","source_digest":"%s"}`
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "1")
	first := c.saveSnapshot(0, "A")
	c.run("session-verify", fmt.Sprintf(pass, "A"))
	review := c.reviewEvent("session-review", `{"reporter":"Ben","revision":1,"decision":"changes_requested","findings":["Clear a hidden link"],"source_revision":"base","source_digest":"A"}`)
	c.run("correction-add", fmt.Sprintf(`{"reporter":"Ben","revision":1,"review_id":%d,"corrections":[{"finding":1,"location":"reader.go","trigger":"hidden link","check":"Resize"}]}`, review))
	c.saveSnapshot(first, "B")
	c.run("session-verify", fmt.Sprintf(pass, "B"))
	output(t, c.cmd("server-stop"))
	output(t, c.cmd("server-start"))
	c.reject("", "session-review", fmt.Sprintf(approve, "B"))
	c.reject("", "correction-check", fmt.Sprintf(`{"reporter":"Ada","revision":1,"review_id":%d,"finding":1,"name":"Resize","outcome":"passed","started_at":"2026-12-27T09:10:00Z","finished_at":"2026-12-27T09:10:01Z","source_revision":"different","source_digest":"B"}`, review))
	c.run("correction-check", fmt.Sprintf(`{"reporter":"Ada","revision":1,"review_id":%d,"finding":1,"name":"Resize","outcome":"passed","started_at":"2026-12-27T09:10:00Z","finished_at":"2026-12-27T09:10:01Z","source_revision":"base","source_digest":"B"}`, review))
	c.expectNext("verify")
	c.run("session-verify", fmt.Sprintf(pass, "B"))
	c.reject("", "session-review", fmt.Sprintf(approve, "A"))
	c.run("session-review", fmt.Sprintf(approve, "B"))
	c.run("task-reopen", "1", "--reason", "Repeat the launch check")
	c.run("task-done", "1")
	c.run("session-verify", fmt.Sprintf(pass, "B"))
	c.reject("", "session-finish")
	c.run("session-review", fmt.Sprintf(approve, "B"))
	c.run("session-finish")
	output(t, c.cmd("server-stop"))
}
func TestCorrectionSourceUntilRenewedReview(t *testing.T) {
	for _, source := range []string{"B", "C"} {
		t.Run(source, func(t *testing.T) {
			c := reviewSetup(t)
			c.run("task-done", "2")
			suite := strings.Replace(earlyPass, "./ui", "./...", 1)
			c.run("session-verify", suite)
			review := c.reviewEvent("session-review", bindSnapshot(changesReport, "A"))
			c.run("correction-add", reviewBatch(review))
			c.run("correction-check", correctionPass(review, 2, "second"))
			c.run("correction-check", correctionPass(review, 1, "first"))
			c.run("session-verify", suite)
			c.expectNext("verify")
			c.reject("checks", "session-review", bindSnapshot(approvalReport, "A"))
			c.reject("checks", "session-finish")
			if source == "C" {
				c.saveSnapshot(0, "C")
			}
			c.run("session-verify", strings.Replace(suite, `"A"`, `"`+source+`"`, 1))
			c.expectNext("review")
			c.reject("source", "session-review", bindSnapshot(approvalReport, "A"))
			c.run("session-review", bindSnapshot(approvalReport, source))
			c.expectNext("session-finish")
			if source == "C" {
				c.saveSnapshot(c.reviewEvent("checkpoint-show"), "A")
			}
			c.run("session-verify", suite)
			c.expectNext("review")
		})
	}
}

func TestFinalCorrectionCheckpointAuthority(t *testing.T) {
	for _, source := range []string{"B", "C"} {
		t.Run(source, func(t *testing.T) {
			c := reviewSetup(t)
			c.run("task-done", "2")
			suite := strings.Replace(earlyPass, "./ui", "./...", 1)
			c.run("session-verify", suite)
			review := c.reviewEvent("session-review", bindSnapshot(changesReport, "A"))
			c.run("correction-add", reviewBatch(review))
			c.run("correction-check", correctionPass(review, 2, "second"))
			c.run("correction-check", correctionPass(review, 1, "first"))
			c.saveSnapshot(0, source)
			c.run("session-verify", suite)
			output(t, c.cmd("server-stop"))
			output(t, c.cmd("server-start"))
			c.expectNext("verify")
			c.reject("checks", "session-review", bindSnapshot(approvalReport, "A"))
			c.reject("checks", "session-finish")
			if source == "C" {
				c.run("session-verify", strings.Replace(suite, `"A"`, `"B"`, 1))
				c.expectNext("verify")
				c.reject("checks", "session-review", bindSnapshot(approvalReport, "B"))
			}
			c.run("session-verify", strings.Replace(suite, `"A"`, `"`+source+`"`, 1))
			c.expectNext("review")
			c.run("session-review", bindSnapshot(approvalReport, source))
			c.expectNext("session-finish")
			c.run("session-finish")
		})
	}
}

func TestEarlyCorrectionSourceAuthority(t *testing.T) {
	for _, source := range []string{"B", "C"} {
		t.Run(source, func(t *testing.T) {
			c := reviewSetup(t)
			request := c.reviewEvent("task-review", "1", earlyRequest)
			decision := c.reviewEvent("task-review", "1", reviewReply(request, "A", "changes_requested", `["Missing first case","Missing second case"]`))
			c.run("correction-add", reviewBatch(decision))
			c.run("correction-check", correctionPass(decision, 2, "second"))
			c.run("correction-check", correctionPass(decision, 1, "first"))
			if source == "C" {
				c.saveSnapshot(0, "C")
			}
			suite := strings.Replace(earlyPass, "./ui", "./...", 1)
			c.run("session-verify", suite)
			output(t, c.cmd("server-stop"))
			output(t, c.cmd("server-start"))
			c.reject("stale", "task-review", "1", earlyRequest)
			next := c.reviewEvent("task-review", "1", strings.Replace(earlyRequest, `"A"`, `"`+source+`"`, 1))
			c.run("session-verify", suite)
			c.expectNext("task-review", `"actor":"reviewer"`, fmt.Sprintf("Request #%d", next))
			c.reject("stale", "task-review", "1", reviewReply(next, "A", "approved", "[]"))
			c.run("task-review", "1", reviewReply(next, source, "approved", "[]"))
			c.expectNext("start", `"task_id":2`)
			c.run("task-done", "2")
			c.expectNext("verify")
			c.reject("checks", "session-review", bindSnapshot(approvalReport, "A"))
			if source == "C" {
				c.saveSnapshot(c.reviewEvent("checkpoint-show"), "A")
			}
			c.run("session-verify", suite)
			c.expectNext("review")
			c.run("session-review", bindSnapshot(approvalReport, "A"))
			c.expectNext("session-finish")
		})
	}
}

func TestEarlyReviewWithBaseOnlyCheckpoint(t *testing.T) {
	c := reviewSetup(t)
	request := c.reviewEvent("task-review", "1", earlyRequest)
	c.run("checkpoint-set", `{"reporter":"Ada","revision":1,"if_event_id":0,"base_commit":"other","initial_snapshot":"/missing/start","check_refs":[],"environment":{},"next_action":"Review the link contract"}`)
	output(t, c.cmd("server-stop"))
	output(t, c.cmd("server-start"))
	c.reject("source revision", "task-review", "1", reviewReply(request, "A", "approved", "[]"))
	c.expectNext("task-review", `"actor":"agent"`, "fresh task-review", "resize")
	next := c.reviewEvent("task-review", "1", strings.Replace(earlyRequest, "base", "other", 1))
	c.expectNext("task-review", `"actor":"reviewer"`, fmt.Sprintf("Request #%d", next))
	c.run("task-review", "1", strings.Replace(reviewReply(next, "A", "approved", "[]"), "base", "other", 1))
	c.expectNext("start", `"task_id":2`)
}

func TestCheckpointReturnRequiresFreshSuite(t *testing.T) {
	for _, mode := range []string{"ordinary", "early", "final"} {
		t.Run(mode, func(t *testing.T) {
			c := reviewSetup(t)
			suite := strings.Replace(earlyPass, "./ui", "./...", 1)
			c.run("session-verify", suite)
			if mode != "early" {
				c.run("task-done", "2")
			}
			if mode != "ordinary" {
				var review int64
				if mode == "early" {
					request := c.reviewEvent("task-review", "1", earlyRequest)
					review = c.reviewEvent("task-review", "1", reviewReply(request, "A", "changes_requested", `["Missing first case","Missing second case"]`))
				} else {
					review = c.reviewEvent("session-review", bindSnapshot(changesReport, "A"))
				}
				c.run("correction-add", reviewBatch(review))
				c.run("correction-check", correctionPass(review, 2, "second"))
				c.run("correction-check", correctionPass(review, 1, "first"))
			}
			b := c.saveSnapshot(0, "B")
			if mode != "ordinary" {
				c.run("session-verify", suite)
			}
			c.saveSnapshot(b, "A")
			output(t, c.cmd("server-stop"))
			output(t, c.cmd("server-start"))
			if mode == "early" {
				next := c.reviewEvent("task-review", "1", earlyRequest)
				c.run("task-review", "1", reviewReply(next, "A", "approved", "[]"))
				c.run("task-done", "2")
			}
			c.expectNext("verify")
			c.reject("checks", "session-review", bindSnapshot(approvalReport, "A"))
			c.reject("checks", "session-finish")
			if mode != "ordinary" {
				history := c.run("session-history", "--json")
				if strings.Count(history, `"kind":"session-verify"`) != 2 {
					t.Fatal(history)
				}
			}
			c.run("session-verify", suite)
			c.expectNext("review")
			c.run("session-review", bindSnapshot(approvalReport, "A"))
			c.expectNext("session-finish")
			c.run("session-finish")
		})
	}
}

func TestReopenDuringEarlyCorrections(t *testing.T) {
	c := reviewSetup(t)
	request := c.reviewEvent("task-review", "1", earlyRequest)
	decision := c.reviewEvent("task-review", "1", reviewReply(request, "A", "changes_requested", `["Missing first case","Missing second case"]`))
	reopen := func() { c.reject("correction", "task-reopen", "1", "--reason", "Repeat the task") }
	reopen()
	c.run("correction-add", reviewBatch(decision))
	c.run("correction-check", correctionPass(decision, 2, "second"))
	reopen()
	c.run("correction-check", correctionPass(decision, 1, "first"))
	c.expectNext("task-review", `"actor":"agent"`, "fresh task-review", "resize")
	if raw := c.run("session-next"); strings.Contains(raw, fmt.Sprintf("Request #%d", decision)) {
		t.Fatal(raw)
	}
	reopen()
	next := c.reviewEvent("task-review", "1", strings.Replace(earlyRequest, `"A"`, `"B"`, 1))
	c.expectNext("task-review", `"actor":"reviewer"`, fmt.Sprintf("Request #%d", next))
	reopen()
	c.run("task-review", "1", reviewReply(next, "B", "approved", "[]"))
	c.run("task-review", "1", strings.Replace(earlyRequest, `"A"`, `"B"`, 1))
	c.run("task-reopen", "1", "--reason", "New task attempt")
}

func TestCorrectionOnEmptyApprovedPlan(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 One")
	c.run("plan-approve", "--revision", "1")
	c.run("task-delete", "1")
	c.run("plan-approve", "--revision", "2")
	c.expectNext("review", `"total":0`)
	c.run("session-review", strings.Replace(changesReport, `"revision":1`, `"revision":2`, 1))
	c.expectNext("correct", `"total":0`)
	if raw := c.run("session-status", "--json"); !strings.Contains(raw, `"stage":"correct"`) || !strings.Contains(raw, `"total":0`) {
		t.Fatal(raw)
	}
}

func bindSnapshot(report, digest string) string {
	return report[:len(report)-1] + fmt.Sprintf(`,"source_revision":"base","source_digest":"%s"}`, digest)
}
