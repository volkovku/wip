package main_test

import (
	"os"
	"strings"
	"testing"
)

func TestPlanDependencyRoundTrip(t *testing.T) {
	c := newEditor(t, "# Goal\n## Task 9 First\n## Task 3 Second")
	defer output(t, c.cmd("server-stop"))
	c.run("dependency-add", "3", "--requires", "9")
	c.run("plan-approve", "--revision", "2")
	c.run("task-done", "9")
	doc := c.run("plan-export")
	const edge = "### Requires\n- 9"
	if !strings.Contains(doc, edge) || !strings.Contains(c.run("plan-preview"), "Requires") {
		t.Fatal(doc)
	}
	path := c.cmd("server-state").Dir + "/input.md"
	save := func(body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	reordered := "# Goal\n## Task 3 Second\n" + edge + "\n## Task 9 First"
	before := c.run("session-history", "--json")
	for _, bad := range []struct{ source, hint string }{
		{reordered + "\n## Task 3 Duplicate", "duplicate"},
		{strings.Replace(reordered, "- 9", "- 7", 1), "not found"},
		{strings.Replace(reordered, "- 9", "- 3", 1), "itself"},
		{strings.Replace(reordered, "- 9", "- 9\n- 9", 1), "already exists"},
		{reordered + "\n### Requires\n- 3", "cycle"},
		{"# Goal\n## Task 3 Second", "not found"},
	} {
		save(bad.source)
		c.reject(bad.hint, "plan-import", path)
		if got := c.run("session-history", "--json"); got != before {
			t.Fatal(got)
		}
	}
	for _, source := range []string{reordered, strings.Replace(reordered, edge, "", 1)} {
		save(source)
		c.run("plan-import", path)
		if got := c.run("dependency-list", "3", "--json"); !strings.Contains(got, `"task_id":9,"status":"closed"`) || !strings.Contains(got, `"approval":"pending"`) {
			t.Fatal(got)
		}
	}
	output(t, c.cmd("server-stop"))
	output(t, c.cmd("server-start"))
	if got := c.run("task-list"); got != "#9 closed First\n#3 open Second\n" {
		t.Fatal(got)
	}
	if got := c.run("plan-export"); !strings.Contains(got, edge) || strings.Index(got, "Second") >= strings.Index(got, "First") {
		t.Fatal(got)
	}
	c.run("plan-approve", "--revision", "4")
	if got := c.run("task-list"); got != "#3 open Second\n#9 closed First\n" {
		t.Fatal(got)
	}
	c.run("task-reopen", "9", "--reason", "Retry")
	c.reject("blocked", "task-start", "3")
	c.run("dependency-remove", "3", "--requires", "9")
	if got := c.run("plan-export"); strings.Contains(got, edge) {
		t.Fatal(got)
	}
	if got := c.run("plan-export", "--revision", "2"); got != doc {
		t.Fatal(got)
	}
	if got := c.run("session-history", "9", "--json"); !strings.Contains(got, "task-completed") {
		t.Fatal(got)
	}
}
