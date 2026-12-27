package main_test

import (
	"os"
	"strings"
	"testing"
)

func TestTaskObligations(t *testing.T) {
	const input = "# Goal\n## Requirement 1\nShared\n## Task 1 First\n## Task 2 Second\n### Checks\n- focused\n- extra\n## Task 3 Third"
	c := newEditor(t, input)
	defer output(t, c.cmd("server-stop"))
	approve := func(rev string) { c.run("plan-approve", "--revision", rev) }
	progress := func(want string) {
		t.Helper()
		if got := c.run("session-status", "--json"); !strings.Contains(got, `"completed":`+want+`,"total":3`) {
			t.Fatal(got)
		}
	}
	report := func(rev, name string) string {
		return strings.NewReplacer("failed", "passed", "Check the highlight and counter.", name, `"revision":1`, `"revision":`+rev).Replace(failedCheck)
	}
	checkTwo := func(rev string) {
		c.run("task-check", "2", report(rev, "focused"))
		c.run("task-check", "2", report(rev, "extra"))
		c.run("task-done", "2")
	}
	approve("1")
	c.run("task-done", "1")
	checkTwo("1")
	c.run("task-done", "3")
	progress("3")
	c.run("criterion-add", "1", "Visible")
	approve("2")
	progress("2")
	if got := c.run("session-next"); !strings.Contains(got, "Start #1") {
		t.Fatal(got)
	}
	c.reject("missing", "task-done", "1")
	c.reject("pending", "session-finish")
	c.run("task-check", "1", strings.TrimSuffix(report("2", "Visible"), "}")+`,"criterion_id":1}`)
	c.run("task-done", "1")
	c.run("task-move", "3", "--position", "1")
	approve("3")
	progress("3")
	path := c.cmd("server-state").Dir + "/input.md"
	importPlan := func(doc string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(doc), 0600); err != nil {
			t.Fatal(err)
		}
		c.run("plan-import", path)
	}
	exported := c.run("plan-export")
	importPlan(strings.Replace(exported, "- focused\n- extra", "- extra\n-   focused\n- extra", 1))
	approve("4")
	progress("3")
	importPlan(strings.Replace(exported, "- focused", "- changed", 1))
	approve("5")
	progress("2")
	c.reject("changed", "task-done", "2")
	c.run("task-check", "2", report("5", "changed"))
	c.run("task-check", "2", report("5", "extra"))
	c.run("task-done", "2")
	c.run("requirement-add", "Local", "--task-id", "3")
	approve("6")
	progress("2")
	c.run("task-done", "3")
	c.run("requirement-edit", "1", "Shared update")
	approve("7")
	progress("0")
	if got := c.run("session-history", "1", "--json"); strings.Count(got, `"kind":"task-reopened"`) != 2 || strings.Count(got, `"kind":"task-completed"`) != 2 {
		t.Fatal(got)
	}
}
