package main_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

const failedCheck = `{"reporter":"Ada","revision":1,"name":"Check the highlight and counter.","outcome":"failed","started_at":"2026-12-27T11:00:00+02:00","finished_at":"2026-12-27T09:00:08.123456Z","source_revision":"example-42","source_digest":"agent-supplied","command":"go test ./...","notes":"One assertion failed","evidence":["/missing/test.log","https://example.invalid/run/42"]}`

func TestTaskCheckCLI(t *testing.T) {
	cmd, _ := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	id := strings.TrimSpace(run("session-start", "--project-id", "ader", "--issue", "target", "--branch", "main", "--working-tree", "/missing"))
	path := cmd("server-state").Dir + "/task.md"
	if err := os.WriteFile(path, []byte(linkPlan), 0600); err != nil {
		t.Fatal(err)
	}
	run("plan-import", path, "--session-id", id)
	show := func() string { return run("task-show", "3", "--session-id", id, "--json") }
	if got := show(); !strings.Contains(got, `"version":2`) || !strings.Contains(got, `"approval":"pending"`) {
		t.Fatal(got)
	}
	got := run("task-check", "3", failedCheck, "--session-id", id, "--if-version", "2", "--json")
	for _, text := range []string{id, `"project_id":"ader"`, `"revision":1`, `"task_id":3`, `"step_id":1`, `"event_id":3`, `"version":3`, `"outcome":"failed"`, `"reporter":"Ada"`, `"finished_at":"2026-12-27T09:00:08.123456Z"`} {
		if !strings.Contains(got, text) {
			t.Fatal(got)
		}
	}
	for _, summary := range []string{got, show(), run("task-show", "3", "--session-id", id)} {
		for _, text := range []string{"Check the highlight and counter.", "failed", "Ada", "2026-12-27T09:00:08.123456Z"} {
			if !strings.Contains(summary, text) {
				t.Fatal(summary)
			}
		}
		for _, secret := range []string{"example-42", "agent-supplied", "One assertion failed", "/missing/test.log", "example.invalid"} {
			if strings.Contains(summary, secret) {
				t.Fatal(summary)
			}
		}
	}
	if got := show(); !strings.Contains(got, `"latest_reports":[`) || !strings.Contains(got, `"version":3`) {
		t.Fatal(got)
	}
	for _, flags := range [][]string{nil, {"--json"}} {
		history := run(append([]string{"session-history", "3", "--session-id", id}, flags...)...)
		for _, text := range []string{"2026-12-27T09:00:00Z", "2026-12-27T09:00:08.123456Z", "example-42", "agent-supplied", "One assertion failed", "/missing/test.log", "example.invalid", "go test ./..."} {
			if !strings.Contains(history, text) {
				t.Fatal(history)
			}
		}
	}
	var log rpc.History
	raw := run("session-history", "3", "--session-id", id, "--commands", "--json")
	if err := json.Unmarshal([]byte(raw), &log); err != nil || log.Commands.Work.ByCommand["task-check"] != 1 || strings.Contains(raw, "example.invalid") {
		t.Fatal(raw, err)
	}
	for _, call := range log.Commands.Rows {
		if call.Command == "task-check" && (call.Outcome != "succeeded" || call.Actor != "Ada" || call.StepID == nil || *call.StepID != 1) {
			t.Fatal(call)
		}
	}
	failure(t, cmd("step-finish", "1", "--session-id", id, "--outcome", "failed"), "already finished")
	run("server-stop")
}
func TestTaskCheckRetryCLI(t *testing.T) {
	cmd, _ := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	id := strings.TrimSpace(run("session-start", "--project-id", "ader", "--issue", "target", "--branch", "main", "--working-tree", "/missing"))
	path := cmd("server-state").Dir + "/task.md"
	if err := os.WriteFile(path, []byte(linkPlan), 0600); err != nil {
		t.Fatal(err)
	}
	run("plan-import", path, "--session-id", id)
	run("task-check", "3", failedCheck, "--session-id", id)
	passed := strings.ReplaceAll(strings.Replace(failedCheck, "failed", "passed", 1), "Ada", "Bo")
	c := cmd("task-check", "3", "-", "--session-id", id, "--if-version", "3")
	c.Stdin = strings.NewReader(passed)
	if got := output(t, c); !strings.Contains(got, "passed") || !strings.Contains(got, "Bo") {
		t.Fatal(got)
	}
	invalid := strings.Replace(failedCheck, "failed", "invalidated", 1)
	if got := run("task-check", "3", invalid, "--session-id", id, "--json"); strings.Contains(got, "step_id") || !strings.Contains(got, "invalidated") {
		t.Fatal(got)
	}
	run("server-stop")
	run("server-start")
	if got := run("task-show", "3", "--session-id", id, "--json"); !strings.Contains(got, "invalidated") || strings.Contains(got, "passed") || strings.Contains(got, "failed") {
		t.Fatal(got)
	}
	if got := run("session-history", "3", "--session-id", id, "--json"); strings.Count(got, `"check_report":`) != 3 || strings.Index(got, `"outcome":"failed"`) >= strings.Index(got, `"outcome":"passed"`) || strings.Index(got, `"outcome":"passed"`) >= strings.Index(got, `"outcome":"invalidated"`) {
		t.Fatal(got)
	}
	for _, bad := range []string{failedCheck + " {}", failedCheck + "\xff", strings.Replace(failedCheck, "Ada", "\\u001b", 1), failedCheck + strings.Repeat(" ", 8<<20), strings.Replace(failedCheck, "example-42", strings.Repeat("<", 1400000), 1)} {
		c := cmd("task-check", "3", "-", "--session-id", id, "--json")
		c.Stdin = strings.NewReader(bad)
		if out, err := c.Output(); err == nil || len(out) != 0 {
			t.Fatal(err, len(out))
		}
	}
	run("server-stop")
}
func TestCheckDiagnostics(t *testing.T) {
	cmd, _ := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	id := strings.TrimSpace(run("session-start", "--project-id", "ader", "--issue", "target", "--branch", "main", "--working-tree", "/missing"))
	path := cmd("server-state").Dir + "/task.md"
	if err := os.WriteFile(path, []byte("# Goal\n## Implementation\n- [x] Done\n- [ ] Open\n"), 0600); err != nil {
		t.Fatal(err)
	}
	run("plan-import", path, "--session-id", id)
	status := func() string { return run("session-status", "--session-id", id, "--json") }
	history := func() string { return run("session-history", "--session-id", id, "--json") }
	before, events := status(), history()
	if !strings.Contains(before, `"state":"open"`) || !strings.Contains(before, `"completed":1,"total":2`) {
		t.Fatal(before)
	}
	future := strings.Replace(failedCheck, `"revision":1`, `"revision":2`, 1)
	invalid := strings.Replace(failedCheck, "failed", "invalidated", 1)
	for _, flags := range [][]string{nil, {"--json"}} {
		reject := func(hint string, args ...string) {
			t.Helper()
			t.Run(args[0]+" "+hint, func(t *testing.T) {
				failure(t, cmd(append(append(args, "--session-id", id), flags...)...), hint)
			})
		}
		reject("session or task closed", "task-check", "1", failedCheck)
		reject("report revision does not match the current plan", "task-check", "2", future)
		reject("report revision does not match the current plan", "session-verify", future)
		reject("no current check result to invalidate", "task-check", "2", invalid)
		reject("no current check result to invalidate", "session-verify", invalid)
	}
	if status() != before || history() != events {
		t.Fatal("rejection changed workflow")
	}
	if got := run("task-check", "2", failedCheck, "--session-id", id); !strings.Contains(got, "Task #2") || !strings.Contains(got, "failed") {
		t.Fatal(got)
	}
	if got := status(); !strings.Contains(got, `"state":"open"`) {
		t.Fatal(got)
	}
	run("server-stop")
}

