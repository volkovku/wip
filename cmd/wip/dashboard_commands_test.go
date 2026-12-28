package main_test

import (
	"database/sql"
	"os"
	"strings"
	"testing"
)

func TestDashboardCommands(t *testing.T) {
	cmd, db := sessionServer(t)
	run := func(args ...string) string { return strings.TrimSpace(output(t, cmd(args...))) }
	base := strings.TrimSuffix(run("server-start"), "/rpc") + "/dashboard/"
	id := run("session-start", "--project-id", "ader", "--issue", "goal", "--branch", "main", "--working-tree", "/missing")
	file := cmd("server-state").Dir + "/plan.md"
	if err := os.WriteFile(file, []byte(dashboardPlan), 0600); err != nil {
		t.Fatal(err)
	}
	run("session-status", "--session-id", id)
	run("plan-import", file, "--session-id", id)
	run("plan-approve", "--session-id", id, "--revision", "1")
	run("session-next", "--session-id", id)
	step := run("task-start", "3", "--session-id", id, "--actor", "Ada")
	run("session-next", "--session-id", id)
	run("step-finish", step, "--session-id", id, "--outcome", "interrupted")
	url := base + "session/" + id
	check := func() {
		t.Helper()
		var calls, events, taskCalls, taskEvents int
		err := db.QueryRow(`SELECT count(*), (SELECT count(*) FROM events WHERE session_id=?),count(*) FILTER(WHERE task_id=3), (SELECT count(*) FROM events WHERE session_id=? AND task_id=3) FROM command_invocations WHERE session_id=?`, id, id, id).Scan(&calls, &events, &taskCalls, &taskEvents)
		if err != nil || calls != 8 || events != 6 || taskCalls != 2 || taskEvents != 3 {
			t.Fatal(calls, events, taskCalls, taskEvents, err)
		}
	}
	check()
	if strings.Contains(dashboardPage(t, url+"/activity", 200, "Timeline", "Commands"), "session-next") {
		t.Fatal("unsolicited calls")
	}
	dashboardPage(t, url+"/activity?view=commands", 200, "8 calls", "session-start", "session-next", "task-start", "step-finish", "Server processing", "Client validation", "Response bytes")
	limited := dashboardPage(t, url+"/activity?task=3&view=commands", 200, "2 calls", "task-start", "step-finish", "Ada")
	if strings.Contains(limited, "session-next") || strings.Contains(limited, "session-start") {
		t.Fatal("unfiltered calls")
	}
	dashboardPage(t, url+"/activity?view=commands&task=99", 200, "No recorded calls", "#99")
	dashboardPage(t, url+"/activity?view=other", 400)
	dashboardPage(t, url+"/activity?view=commands&before=8", 400)
	dashboardPage(t, url+"/plan", 200, "Approval approved")
	for range 2 {
		stream := dashboardStream(t, base+"events?session="+id)
		if msg := <-stream; msg != "data: refresh" {
			t.Fatal(msg)
		}
		dashboardPage(t, url+"/activity?view=commands", 200, "8 calls")
	}
	check()
	failure(t, cmd("task-show", "99", "--session-id", id), "task not found")
	dashboardPage(t, url+"/activity?view=commands", 200, "9 calls", "#99", "rejected")
	dashboardPage(t, url+"/activity?task=99&view=commands", 200, "1 call", "task-show", "rejected")
	write, err := sql.Open("sqlite", cmd("server-state").Dir+"/data/wip/wip.db")
	if err != nil {
		t.Fatal(err)
	}
	defer write.Close()
	if _, err := write.Exec("UPDATE sessions SET finished_at=last_activity_at WHERE session_id=?", id); err != nil {
		t.Fatal(err)
	}
	run("session-status", "--session-id", id)
	dashboardPage(t, url+"/activity?view=commands", 200, "9 calls", "After finish", "session-status", "Finished")
	dashboardPage(t, url+"/plan?revision=1", 200, "Approval approved", `data-revision="1"`, "Русский")
	run("server-stop")
}
