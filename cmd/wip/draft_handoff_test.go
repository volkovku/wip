package main_test

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestDraftStatusWithEscapedBlocker(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 1 First")
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("session-verify", strings.Replace(failedCheck, "Check the highlight and counter.", strings.Repeat("<", 1200), 1))
	c.run("plan-draft")
	feedback := strings.Repeat("&", 1024)
	c.run("plan-reject", "--revision", "2", "--reason", feedback)
	blocker := strings.Repeat("<", 1024)
	c.run("checkpoint-set", `{"reporter":"Ada","revision":1,"if_event_id":0,"base_commit":"example-42","initial_snapshot":"/missing/start","check_refs":[],"environment":{},"blocker":"`+blocker+`"}`)
	var status struct {
		Workflow struct {
			Revision int
			Stage    string
			Reason   string
			Draft    struct {
				Revision int
				Approval string
				Reason   string
			}
			OmittedReports int    `json:"omitted_reports"`
			ReportsHint    string `json:"reports_hint"`
		}
	}
	raw := c.run("session-status", "--json")
	if err := json.Unmarshal([]byte(raw), &status); err != nil {
		t.Fatal(err)
	}
	w := status.Workflow
	if w.Revision != 1 || w.Stage != "blocked" || !strings.Contains(w.Reason, "checkpoint-set") || !strings.Contains(w.Reason, strings.Repeat("<", 100)) || w.Draft.Revision != 2 || w.Draft.Approval != "rejected" || !strings.HasPrefix(w.Draft.Reason, "&&") || w.OmittedReports != 1 || w.ReportsHint != "session-history" {
		t.Fatal(w)
	}
	if !strings.Contains(c.run("plan-preview"), strings.Repeat("&amp;", 1024)) || !strings.Contains(c.run("checkpoint-show"), blocker) {
		t.Fatal("missing full reason")
	}
}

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
