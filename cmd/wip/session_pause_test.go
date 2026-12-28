package main_test

import (
	"os"
	"strings"
	"testing"
)

func TestSessionPause(t *testing.T) {
	cmd, _ := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	start := func() string {
		return strings.TrimSpace(run("session-start", "--project-id", "a", "--issue", "goal", "--branch", "main", "--working-tree", "/missing"))
	}
	id, other := start(), start()
	path := cmd("server-state").Dir + "/plan.md"
	if err := os.WriteFile(path, []byte("# Goal\n## Task 1 One\n## Task 2 Two\n## Task 3 Three"), 0600); err != nil {
		t.Fatal(err)
	}
	run("plan-import", path, "--session-id", id)
	run("plan-approve", "--session-id", id, "--revision", "1")
	run("task-start", "1", "--session-id", id, "--actor", "Ada")
	run("task-block", "2", "--session-id", id, "--reason", "Waiting")
	run("step-start", "Extra", "--session-id", id)
	failure(t, cmd("session-resume", "--session-id", id), "not paused")
	if got := run("session-pause", "--session-id", id, "--actor", "Ben", "--reason", "Waiting for input", "--json"); !strings.Contains(got, `"state":"paused"`) {
		t.Fatal(got)
	}
	failure(t, cmd("session-pause", "--session-id", id), "paused")
	failure(t, cmd("step-start", "New", "--session-id", id), "paused")
	failure(t, cmd("task-start", "3", "--session-id", id), "blocked")
	failure(t, cmd("task-done", "1", "--session-id", id), "blocked")
	run("session-verify", failedCheck, "--session-id", id)
	run("step-start", "New", "--session-id", other)
	run("server-stop")
	endpoint := strings.TrimSpace(run("server-start"))
	url := strings.TrimSuffix(endpoint, "/rpc") + "/dashboard/session/" + id
	if page := dashboardPage(t, url, 200, "Paused", "Waiting for input", "Ada", "Waiting", `href="/dashboard/session/`+id+`/activity">Activity`); strings.Contains(page, "Extra") {
		t.Fatal("session step still shown outside Steps")
	}
	dashboardPage(t, url+"/activity", 200, "Session paused", "Ben", "Waiting for input")
	dashboardPage(t, url+"/activity?view=steps", 200, "Paused", "Extra</strong> · open")
	for _, name := range []string{"session-status", "session-next"} {
		got := run(name, "--session-id", id, "--json")
		if !strings.Contains(got, "session-resume") || !strings.Contains(got, "Waiting for input") {
			t.Fatal(got)
		}
	}
	if got := run("session-list"); !strings.Contains(got, id+"\ta\tpaused") || !strings.Contains(got, other+"\ta\topen") {
		t.Fatal(got)
	}
	if got := run("session-list", "--json"); !strings.Contains(got, `"state":"paused"`) {
		t.Fatal(got)
	}
	if got := run("task-show", "1", "--session-id", id, "--json"); !strings.Contains(got, "Ada") || !strings.Contains(got, `"step_id":1`) {
		t.Fatal(got)
	}
	run("session-resume", "--session-id", id)
	failure(t, cmd("session-resume", "--session-id", id), "not paused")
	if got := run("session-next", "--session-id", id, "--json"); !strings.Contains(got, `"action":"continue","actor":"Ada"`) {
		t.Fatal(got)
	}
	if got := run("session-history", "--session-id", id, "--json"); strings.Count(got, "session-paused") != 1 || strings.Count(got, "session-resumed") != 1 || !strings.Contains(got, `"actor":"agent","kind":"session-resumed"`) || !strings.Contains(got, `"actor":"Ben","reason":"Waiting for input"`) {
		t.Fatal(got)
	}
	if got := run("session-history", "--session-id", id, "--commands", "--json"); !strings.Contains(got, `"session-pause":2`) || !strings.Contains(got, `"session-resume":3`) {
		t.Fatal(got)
	}
	run("server-stop")
}
