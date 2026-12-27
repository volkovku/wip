package main_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func TestTaskStart(t *testing.T) {
	cmd, db := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	id := strings.TrimSpace(run("session-start", "--project-id", "ader", "--issue", "goal", "--branch", "main", "--working-tree", "/missing"))
	path := cmd("server-state").Dir + "/plan.md"
	if err := os.WriteFile(path, []byte(linkPlan), 0600); err != nil {
		t.Fatal(err)
	}
	run("plan-import", "--session-id", id, path)
	failure(t, cmd("task-start", "3", "--session-id", id), "approval")
	run("plan-approve", "--session-id", id, "--revision", "1")
	failure(t, cmd("task-start", "999", "--session-id", id), "Check the task ID and --session-id")
	if got := run("task-start", "3", "--session-id", id, "--actor", "worker", "--if-version", "3"); got != "1\n" {
		t.Fatal(got)
	}
	run("server-stop")
	run("server-start")
	failure(t, cmd("task-start", "3", "--session-id", id, "--actor", "worker"), "wip task-show 3 --session-id "+id)
	if err := os.WriteFile(path, []byte(strings.Replace(linkPlan, "Distinguish links", "Distinguish all links", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	run("plan-import", "--session-id", id, path)
	run("plan-approve", "--session-id", id, "--revision", "2")
	failure(t, cmd("task-start", "3", "--session-id", id), "claimed")
	run("step-finish", "1", "--session-id", id, "--outcome", "failed")
	var result rpc.StepStartResult
	if err := json.Unmarshal([]byte(run("task-start", "3", "--session-id", id, "--json")), &result); err != nil || result.SessionID != id || result.ProjectID != "ader" || result.StepID != 2 || result.TaskID == nil || *result.TaskID != 3 {
		t.Fatal(result, err)
	}
	if _, err := time.Parse(time.RFC3339Nano, result.StartedAt); err != nil || !strings.HasSuffix(result.StartedAt, "Z") {
		t.Fatal(result, err)
	}
	var actors string
	if err := db.QueryRow(`SELECT group_concat(actor_id) FROM (SELECT * FROM command_invocations WHERE command='task-start' AND outcome='succeeded' ORDER BY invocation_id)`).Scan(&actors); err != nil || actors != "worker,agent" {
		t.Fatal(actors, err)
	}
	run("server-stop")
}