func TestCriterionReportsCLI(t *testing.T) {
	cmd, _ := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	id := strings.TrimSpace(run("session-start", "--project-id", "ader", "--issue", "target", "--branch", "main", "--working-tree", "/missing"))
	path := cmd("server-state").Dir + "/task.md"
	doc := strings.Replace(linkPlan, "### Checks", "### Criterion 2\nCounter stays visible.\n\n### Checks", 1)
	if err := os.WriteFile(path, []byte(doc), 0600); err != nil {
		t.Fatal(err)
	}
	run("plan-import", path, "--session-id", id)
	report := strings.TrimSuffix(failedCheck, "}") + `,"criterion_id":1}`
	for _, result := range []string{run("task-check", "3", report, "--session-id", id), run("task-show", "3", "--session-id", id), run("session-history", "3", "--session-id", id)} {
		if !strings.Contains(result, "Criterion #1 · Check the highlight and counter.") {
			t.Fatal(result)
		}
	}
	for _, result := range []string{run("task-check", "3", report, "--session-id", id, "--json"), run("task-show", "3", "--session-id", id, "--json"), run("session-history", "3", "--session-id", id, "--json")} {
		if !strings.Contains(result, `"criterion_id":1`) {
			t.Fatal(result)
		}
	}
	run("server-stop")
	endpoint := strings.TrimSpace(run("server-start"))
	dashboardPage(t, strings.TrimSuffix(endpoint, "/rpc")+"/dashboard/session/"+id, 200, "Criterion #1 · Check the highlight and counter.")
	dashboardPage(t, strings.TrimSuffix(endpoint, "/rpc")+"/dashboard/session/"+id+"/activity?task=3", 200, "Criterion #1 · Check the highlight and counter.")
	run("server-stop")
}
