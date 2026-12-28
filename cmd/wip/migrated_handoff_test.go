package main_test

import (
	"encoding/json"
	"strings"
	"testing"
)

// A coordinator imports a checklist, adds a dependent task and assigns it a
// legacy criterion. A second agent must see the same obligations after restart.
func TestMigratedPlanHandoff(t *testing.T) {
	c := newEditor(t, `# Restore navigation
## Shared constraints
- Support narrow terminals.
## Acceptance criteria
- Keep the second link visible.
## Implementation
- [ ] Prepare two links
`)
	defer output(t, c.cmd("server-stop"))

	c.run("task-add", "--summary", "Resize the reader", "--requires", "1")
	c.run("criterion-map", "1", "--task-id", "2", "--revision", "2")
	c.run("plan-approve", "--revision", "3")
	c.run("task-block", "1", "--reason", "Waiting for a fixture")
	c.expectNext("blocked")
	c.run("plan-edit", "--goal", "Replace navigation")
	output(t, c.cmd("server-stop"))
	output(t, c.cmd("server-start"))

	var scope struct {
		Goal     string
		Revision int
	}
	raw := c.run("plan-show", "--json")
	if err := json.Unmarshal([]byte(raw), &scope); err != nil || scope.Goal != "Restore navigation" || scope.Revision != 3 {
		t.Fatal(raw, err)
	}
	c.run("plan-discard", "--revision", "4")
	c.run("task-unblock", "1")
	c.run("task-done", "1")
	c.reject("criterion_id 1", "task-done", "2")
	c.run("task-check", "2", `{"reporter":"Ada","revision":3,"criterion_id":1,"name":"Resize","outcome":"passed","started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:00:01Z","source_revision":"base","source_digest":"B"}`)
	c.run("task-done", "2")
	c.run("session-review", `{"reporter":"Lin","revision":3,"decision":"approved","findings":[],"source_revision":"base","source_digest":"B"}`)
	c.run("session-finish")

	report := c.run("session-export")
	for _, text := range []string{"Restore navigation", "Support narrow terminals", "Resize the reader", "Keep the second link visible", "Lin"} {
		if !strings.Contains(report, text) {
			t.Fatalf("missing %q in exported session:\n%s", text, report)
		}
	}
}
