package main_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func TestPlanEditBeforeTasks(t *testing.T) {
	c := newEditor(t, "")
	defer output(t, c.cmd("server-stop"))
	const goal = "Preserve link selection on resize"
	const description = "Keep the second <link> selected.\nSee https://example.invalid/issue"
	if got := c.run("session-next", "--json"); !strings.Contains(got, `"goal":"Issue goal"`) {
		t.Fatal(got)
	}
	c.reject("no plan", "plan-edit", "--description", description)
	raw := c.run("plan-edit", "--goal", goal, "--description", description, "--json")
	var result rpc.PlanRevision
	if err := json.Unmarshal([]byte(raw), &result); err != nil || result.SessionID != c.id || result.ProjectID != "editor" || result.Revision != 1 || result.Approval != "pending" {
		t.Fatal(raw, err)
	}
	const body = "# " + goal + "\n" + description + "\n"
	if got := c.run("plan-export"); got != "<!-- wip: no tasks -->\n<!-- wip: revision 1, approval pending -->\n\n"+body {
		t.Fatal(got)
	}
	preview := c.run("plan-preview")
	if !strings.Contains(preview, "<h1>"+goal+"</h1>") || !strings.Contains(preview, "<pre>Keep the second &lt;link&gt; selected.\nSee https://example.invalid/issue</pre>") || strings.Contains(preview, "<section>") {
		t.Fatal(preview)
	}
	if got := c.run("session-status", "--json"); !strings.Contains(got, `"value":"Issue goal\nExtra details"`) || !strings.Contains(got, `"total":0`) {
		t.Fatal(got)
	}
	if got := c.run("task-add", "--summary", "Resize"); got != "1\n" {
		t.Fatal(got)
	}
	if got := c.run("plan-export"); got != "<!-- wip: revision 2, approval pending -->\n\n"+body+"\n## Task 1 Resize\n" {
		t.Fatal(got)
	}
	c.run("plan-approve", "--revision", "2")
	if got := c.run("session-next", "--json"); !strings.Contains(got, `"goal":"`+goal+`"`) {
		t.Fatal(got)
	}
}

