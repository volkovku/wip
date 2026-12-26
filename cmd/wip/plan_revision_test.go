package main_test

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestPlanRevision(t *testing.T) {
	cmd, _ := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	session := func() string {
		return strings.TrimSpace(run("session-start", "--project-id", "ader", "--issue", "goal", "--branch", "main", "--working-tree", "/missing"))
	}
	id, other := session(), session()
	file := cmd("server-state").Dir + "/plan.md"
	save := func(body string) {
		if err := os.WriteFile(file, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const header = "# Goal\n\n## Requirement 1\nKeep navigation local.\n\n## Checks\n- go test ./...\n"
	task := linkPlan[strings.Index(linkPlan, "## Task 3"):]
	const one = "\n## Task 1 First\n"
	const two = "\n## Task 2 Second\n"
	const rest = "\n## Task 4 Fourth\n\n## Task 5 Fifth\n"
	first := header + one + two + "\n" + task + rest
	second := header + "\n" + strings.Replace(task, "Distinguish links", "Separate links", 1) + one + "\n## Task 6 Correction\n" + two + rest
	save(first)
	if got := run("plan-import", "--session-id", id, file); got != "1\n" {
		t.Fatal(got)
	}
	if got := run("plan-import", "--session-id", other, file); got != "1\n" {
		t.Fatal(got)
	}
	run("step-start", "Test", "--session-id", id, "--task-id", "3")
	save(second)
	if got := run("plan-import", "--session-id", id, file); got != "2\n" {
		t.Fatal(got)
	}
	check := func() {
		for i, body := range []string{first, second} {
			for _, view := range []string{"plan-export", "plan-preview"} {
				doc := run(view, "--session-id", id, "--revision", fmt.Sprint(i+1))
				if i == 1 && run(view, "--session-id", id) != doc {
					t.Fatal("default revision")
				}
				if view == "plan-export" && doc != fmt.Sprintf("<!-- wip: revision %d, approval pending -->\n\n%s", i+1, body) {
					t.Fatal(doc)
				}
				for _, line := range strings.Split(body, "\n") {
					if line == "" {
						continue
					}
					title := strings.TrimLeft(line, "# ")
					_, tail, ok := strings.Cut(doc, title)
					if !ok {
						t.Fatalf("missing or misplaced %q in %s", title, doc)
					}
					doc = tail
				}
			}
		}
	}
	check()
	if got := run("plan-export", "--session-id", other); !strings.HasSuffix(got, first) {
		t.Fatal(got)
	}
	for _, bad := range []string{second + one, second + "\n## Task 7 Other\n\n### Requirement 1\nDuplicate\n", second + "\n### Criterion 1\nDuplicate\n"} {
		save(bad)
		failure(t, cmd("plan-import", "--session-id", id, file), "duplicate")
		check()
	}
	for _, bad := range []string{"# Goal", "## Task 1 Missing goal", "# Goal\n## Task Missing", "# Goal\n## Task 0 Zero", "# Goal\n## Task 9223372036854775808 Huge", "# Goal\n## Task 1", "# Goal\n## Task 1 Ok\n### Examples\n", "# Goal\n## Task 1 Ok\n### Checks\nnot a list", "# Goal\n## Requirement\nMissing\n## Task 1 Ok", "# Goal\n## Task 1 Ok\n### Criterion\nMissing", "# Goal\n## Task 1 Ok\n## Requirement 3\nLate", "# Goal\n## Task 1 Ok\n## Implementation\n- [ ] Other"} {
		save(bad)
		failure(t, cmd("plan-import", "--session-id", id, file, "--json"), "invalid plan Markdown")
		check()
	}
	if got := run("step-finish", "1", "--session-id", id, "--outcome", "succeeded", "--json"); !strings.Contains(got, `"task_id":3`) {
		t.Fatal(got)
	}
	save("# Goal\n## Task 9223372036854775807 Last")
	if got := run("plan-import", "--session-id", other, file); got != "2\n" {
		t.Fatal(got)
	}
	run("server-stop")
}
