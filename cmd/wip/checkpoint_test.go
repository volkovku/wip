package main_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestCheckpointRecovery(t *testing.T) {
	t.Parallel()
	cmd, _ := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	id := strings.TrimSpace(run("session-start", "--project-id", "a", "--issue", "goal", "--branch", "main", "--working-tree", "/missing"))
	path := cmd("server-state").Dir + "/plan.md"
	if err := os.WriteFile(path, []byte("# Goal\n## Task 1 One\n## Task 2 Two"), 0600); err != nil {
		t.Fatal(err)
	}
	run("plan-import", path, "--session-id", id)
	run("plan-approve", "--session-id", id, "--revision", "1")
	run("task-start", "1", "--session-id", id)
	first := `{"reporter":"Ada","revision":1,"if_event_id":0,"base_commit":"base","initial_snapshot":"/missing/start","task_id":1,"task_snapshot":"/missing/start","check_refs":[],"environment":{},"next_action":"Run tests"}`
	save := cmd("checkpoint-set", "-", "--json", "--session-id", id)
	save.Stdin = strings.NewReader(first)
	var result struct {
		EventID int64 `json:"event_id"`
	}
	if got := output(t, save); json.Unmarshal([]byte(got), &result) != nil || result.EventID <= 0 {
		t.Fatal(got)
	}
	run("task-done", "1", "--session-id", id)
	run("task-start", "2", "--session-id", id)
	next := fmt.Sprintf(`{"reporter":"Ada","revision":1,"if_event_id":%d,"base_commit":"base","initial_snapshot":"/missing/start","verified_snapshot":"/missing/passing","verified_digest":"digest-A","task_id":2,"task_snapshot":"https://example.invalid/before","check_refs":["go test ./..."],"environment":{"TMPDIR":"/var/tmp"},"blocker":"Interrupted"}`, result.EventID)
	run("checkpoint-set", next, "--session-id", id)
	show := func(jsonMode bool) string {
		args := []string{"checkpoint-show", "--session-id", id}
		if jsonMode {
			args = append(args, "--json")
		}
		return run(args...)
	}
	plain, encoded := show(false), show(true)
	for _, part := range []string{"base", "/missing/start", "/missing/passing", "digest-A", "https://example.invalid/before", "go test ./...", "TMPDIR", "Interrupted"} {
		if !strings.Contains(plain, part) || !strings.Contains(encoded, part) {
			t.Fatal(plain, encoded)
		}
	}
	run("server-stop")
	run("server-start")
	if show(false) != plain || show(true) != encoded {
		t.Fatal("checkpoint changed after restart")
	}
	run("server-stop")
}

func TestCheckpointScopeAndHistory(t *testing.T) {
	t.Parallel()
	cmd, _ := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	id := strings.TrimSpace(run("session-start", "--project-id", "a", "--issue", "goal", "--branch", "main", "--working-tree", "/missing"))
	path := cmd("server-state").Dir + "/plan.md"
	if err := os.WriteFile(path, []byte("# Goal\n## Task 1 One"), 0600); err != nil {
		t.Fatal(err)
	}
	run("plan-import", path, "--session-id", id)
	run("plan-approve", "--session-id", id, "--revision", "1")
	failure(t, cmd("checkpoint-show", "--session-id", id), "no checkpoint")
	first := `{"reporter":"Ada","revision":1,"if_event_id":0,"base_commit":"base","initial_snapshot":"/missing/start","task_id":1,"task_snapshot":"https://example.invalid/start","check_refs":[],"environment":{"TERM":"xterm"},"next_action":"Run tests"}`
	rejectInput := func(raw string) {
		c := cmd("checkpoint-set", raw, "--session-id", id)
		out, err := c.CombinedOutput()
		if err == nil || c.ProcessState.ExitCode() != 2 || !strings.Contains(string(out), "invalid checkpoint") {
			t.Fatal(string(out), err)
		}
	}
	for _, field := range []string{`"base_commit":"base",`, `"initial_snapshot":"/missing/start",`, `"if_event_id":0,`} {
		rejectInput(strings.Replace(first, field, "", 1))
	}
	rejectInput(strings.Replace(first, "TERM", "API_TOKEN", 1))
	var result struct {
		EventID int64 `json:"event_id"`
	}
	if got := run("checkpoint-set", first, "--session-id", id, "--json"); json.Unmarshal([]byte(got), &result) != nil || result.EventID <= 0 {
		t.Fatal(got)
	}
	next := strings.Replace(first, `"if_event_id":0`, fmt.Sprintf(`"if_event_id":%d`, result.EventID), 1)
	before := run("session-history", "--session-id", id, "--json")
	for _, bad := range []struct{ report, reason string }{
		{first, "stale checkpoint"},
		{strings.Replace(next, `"base"`, `"other"`, 1), "source revision"},
		{strings.Replace(next, `"task_id":1`, `"task_id":99`, 1), "task not found"},
		{strings.Replace(next, `"revision":1`, `"revision":2`, 1), "revision"},
	} {
		failure(t, cmd("checkpoint-set", bad.report, "--session-id", id), bad.reason)
	}
	if got := run("session-history", "--session-id", id, "--json"); got != before {
		t.Fatal(got)
	}
	run("checkpoint-set", strings.Replace(next, "Run tests", "Fix <tag>", 1), "--session-id", id)
	history := run("session-history", "--session-id", id, "--json")
	if strings.Count(history, `"kind":"checkpoint-set"`) != 2 || !strings.Contains(history, "Run tests") || !strings.Contains(history, "Fix ") {
		t.Fatal(history)
	}
	if got := run("session-history", "--session-id", id); !strings.Contains(got, "Run tests") || !strings.Contains(got, "Fix <tag>") {
		t.Fatal(got)
	}
	status := run("session-status", "--session-id", id, "--json")
	if !strings.Contains(status, `"checkpoint_event_id":`) || !strings.Contains(status, `"stage":"start"`) || strings.Contains(status, "Fix ") {
		t.Fatal(status)
	}
	if got := run("session-status", "--session-id", id); !strings.Contains(got, "checkpoint-show") {
		t.Fatal(got)
	}
	url := strings.TrimSuffix(strings.TrimSpace(run("server-start")), "/rpc") + "/dashboard/session/" + id
	dashboardPage(t, url+"/activity?view=commands", 200, "checkpoint-set")
	page := dashboardPage(t, url+"/activity", 200, "Checkpoint", "Fix &lt;tag&gt;", "https://example.invalid/start")
	if strings.Contains(page, "Fix <tag>") || strings.Contains(page, `href="https://example.invalid/start"`) {
		t.Fatal(page)
	}
	run("server-stop")
}