func TestPlanEditDraft(t *testing.T) {
	const original = "# Original\nOld scope\n\n## Requirement 2\nKeep the target\n\n## Task 4 First\n\n## Task 9 Second\n\n### Requires\n- 4\n"
	c := newEditor(t, original)
	defer output(t, c.cmd("server-stop"))
	c.run("plan-approve", "--revision", "1")
	c.run("task-done", "4")
	earlier := c.run("plan-preview", "--revision", "1")
	first := c.run("task-show", "4", "--json")
	second := c.run("task-show", "9", "--json")
	if !strings.Contains(first, `"status":"closed"`) || !strings.Contains(second, `"status":"open"`) {
		t.Fatal(first, second)
	}
	checkActive := func() {
		t.Helper()
		if got := c.run("session-next", "--json"); !strings.Contains(got, `"goal":"Original"`) || !strings.Contains(got, `"revision":1,"approval":"approved"`) {
			t.Fatal(got)
		}
		if c.run("task-show", "4", "--json") != first || c.run("task-show", "9", "--json") != second {
			t.Fatal("draft changed task status, dependencies or versions")
		}
	}
	before := c.run("session-history", "--json")
	for _, args := range [][]string{{"plan-edit"}, {"plan-edit", "--goal", "   "}, {"plan-edit", "--goal", "first\nsecond"}} {
		if _, err := c.cmd(append(args, "--session-id", c.id)...).Output(); err == nil {
			t.Fatalf("accepted %q", args)
		}
	}
	for _, description := range []string{"## Task 1 Hidden", "## Checks\n- Build", "~~~\nUnfinished", "## Implementation\n- [ ] Hidden"} {
		c.reject("invalid plan", "plan-edit", "--description", description)
	}
	if got := c.run("session-history", "--json"); got != before {
		t.Fatal(got)
	}
	if got := c.run("plan-edit", "--goal", "New goal"); got != "2 pending\n" {
		t.Fatal(got)
	}
	if got := c.run("plan-export"); !strings.HasSuffix(got, "# New goal\nOld scope\n"+strings.SplitN(original, "\n", 3)[2]) {
		t.Fatal(got)
	}
	c.run("plan-reject", "--revision", "2", "--reason", "Narrow the scope")
	checkActive()
	if got := c.run("plan-preview"); !strings.Contains(got, "Narrow the scope") {
		t.Fatal(got)
	}
	c.run("plan-discard", "--revision", "2")
	checkActive()
	if got := c.run("plan-preview"); got != earlier {
		t.Fatal(got)
	}
	c.run("plan-edit", "--description=")
	if got := c.run("plan-export"); !strings.Contains(got, "# Original\n\n## Requirement 2") || strings.Contains(got, "Old scope") {
		t.Fatal(got)
	}
	c.run("plan-edit", "--goal", "Preserve selection", "--description", "Keep <link> visible.\r\nOnly on resize.")
	checkActive()
	output(t, c.cmd("server-stop"))
	base := strings.TrimSpace(output(t, c.cmd("server-start")))
	url := strings.TrimSuffix(base, "/rpc") + "/dashboard/session/" + c.id
	checkActive()
	dashboardPage(t, url, 200, "Plan 1 approved", "Draft 4 pending", "1 of 2 complete")
	preview := c.run("plan-preview")
	if got := dashboardPage(t, url+"/plan?revision=latest", 200, "Preserve selection", "Keep &lt;link&gt; visible.\nOnly on resize."); previewContent(t, originalPreview(t, got)) != previewContent(t, preview) {
		t.Fatal(got)
	}
	const edited = "# Preserve selection\nKeep <link> visible.\nOnly on resize.\n\n## Requirement 2\nKeep the target\n\n## Task 4 First\n\n## Task 9 Second\n\n### Requires\n- 4\n"
	if got := c.run("plan-export"); got != "<!-- wip: revision 4, approval pending, active revision 1 -->\n\n"+edited {
		t.Fatal(got)
	}
	c.run("plan-approve", "--revision", "4")
	if got := c.run("session-next", "--json"); !strings.Contains(got, `"goal":"Preserve selection"`) || !strings.Contains(got, `"revision":4,"approval":"approved"`) {
		t.Fatal(got)
	}
	if got := c.run("task-list"); got != "#4 closed First\n#9 open Second\n" {
		t.Fatal(got)
	}
	if got := c.run("plan-export"); got != "<!-- wip: revision 4, approval approved -->\n\n"+edited {
		t.Fatal(got)
	}
	if got := c.run("plan-preview", "--revision", "1"); got != earlier {
		t.Fatal(got)
	}
	for _, id := range []string{"4", "9"} {
		if got := c.run("task-show", id, "--json"); !strings.Contains(got, `"version":10`) {
			t.Fatal(got)
		}
	}
	if got := c.run("session-history", "--json"); strings.Count(got, `"kind":"plan-edited"`) != 3 || strings.Contains(got, "task-reopened") {
		t.Fatal(got)
	}
	if got := c.run("session-history", "--commands", "--json"); !strings.Contains(got, `"plan-edit":10`) || strings.Contains(got, "Hidden") || strings.Contains(got, "Preserve selection") {
		t.Fatal(got)
	}
}

func TestPlanEditEmptyPlanFence(t *testing.T) {
	c := newEditor(t, "")
	defer output(t, c.cmd("server-stop"))
	const unfinished = "~~~\nUnfinished"
	before := c.run("session-history", "--json")
	c.reject("invalid plan", "plan-edit", "--goal", "Read", "--description", unfinished)
	if got := c.run("session-history", "--json"); got != before {
		t.Fatal(got)
	}
	if got := c.run("plan-edit", "--goal", "Read"); got != "1 pending\n" {
		t.Fatal(got)
	}
	original := c.run("plan-export")
	c.reject("invalid plan", "plan-edit", "--description", unfinished)
	if got := c.run("plan-export"); got != original {
		t.Fatal(got)
	}
	const complete = "~~~\n## Task 9 Example\n~~~"
	if got := c.run("plan-edit", "--description", complete); got != "2 pending\n" {
		t.Fatal(got)
	}
	if got := c.run("task-add", "--summary", "First"); got != "1\n" {
		t.Fatal(got)
	}
	if got := c.run("plan-export"); got != "<!-- wip: revision 3, approval pending -->\n\n# Read\n"+complete+"\n\n## Task 1 First\n" {
		t.Fatal(got)
	}
}
