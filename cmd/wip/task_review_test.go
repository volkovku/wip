package main_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

const earlyRequest = `{"reporter":"Ada","revision":1,"source_revision":"base","source_digest":"A","risk":"Check <resize> selection"}`
const earlyPlan = "# Goal\n## Checks\n- go test ./...\n## Task 1 First\n### Checks\n- go test ./ui\n## Task 2 Next"
const earlyPass = `{"reporter":"Ada","revision":1,"name":"go test ./ui","outcome":"passed","started_at":"2026-01-01T10:00:00Z","finished_at":"2026-01-01T10:00:01Z","source_revision":"base","source_digest":"A"}`

func reviewSetup(t *testing.T) editorCLI {
	t.Helper()
	c := newEditor(t, earlyPlan)
	c.run("plan-approve", "--revision", "1")
	c.run("task-check", "1", earlyPass)
	c.run("task-done", "1")
	return c
}

func (c editorCLI) reviewEvent(args ...string) int64 {
	c.t.Helper()
	raw := c.run(append(args, "--json")...)
	var result struct {
		EventID int64 `json:"event_id"`
	}
	if err := json.Unmarshal([]byte(raw), &result); err != nil || result.EventID <= 0 {
		c.t.Fatal(raw)
	}
	return result.EventID
}

func (c editorCLI) expectNext(action string, details ...string) {
	c.t.Helper()
	raw := c.run("session-next", "--json")
	for _, part := range append(details, `"action":"`+action+`"`) {
		if !strings.Contains(raw, part) {
			c.t.Fatal(raw)
		}
	}
}

func reviewReply(request int64, source, decision, findings string) string {
	return fmt.Sprintf(`{"reporter":"Lin","revision":1,"source_revision":"base","source_digest":"%s","request_id":%d,"decision":"%s","findings":%s}`, source, request, decision, findings)
}

func TestEarlyReviewReply(t *testing.T) {
	c := reviewSetup(t)
	old := c.reviewEvent("task-review", "1", earlyRequest)
	current := c.reviewEvent("task-review", "1", strings.Replace(earlyRequest, "resize", "focus", 1))
	approve := reviewReply(current, "A", "approved", "[]")
	before := c.run("session-history", "--json")
	c.reject("stale", "task-review", "1", reviewReply(old, "A", "approved", "[]"))
	c.reject("stale", "task-review", "1", reviewReply(current, "B", "approved", "[]"))
	c.reject("stale", "task-review", "1", strings.Replace(approve, "base", "different", 1))
	bad := c.cmd("task-review", "1", "-", "--session-id", c.id)
	bad.Stdin = strings.NewReader(reviewReply(current, "A", "changes_requested", "[]"))
	failure(t, bad, "invalid task review report")
	if raw := c.run("session-history", "--json"); raw != before {
		t.Fatal(raw)
	}
	c.reviewEvent("task-review", "1", approve)
	c.reject("stale", "task-review", "1", approve)
	c.expectNext("start", `"task_id":2`)
	if raw := c.run("task-show", "1"); !strings.Contains(raw, "Lin") || !strings.Contains(raw, "approved") {
		t.Fatal(raw)
	}
	if raw := c.run("session-history", "1", "--json"); strings.Count(raw, `"kind":"task-review"`) != 3 || !strings.Contains(raw, `"decision":"approved"`) {
		t.Fatal(raw)
	}
	c.run("task-done", "2")
	c.expectNext("verify")
	c.reject("checks", "session-finish")
	c.run("session-verify", strings.Replace(earlyPass, "./ui", "./...", 1))
	c.expectNext("review")
	c.reject("Review", "session-finish")
}

func reviewBatch(review int64) string {
	return fmt.Sprintf(`{"reporter":"Lead","revision":1,"review_id":%d,"corrections":[{"finding":2,"location":"ui/second.go","trigger":"second press","check":"go test ./second"},{"finding":1,"location":"ui/first.go","trigger":"first press","check":"go test ./first"}]}`, review)
}

func correctionPass(review int64, finding int, name string) string {
	return fmt.Sprintf(`{"reporter":"Ada","revision":1,"review_id":%d,"finding":%d,"name":"go test ./%s","outcome":"passed","started_at":"2026-01-01T10:00:00Z","finished_at":"2026-01-01T10:00:01Z","source_revision":"base","source_digest":"B"}`, review, finding, name)
}

func TestFinalReviewCorrections(t *testing.T) {
	c := reviewSetup(t)
	c.run("task-done", "2")
	suite := strings.Replace(earlyPass, "./ui", "./...", 1)
	c.run("session-verify", suite)
	decision := c.reviewEvent("session-review", bindSnapshot(changesReport, "A"))
	c.expectNext("correct", `Fix \u003cresize\u003e`)
	c.reject("Correct", "session-review", bindSnapshot(approvalReport, "B"))
	c.reviewEvent("correction-add", reviewBatch(decision))
	c.reject("Correct", "session-review", bindSnapshot(approvalReport, "B"))
	c.reject("Correct", "session-finish")
	c.reviewEvent("correction-check", correctionPass(decision, 2, "second"))
	c.run("session-verify", strings.Replace(suite, `"A"`, `"B"`, 1))
	c.reject("Correct", "session-review", bindSnapshot(approvalReport, "B"))
	c.reviewEvent("correction-check", correctionPass(decision, 1, "first"))
	c.expectNext("verify")
	c.reject("checks", "session-review", bindSnapshot(approvalReport, "B"))
	c.reject("checks", "session-finish")
	output(t, c.cmd("server-stop"))
	url := strings.TrimSuffix(strings.TrimSpace(output(t, c.cmd("server-start"))), "/rpc") + "/dashboard/session/" + c.id
	c.expectNext("verify")
	dashboardPage(t, url, 200, "ui/second.go", "ui/first.go", "go test ./second", "Fix &lt;resize&gt;")
	c.run("session-verify", strings.Replace(suite, `"A"`, `"B"`, 1))
	c.expectNext("review")
	c.reject("Review", "session-finish")
	c.reviewEvent("session-review", bindSnapshot(approvalReport, "B"))
	c.expectNext("session-finish")
	c.run("session-finish")
	if raw := c.run("session-history", "--json"); strings.Count(raw, `"kind":"session-review"`) != 2 || strings.Count(raw, `"kind":"correction-check"`) != 2 || strings.Count(raw, `"kind":"session-verify"`) != 3 {
		t.Fatal(raw)
	}
}