func TestCheckpointEscapedReport(t *testing.T) {
	t.Parallel()
	cmd, _ := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	id := strings.TrimSpace(run("session-start", "--project-id", "a", "--issue", "goal", "--branch", "main", "--working-tree", "/missing"))
	path := cmd("server-state").Dir + "/plan.md"
	if err := os.WriteFile(path, []byte("# Goal\n## Task 1 One"), 0600); err != nil {
		t.Fatal(err)
	}
	run("plan-import", path, "--session-id", id)
	const report = `{"reporter":"Ada","revision":1,"if_event_id":%d,"base_commit":"base","initial_snapshot":"/missing/start","check_refs":[],"environment":{},"next_action":"%s"}`
	set := func(raw string) *exec.Cmd {
		c := cmd("checkpoint-set", "-", "--session-id", id, "--json")
		c.Stdin = strings.NewReader(raw)
		return c
	}
	action := "<resume>" + strings.Repeat("&", 180000)
	first := fmt.Sprintf(report, 0, action)
	first += strings.Repeat(" ", 1<<20-len(first))
	var saved struct {
		EventID int64 `json:"event_id"`
		Report  struct {
			NextAction string `json:"next_action"`
		}
	}
	if err := json.Unmarshal([]byte(output(t, set(first))), &saved); err != nil || saved.EventID <= 0 || saved.Report.NextAction != action {
		t.Fatal("checkpoint acknowledgement lost the report", err)
	}
	show := func() string { return run("checkpoint-show", "--session-id", id, "--json") }
	before := show()
	if err := json.Unmarshal([]byte(before), &saved); err != nil || saved.Report.NextAction != action {
		t.Fatal("checkpoint readback lost the report", err)
	}
	history := func() string { return run("session-history", "--session-id", id, "--json") }
	events := history()
	next := fmt.Sprintf(report, saved.EventID, "Resume")
	tooLarge := set(next + strings.Repeat(" ", 1<<20+1-len(next)))
	if out, err := tooLarge.CombinedOutput(); err == nil || !strings.Contains(string(out), "invalid checkpoint") {
		t.Fatal("oversized checkpoint accepted", err)
	}
	if show() != before || history() != events {
		t.Fatal("rejected update changed the checkpoint or history")
	}
	output(t, set(next))
	if !strings.Contains(show(), `"next_action":"Resume"`) {
		t.Fatal("checkpoint replacement failed")
	}
	var timeline struct {
		Events []struct {
			Checkpoint *struct {
				NextAction string `json:"next_action"`
			}
		} `json:"events"`
	}
	if err := json.Unmarshal([]byte(history()), &timeline); err != nil {
		t.Fatal(err)
	}
	var actions []string
	for _, event := range timeline.Events {
		if event.Checkpoint != nil {
			actions = append(actions, event.Checkpoint.NextAction)
		}
	}
	if len(actions) != 2 || actions[0] != action || actions[1] != "Resume" {
		t.Fatal("checkpoint history changed")
	}
	url := strings.TrimSuffix(strings.TrimSpace(run("server-start")), "/rpc") + "/dashboard/session/" + id
	page := dashboardPage(t, url+"/activity", 200, "Resume")
	if !strings.Contains(page, "&lt;resume&gt;"+strings.Repeat("&amp;", 180000)) {
		t.Fatal("dashboard lost escaped checkpoint text")
	}
	run("server-stop")
}
