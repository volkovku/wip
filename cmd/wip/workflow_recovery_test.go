package main_test

import (
	"fmt"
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
	stale(reply(a, "A"))
	stale(earlyRequest)
	third := c.saveSnapshot(second, "A")
	stale(reply(a, "A"))
	a = request("A")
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
func bindSnapshot(report, digest string) string {
	return report[:len(report)-1] + fmt.Sprintf(`,"source_revision":"base","source_digest":"%s"}`, digest)
}
