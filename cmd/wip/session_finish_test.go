package main_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func TestSessionFinish(t *testing.T) {
	bind := func(report string) string {
		return strings.TrimSuffix(report, "}") + `,"source_revision":"example-42","source_digest":"agent-supplied"}`
	}
	cmd, _ := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	id := strings.TrimSpace(run("session-start", "--project-id", "a", "--issue", "goal", "--branch", "main", "--working-tree", "/missing"))
	path := cmd("server-state").Dir + "/plan.md"
	if err := os.WriteFile(path, []byte("# Goal\n## Checks\n- Check the highlight and counter.\n## Task 1 One"), 0600); err != nil {
		t.Fatal(err)
	}
	reject := func(reason string) {
		t.Helper()
		failure(t, cmd("session-review", bind(approvalReport), "--session-id", id), reason)
		failure(t, cmd("session-finish", "--session-id", id), reason)
	}
	run("plan-import", path, "--session-id", id)
	reject("Approve")
	run("plan-approve", "--session-id", id, "--revision", "1")
	reject("Start")
	run("task-done", "1", "--session-id", id)
	reject("checks")
	pass := strings.Replace(failedCheck, "failed", "passed", 1)
	run("session-verify", pass, "--session-id", id)
	failure(t, cmd("session-finish", "--session-id", id), "Review")
	cli := editorCLI{t, cmd, id}
	decision := cli.reviewEvent("session-review", bind(changesReport))
	failure(t, cmd("session-finish", "--session-id", id), "Correct")
	cli.run("correction-add", reviewBatch(decision))
	cli.run("correction-check", strings.NewReplacer(`"base"`, `"example-42"`, `"B"`, `"agent-supplied"`).Replace(correctionPass(decision, 2, "second")))
	cli.run("correction-check", strings.NewReplacer(`"base"`, `"example-42"`, `"B"`, `"agent-supplied"`).Replace(correctionPass(decision, 1, "first")))
	run("session-verify", pass, "--session-id", id)
	run("session-review", bind(approvalReport), "--session-id", id)
	run("session-pause", "--session-id", id)
	reject("paused")
	run("session-resume", "--session-id", id)
	run("session-verify", strings.Replace(failedCheck, "failed", "invalidated", 1), "--session-id", id)
	if got := run("session-next", "--session-id", id, "--json"); !strings.Contains(got, `"action":"verify"`) {
		t.Fatal(got)
	}
	reject("checks")
	run("session-verify", pass, "--session-id", id)
	step := strings.TrimSpace(run("step-start", "Review note", "--session-id", id))
	for _, name := range []string{"session-next", "session-status"} {
		got := run(name, "--session-id", id, "--json")
		if !strings.Contains(got, "step-finish "+step) || !strings.Contains(got, `"step-finish"`) {
			t.Fatal(got)
		}
	}
	dashboardPage(t, strings.TrimSuffix(strings.TrimSpace(run("server-start")), "/rpc")+"/dashboard/session/"+id, 200, "step-finish "+step, `href="/dashboard/session/`+id+`/activity">Activity`)
	failure(t, cmd("session-finish", "--session-id", id), "step-finish "+step)
	run("step-finish", step, "--session-id", id, "--outcome", "succeeded")
	results := make(chan string, 2)
	for range 2 {
		c := cmd("session-finish", "--session-id", id, "--json")
		go func() { out, _ := c.CombinedOutput(); results <- string(out) }()
	}
	var finished string
	for range 2 {
		got := <-results
		if strings.Contains(got, "closed") {
			continue
		}
		var result struct {
			State    string
			Finished string `json:"finished_at"`
		}
		if err := json.Unmarshal([]byte(got), &result); err != nil || result.State != "finished" || finished != "" {
			t.Fatal(got)
		}
		finished = result.Finished
	}
	if _, err := time.Parse(time.RFC3339Nano, finished); err != nil || !strings.HasSuffix(finished, "Z") {
		t.Fatal(finished)
	}
	failure(t, cmd("session-resume", "--session-id", id), "closed")
	failure(t, cmd("session-review", bind(approvalReport), "--session-id", id), "closed")
	history := run("session-history", "--session-id", id, "--json")
	if strings.Count(history, "session-finished") != 1 || strings.Count(history, `"kind":"session-review"`) != 2 || !strings.Contains(history, finished) {
		t.Fatal(history)
	}
	status := run("session-status", "--session-id", id, "--json")
	if !strings.Contains(status, `"finished_at":"`+finished) {
		t.Fatal(status)
	}
	run("server-stop")
	endpoint := strings.TrimSpace(run("server-start"))
	dashboardPage(t, strings.TrimSuffix(endpoint, "/rpc")+"/dashboard/session/"+id, 200, "Finished", "Session finished", "approved")
	dashboardPage(t, strings.TrimSuffix(endpoint, "/rpc")+"/dashboard/session/"+id+"/activity", 200, "changes_requested")
	if run("session-history", "--session-id", id, "--json") != history || run("session-status", "--session-id", id, "--json") != status {
		t.Fatal("restart changed completion")
	}
	if got := run("session-list", "--json"); !strings.Contains(got, `"state":"finished"`) {
		t.Fatal(got)
	}
	if got := run("session-list"); !strings.Contains(got, id+"\ta\tfinished") {
		t.Fatal(got)
	}
	run("server-stop")
}
