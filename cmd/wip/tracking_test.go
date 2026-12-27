package main_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/volkovku/wip/internal/rpc"
)

func TestLocalRejections(t *testing.T) {
	cmd, _ := sessionServer(t)
	id := strings.TrimSpace(output(t, cmd("start-session", "--project-id", "ader", "--issue", "private prompt", "--branch", "main", "--working-tree", "/missing/private")))
	for _, args := range [][]string{
		{"task-check", "3", `{"notes":"private report"}`, "--session-id", id},
		{"step-start", "private credential", "--unknown", "--session-id=" + id, "--task-id", "3"},
		{"task-show", "bad", "--session-id", id},
		{"step-start", "private", "--session-id", "invalid"},
		{"step-start", "private", "--session-id", id, "--session-id", id},
		{"plan-export", "--session-id", "51a935b3-1f24-4832-92e4-712ce2504917", "--revision", "0"},
	} {
		call := cmd(args...)
		if out, err := call.Output(); err == nil || call.ProcessState.ExitCode() != 2 || len(out) != 0 {
			t.Fatal(args, err, string(out))
		}
	}
	failure(t, cmd("plan-import", "/missing/private", "--session-id", id), "plan")
	call := cmd("task-handoff", "3", "-", "--session-id", id)
	call.Stdin = strings.NewReader("private report")
	failure(t, call, "invalid handoff")
	events := output(t, cmd("session-history", "--session-id", id, "--json"))
	if strings.Count(events, `"event_id":`) != 1 {
		t.Fatal(events)
	}
	got := output(t, cmd("session-history", "--session-id", id, "--json", "--commands"))
	var history rpc.History
	if err := json.Unmarshal([]byte(got), &history); err != nil || history.Commands == nil || strings.Contains(got, "private") {
		t.Fatal(got, err)
	}
	log := history.Commands
	if len(log.Rows) != 7 || log.Work.ByOutcome["rejected"] != 5 || log.Rows[0].Command != "session-start" {
		t.Fatal(got)
	}
	for i, command := range []string{"task-check", "step-start", "task-show", "plan-import", "task-handoff"} {
		row := log.Rows[i+1]
		if row.Command != command || row.Origin != "client" || row.Outcome != "rejected" || row.DurationMS == nil || row.ResponseBytes != nil || row.ErrorCode == "" || row.Finished == "" {
			t.Fatal(row)
		}
		if (i == 0 || i == 1 || i == 4) && (row.TaskID == nil || *row.TaskID != 3) {
			t.Fatal(row)
		}
	}
	output(t, cmd("server-stop"))
	failure(t, cmd("plan-import", "/missing/private", "--session-id", id), "plan")
}
