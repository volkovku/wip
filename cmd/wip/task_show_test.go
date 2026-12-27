package main_test

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestTaskShow(t *testing.T) {
	cmd, _ := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	start := func(project, doc string) string {
		t.Helper()
		id := strings.TrimSpace(run("session-start", "--project-id", project, "--issue", "Issue", "--branch", "main", "--working-tree", "/missing"))
		failure(t, cmd("task-show", "3", "--session-id", id), "no plan")
		path := cmd("server-state").Dir + "/task.md"
		if err := os.WriteFile(path, []byte(doc), 0600); err != nil {
			t.Fatal(err)
		}
		run("plan-import", path, "--session-id", id)
		return id
	}
	const details = "Select the second of two links with the same target.\nResize the terminal. If the occurrence stays visible, recompute its position.\nOtherwise close the preview and clear the selection."
	doc := strings.Replace(linkPlan, "Keep the second occurrence selected.", details, 1) + "\n## Task 4 Unrelated\n### Requirement 7\nIgnore this.\n"
	first := start("ader", doc)
	second := start("other", "# Other\n## Task 3 Other\n")
	failure(t, cmd("task-show", "5", "--session-id", first), "task not found")
	show := func(id string) string { return run("task-show", "3", "--session-id", id, "--json") }
	want := fmt.Sprintf(`{"session_id":"%s","project_id":"ader","revision":1,"approval":"pending","task_id":3,"status":"open","summary":"Preserve the selected link","version":2,"details":%q,"shared_requirements":[{"id":1,"text":"Keep navigation local."}],"requirements":[{"id":2,"text":"Distinguish links with the same target."}],"examples":"Select the second link, then resize the terminal.","criteria":[{"id":1,"text":"The second link stays highlighted while visible."}],"session_checks":"- go test ./...","checks":"- Check the highlight and counter.","claim":null,"block_reason":null,"unmet_prerequisites":[],"handoff":null}`, first, details) + "\n"
	if got := show(first); got != want {
		t.Fatal(got)
	}
	if got := show(second); !strings.Contains(got, `"project_id":"other"`) || !strings.Contains(got, `"requirements":[],"examples":null,"criteria":[],"session_checks":null,"checks":null`) || strings.Contains(got, "navigation") {
		t.Fatal(got)
	}
	run("step-start", "unrelated", "--session-id", first, "--task-id", "4")
	if got := show(first); got != want {
		t.Fatal(got)
	}
	text := run("task-show", "3", "--session-id", first)
	for _, part := range []string{"Version 2", details, "Keep navigation local.", "Distinguish links with the same target.", "Select the second link, then resize the terminal.", "The second link stays highlighted while visible.", "Session checks\n- go test ./...", "Task checks\n- Check the highlight and counter."} {
		if strings.Count(text, part) != 1 {
			t.Fatal(text)
		}
	}
	if strings.Contains(text, "Unrelated") || strings.Contains(text, "Ignore this") {
		t.Fatal(text)
	}
	run("step-finish", "1", "--session-id", first, "--outcome", "failed")
	if err := os.WriteFile(cmd("server-state").Dir+"/task.md", []byte(strings.Replace(linkPlan, "Distinguish links", "Separate links", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	run("plan-import", cmd("server-state").Dir+"/task.md", "--session-id", first)
	if got := show(first); !strings.Contains(got, "Separate links") || strings.Contains(got, "Distinguish links") {
		t.Fatal(got)
	}
	failure(t, cmd("task-show", "4", "--session-id", first), "task not found")
	run("server-stop")
}