func TestEarlyReviewCorrections(t *testing.T) {
	c := reviewSetup(t)
	request := c.reviewEvent("task-review", "1", earlyRequest)
	decision := c.reviewEvent("task-review", "1", reviewReply(request, "A", "changes_requested", `["Missing first case","Missing second case"]`))
	c.expectNext("correct", "Missing first case")
	c.reject("Correct", "session-review", approvalReport)
	c.reject("correction", "task-review", "1", earlyRequest)
	c.reject("correction", "correction-add", reviewBatch(request))
	c.reject("correction", "correction-add", strings.Replace(reviewBatch(decision), `"finding":2`, `"finding":3`, 1))
	c.reject("correction", "correction-add", strings.Replace(reviewBatch(decision), `"finding":2`, `"finding":1`, 1))
	before := c.run("plan-export")
	c.reviewEvent("correction-add", reviewBatch(decision))
	c.reject("correction", "correction-add", reviewBatch(decision))
	if after := c.run("plan-export"); after != before {
		t.Fatal(after)
	}
	c.expectNext("correct", "ui/second.go", "ui/first.go")
	for _, raw := range []string{c.run("task-show", "1"), c.run("session-next"), c.run("task-show", "1", "--json")} {
		if !strings.Contains(raw, "ui/second.go") || strings.Index(raw, "ui/first.go") < strings.Index(raw, "ui/second.go") || !strings.Contains(raw, "second press") || !strings.Contains(raw, "go test ./first") {
			t.Fatal(raw)
		}
	}
	c.reject("correction", "correction-check", correctionPass(decision, 1, "first"))
	c.reject("correction", "correction-check", correctionPass(decision, 2, "first"))
	c.reviewEvent("correction-check", strings.Replace(correctionPass(decision, 2, "second"), "passed", "failed", 1))
	c.expectNext("correct", "ui/second.go")
	c.reviewEvent("correction-check", correctionPass(decision, 2, "second"))
	c.reject("correction", "correction-check", correctionPass(decision, 2, "second"))
	c.reject("correction", "task-review", "1", earlyRequest)
	c.expectNext("correct", "ui/first.go")
	output(t, c.cmd("server-stop"))
	url := strings.TrimSuffix(strings.TrimSpace(output(t, c.cmd("server-start"))), "/rpc") + "/dashboard/session/" + c.id
	c.expectNext("correct", "ui/first.go")
	dashboardPage(t, url, 200, "ui/first.go", "ui/second.go", "first press", "go test ./second", "passed")
	dashboardPage(t, url+"/activity", 200, "go test ./second", "passed", "failed")
	raw := c.run("session-history", "1", "--json")
	if strings.Count(raw, `"kind":"correction-add"`) != 1 || strings.Count(raw, `"kind":"correction-check"`) != 2 || !strings.Contains(raw, "Missing first case") {
		t.Fatal(raw)
	}
	c.reviewEvent("correction-check", correctionPass(decision, 1, "first"))
	c.expectNext("task-review", "resize")
	c.reject("stale", "task-review", "1", earlyRequest)
	c.reject("stale", "task-review", "1", reviewReply(request, "A", "approved", "[]"))
	next := c.reviewEvent("task-review", "1", strings.Replace(earlyRequest, `"A"`, `"B"`, 1))
	c.reviewEvent("task-review", "1", reviewReply(next, "B", "approved", "[]"))
	c.expectNext("start", `"task_id":2`)
}

func TestEarlyReviewRequest(t *testing.T) {
	c := reviewSetup(t)
	c.expectNext("start", `"task_id":2`)
	c.reject("closed", "task-review", "2", earlyRequest)
	c.reject("revision", "task-review", "1", strings.Replace(earlyRequest, `"revision":1`, `"revision":2`, 1))
	event := c.reviewEvent("task-review", "1", earlyRequest)
	c.expectNext("task-review", `"task_id":1`, "resize", fmt.Sprintf("#%d", event))
	c.reject("review", "session-finish")
	c.reject("review", "session-review", approvalReport)
	c.reject("review", "task-review", "1", earlyRequest)
	for _, raw := range []string{c.run("task-show", "1"), c.run("session-history", "1"), c.run("session-status")} {
		if !strings.Contains(raw, "resize") {
			t.Fatal(raw)
		}
	}
	if raw := c.run("session-history", "1", "--json"); strings.Count(raw, `"kind":"task-review"`) != 1 || !strings.Contains(raw, `"source_digest":"A"`) {
		t.Fatal(raw)
	}
	output(t, c.cmd("server-stop"))
	url := strings.TrimSuffix(strings.TrimSpace(output(t, c.cmd("server-start"))), "/rpc") + "/dashboard/session/" + c.id
	c.expectNext("task-review", `"task_id":1`)
	dashboardPage(t, url, 200, "Check &lt;resize&gt; selection", "Ada", "Source digest · A")
}
