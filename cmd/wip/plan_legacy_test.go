package main_test

import (
	"os"
	"strings"
	"testing"
)

func TestPlanLegacy(t *testing.T) {
	t.Parallel()
	cmd, db := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	path := cmd("server-state").Dir + "/legacy.md"
	write := func(body string) {
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const context = "## Goal\nKeep this.\n\n## Constraints\nNo network.\n\n## Examples\n```\n## Implementation\n- [x] Fake\n```\n\n## Acceptance\nWorks."
	const items = "\n- [x] First\n  - Explain\n  - [ ] Nested\n- [ ] Second\n  - Continue\n\n## Checkpoint\nKeep this checkpoint.\n"
	const note = "Closed by import from a legacy checkbox without check reports."
	for _, heading := range []string{"Implementation", "Ordered implementation"} {
		id := strings.TrimSpace(run("session-start", "--project-id", "ader", "--issue", "goal", "--branch", "main", "--working-tree", "/missing"))
		write("# Title\n\n" + context + "\n\n## " + heading + items)
		if got := run("plan-import", "--session-id", id, path); got != "1\n" {
			t.Fatal(got)
		}
		failure(t, cmd("plan-import", "--session-id", id, path), "export")
		run("server-stop")
		run("server-start")
		doc := run("plan-export", "--session-id", id)
		want := "<!-- wip: revision 1, approval pending -->\n\n# Title\n````text\n" + strings.Replace(context, "## Constraints\nNo network.\n\n", "", 1) + "\n\n## Checkpoint\nKeep this checkpoint.\n````\n\n## Requirement 1\nNo network.\n\n## Task 1 First\n<!-- " + note + " -->\n````text\n  - Explain\n  - [ ] Nested\n````\n\n## Task 2 Second\n````text\n  - Continue\n````\n"
		if doc != want {
			t.Fatalf("export %q, want %q", doc, want)
		}
		preview := run("plan-preview", "--session-id", id)
		if !strings.Contains(preview, note) || !strings.Contains(preview, "Keep this checkpoint.") || strings.Contains(preview, "Task 3") {
			t.Fatal(preview)
		}
		failure(t, cmd("step-start", "Test", "--session-id", id, "--task-id", "1"), "closed")
		var count int
		if err := db.QueryRow("SELECT count(*) FROM steps WHERE session_id=?", id).Scan(&count); err != nil || count != 0 {
			t.Fatalf("steps %d: %v", count, err)
		}
		write(strings.Replace(strings.Replace(doc, "First", "Edited", 1), "<!-- "+note+" -->\n", "", 1) + "\n## Task 3 Added\n<!-- " + note + " -->\n")
		if got := run("plan-import", "--session-id", id, path); got != "2\n" {
			t.Fatal(got)
		}
		failure(t, cmd("step-start", "Test", "--session-id", id, "--task-id", "1"), "closed")
		for _, task := range []string{"2", "3"} {
			run("step-start", "Test", "--session-id", id, "--task-id", task)
		}
		for _, view := range []string{"plan-export", "plan-preview"} {
			got := run(view, "--session-id", id)
			if !strings.Contains(got, "Task 1 Edited") || strings.Count(got, note) != 1 {
				t.Fatal(got)
			}
		}
	}
	run("server-stop")
}

func TestPlanLegacyRoundTrip(t *testing.T) {
	t.Parallel()
	cmd, _ := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	id := strings.TrimSpace(run("session-start", "--project-id", "ader", "--issue", "goal", "--branch", "main", "--working-tree", "/missing"))
	path := cmd("server-state").Dir + "/legacy.md"
	const details = "  ## Task 10 Other\n  Details\n  ### Notes\n  - [x] Nested"
	source := "# Preserve\n\n## Implementation\n- [ ] First ###\n" + details + "\n\n- [ ] Second"
	for _, name := range []string{"Second", "Revised"} {
		if err := os.WriteFile(path, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		run("plan-import", "--session-id", id, path)
		for _, view := range []string{"plan-export", "plan-preview"} {
			doc := run(view, "--session-id", id)
			if !strings.Contains(doc, "Task 1 First ###") || !strings.Contains(doc, details) || !strings.Contains(doc, "Task 2 "+name) || strings.Count(doc, "Task 10") != 1 {
				t.Fatal(doc)
			}
		}
		source = strings.Replace(run("plan-export", "--session-id", id), "Second", "Revised", 1)
	}
	failure(t, cmd("step-start", "Test", "--session-id", id, "--task-id", "10"), "task not found")
	for _, task := range []string{"1", "2"} {
		run("step-start", "Test", "--session-id", id, "--task-id", task)
	}
	run("server-stop")
}

func TestPlanLegacySubheadings(t *testing.T) {
	t.Parallel()
	cmd, _ := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	path := cmd("server-state").Dir + "/legacy.md"
	for _, section := range []string{"Implementation", "Ordered implementation"} {
		id := strings.TrimSpace(run("session-start", "--project-id", "ader", "--issue", "goal", "--branch", "main", "--working-tree", "/missing"))
		source := "# Goal\n## " + section + "\n- [x] First\n### Tests\n- [ ] Second\n## Acceptance\nEverything works."
		for range 2 {
			if err := os.WriteFile(path, []byte(source), 0600); err != nil {
				t.Fatal(err)
			}
			run("plan-import", "--session-id", id, path)
			for _, view := range []string{"plan-export", "plan-preview"} {
				doc := run(view, "--session-id", id)
				if !strings.Contains(doc, "### Tests") || !strings.Contains(doc, "Everything works.") || !strings.Contains(doc, "Task 2 Second") || strings.Index(doc, "Task 1 First") < 0 || strings.Index(doc, "Task 1 First") > strings.Index(doc, "Task 2 Second") {
					t.Fatal(doc)
				}
			}
			source = run("plan-export", "--session-id", id)
			failure(t, cmd("step-start", "Test", "--session-id", id, "--task-id", "1"), "closed")
			run("step-start", "Test", "--session-id", id, "--task-id", "2")
		}
	}
	run("server-stop")
}

func TestPlanLegacyFence(t *testing.T) {
	t.Parallel()
	cmd, _ := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	id := strings.TrimSpace(run("session-start", "--project-id", "ader", "--issue", "goal", "--branch", "main", "--working-tree", "/missing"))
	path := cmd("server-state").Dir + "/legacy.md"
	const details = "  ```go\n  fmt.Println(42)\n    ```"
	source := "# Goal\n## Implementation\n- [ ] First\n" + details + "\n- [ ] Second"
	for range 2 {
		if err := os.WriteFile(path, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		run("plan-import", "--session-id", id, path)
		source = run("plan-export", "--session-id", id)
		for _, view := range []string{source, run("plan-preview", "--session-id", id)} {
			if !strings.Contains(view, "Task 1 First") || !strings.Contains(view, details) || !strings.Contains(view, "Task 2 Second") {
				t.Fatal(view)
			}
		}
	}
	run("step-start", "Test", "--session-id", id, "--task-id", "2")
	run("server-stop")
}
