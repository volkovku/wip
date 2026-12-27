package main_test

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"
)

// The proposed dependency belongs only to the draft. Validation and import
// must see it, while task execution still uses the approved checkpoint.
func TestDraftValidationDuringHandoff(t *testing.T) {
	c := newEditor(t, earlyPlan)
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-start", "1")
	c.run("task-check", "1", earlyPass)
	blocked := c.reviewEvent("checkpoint-set", `{"reporter":"Ada","revision":1,"if_event_id":0,"base_commit":"base","initial_snapshot":"/missing/start","verified_snapshot":"/missing/B","verified_digest":"B","check_refs":[],"environment":{},"blocker":"Waiting for the resize fixture"}`)

	c.run("plan-draft")
	c.run("dependency-add", "1", "--requires", "2")
	path := c.cmd("server-state").Dir + "/replacement.md"
	if err := os.WriteFile(path, []byte(strings.TrimSuffix(earlyPlan, "\n## Task 2 Next")), 0600); err != nil {
		t.Fatal(err)
	}
	history := c.run("session-history", "--json")
	c.reject("Task 1 Requires Task 2", "plan-validate", path)
	c.reject("not found", "plan-import", path)
	if c.run("session-history", "--json") != history {
		t.Fatal("an unsuccessful check of the draft changed workflow history")
	}
	c.expectNext("blocked", "resize fixture")
	c.reject("blocked", "task-done", "1")
	c.reject("resize fixture", "session-finish")

	var draft struct{ Revision int64 }
	if err := json.Unmarshal([]byte(c.run("plan-export", "--json")), &draft); err != nil || draft.Revision <= 1 {
		t.Fatal("expected a pending revision", draft, err)
	}
	c.run("plan-discard", "--revision", strconv.FormatInt(draft.Revision, 10))
	c.run("plan-validate", path)
	c.expectNext("blocked", "resize fixture")
	c.saveSnapshot(blocked, "B")
	c.reject("go test ./ui", "task-done", "1")
	c.run("task-check", "1", strings.Replace(earlyPass, `"A"`, `"B"`, 1))
	c.run("task-done", "1")

	revision := strings.TrimSpace(c.run("plan-import", path))
	c.expectNext("start", `"task_id":2`, `"completed":1`)
	c.run("plan-approve", "--revision", revision)
	c.expectNext("verify", `"completed":1`, `"total":1`)
}
