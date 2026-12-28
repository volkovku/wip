package main_test

import (
	"os"
	"strings"
	"testing"
)

func TestCommentHistory(t *testing.T) {
	cmd, _ := sessionServer(t)
	run := func(args ...string) string { return strings.TrimSpace(output(t, cmd(args...))) }
	id := run("session-start", "--project-id", "ader", "--issue", "goal", "--branch", "main", "--working-tree", "/missing")
	file := cmd("server-state").Dir + "/plan.md"
	if err := os.WriteFile(file, []byte(dashboardPlan), 0600); err != nil {
		t.Fatal(err)
	}
	run("plan-import", file, "--session-id", id)
	run("plan-approve", "--session-id", id, "--revision", "1")
	before := run("session-next", "--session-id", id, "--json")
	const note = "  <script>echo hi</script> https://example.invalid/  "
	if got := run("comment-add", note, "--session-id", id); got != "4" {
		t.Fatal(got)
	}
	if got := run("comment-add", "other", "--session-id", id, "--task-id", "3", "--actor", "Ada", "--json"); !strings.Contains(got, `"event_id":5`) || strings.Contains(got, "other") {
		t.Fatal(got)
	}
	failure(t, cmd("comment-add", "bad", "--session-id", id, "--task-id", "99"), "task not found")
	if call := cmd("comment-add", "  ", "--session-id", id); call.Run() == nil || call.ProcessState.ExitCode() != 2 {
		t.Fatal("blank accepted")
	}
	if got := run("session-next", "--session-id", id, "--json"); got != before {
		t.Fatal(got, before)
	}
	if got := run("session-history", "3", "--session-id", id); !strings.Contains(got, "other") || !strings.Contains(got, "Ada") || strings.Contains(got, "<script>") {
		t.Fatal(got)
	}
	if got := run("session-history", "--session-id", id); !strings.Contains(got, note) || !strings.Contains(got, "other") {
		t.Fatal(got)
	}
	url := strings.TrimSuffix(run("server-start"), "/rpc") + "/dashboard/session/" + id
	page := dashboardPage(t, url+"/activity", 200, "&lt;script&gt;echo hi&lt;/script&gt;", "https://example.invalid/", "other", "Ada")
	if strings.Contains(page, `href="https://example.invalid/`) || strings.Contains(page, "<script>echo") {
		t.Fatal(page)
	}
	dashboardPage(t, url+"/activity?view=commands", 200, "comment-add", "rejected")
	if got := run("session-history", "--session-id", id, "--commands", "--json"); strings.Contains(got, "echo hi") || strings.Contains(got, "example.invalid") {
		t.Fatal(got)
	}
	run("server-stop")
}

func TestDecisionHistory(t *testing.T) {
	cmd, _ := sessionServer(t)
	run := func(args ...string) string { return strings.TrimSpace(output(t, cmd(args...))) }
	id := run("session-start", "--project-id", "ader", "--issue", "goal", "--branch", "main", "--working-tree", "/missing")
	file := cmd("server-state").Dir + "/plan.md"
	if err := os.WriteFile(file, []byte(dashboardPlan), 0600); err != nil {
		t.Fatal(err)
	}
	run("plan-import", file, "--session-id", id)
	run("plan-approve", "--session-id", id, "--revision", "1")
	run("comment-add", "session note", "--session-id", id)
	if got := run("decision-add", "Keep the first", "--session-id", id, "--task-id", "1", "--reason", "Because <first>"); got != "5" {
		t.Fatal(got)
	}
	if got := run("decision-add", "Keep the second", "--session-id", id, "--task-id", "1", "--json"); !strings.Contains(got, `"event_id":6`) || strings.Contains(got, "Keep") {
		t.Fatal(got)
	}
	run("decision-add", "Other choice", "--session-id", id, "--task-id", "2")
	if call := cmd("decision-add", "choice", "--session-id", id, "--reason", " "); call.Run() == nil || call.ProcessState.ExitCode() != 2 {
		t.Fatal("blank rationale accepted")
	}
	run("server-stop")
	url := strings.TrimSuffix(run("server-start"), "/rpc") + "/dashboard/session/" + id
	history := run("session-history", "--session-id", id, "--json")
	last := 0
	for _, text := range []string{"session note", "Keep the first", "Keep the second", "Other choice"} {
		i := strings.Index(history, text)
		if i <= last || strings.Count(history, text) != 1 {
			t.Fatal(history)
		}
		last = i
	}
	if !strings.Contains(history, `"reason":"Because \u003cfirst\u003e"`) {
		t.Fatal(history)
	}
	task := run("session-history", "1", "--session-id", id)
	if !strings.Contains(task, "Keep the first") || !strings.Contains(task, "Keep the second") || !strings.Contains(task, "Because <first>") || strings.Contains(task, "session note") || strings.Contains(task, "Other choice") {
		t.Fatal(task)
	}
	page := dashboardPage(t, url+"/activity?task=1", 200, "Keep the first", "Because &lt;first&gt;", "Keep the second")
	if strings.Contains(page, "Other choice") || strings.Contains(page, "session note") {
		t.Fatal(page)
	}
	dashboardPage(t, url+"/activity?task=2", 200, "Other choice")
	log := run("session-history", "--session-id", id, "--commands", "--json")
	if strings.Contains(log, "Keep the") || strings.Contains(log, "Because") || !strings.Contains(log, `"decision-add":4`) {
		t.Fatal(log)
	}
	run("server-stop")
}
