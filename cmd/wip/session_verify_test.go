package main_test

import (
	"os"
	"strings"
	"testing"
)

func TestSessionVerifyCLI(t *testing.T) {
	cmd, _ := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	id := strings.TrimSpace(run("session-start", "--project-id", "ader", "--issue", "target", "--branch", "main", "--working-tree", "/missing"))
	path := cmd("server-state").Dir + "/task.md"
	if err := os.WriteFile(path, []byte(linkPlan), 0600); err != nil {
		t.Fatal(err)
	}
	report := strings.Replace(failedCheck, "Check the highlight and counter.", "go test ./...", 1)
	failure(t, cmd("session-verify", report, "--session-id", id), "no plan")
	run("plan-import", path, "--session-id", id)
	got := run("session-verify", report, "--session-id", id, "--json")
	if !strings.Contains(got, `"event_id":3`) || !strings.Contains(got, `"step_id":1`) || strings.Contains(got, "task_id") || strings.Contains(got, "version") {
		t.Fatal(got)
	}
	run("task-check", "3", report, "--session-id", id)
	c := cmd("session-verify", "-", "--session-id", id)
	c.Stdin = strings.NewReader(strings.Replace(report, "failed", "passed", 1))
	if got := output(t, c); !strings.Contains(got, "Session") || !strings.Contains(got, "passed") {
		t.Fatal(got)
	}
	for _, flags := range [][]string{nil, {"--json"}} {
		status := run(append([]string{"session-status", "--session-id", id}, flags...)...)
		if !strings.Contains(status, "passed") || !strings.Contains(status, "Ada") || strings.Contains(status, "failed") || strings.Contains(status, "example.invalid") {
			t.Fatal(status)
		}
	}
	if got := run("task-show", "3", "--session-id", id); !strings.Contains(got, "failed") || strings.Contains(got, "passed") {
		t.Fatal(got)
	}
	run("session-verify", strings.Replace(report, "failed", "invalidated", 1), "--session-id", id)
	run("session-verify", strings.TrimSuffix(report, `,"evidence":["/missing/test.log","https://example.invalid/run/42"]}`)+"}", "--session-id", id)
	if got := run("session-history", "--session-id", id, "--json"); strings.Count(got, `"kind":"session-verify"`) != 4 || strings.Count(got, "example.invalid") != 4 {
		t.Fatal(got)
	}
	endpoint := strings.TrimSpace(run("server-start"))
	base := strings.TrimSuffix(endpoint, "/rpc") + "/dashboard/session/" + id
	dashboardPage(t, base+"/activity", 200, "Session verify", "</html>")
	run("server-stop")
}
