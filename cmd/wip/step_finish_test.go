package main_test

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestStepFinishRestart(t *testing.T) {
	cmd, db, scope := sessionServerWithScope(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	id := strings.TrimSpace(run("session-start", "--project-id", "ader", "--issue", "goal", "--branch", "main", "--working-tree", "/missing"))
	write, err := sql.Open("sqlite", cmd("server-state").Dir+"/data/wip/wip.db")
	if err != nil {
		t.Fatal(err)
	}
	defer write.Close()
	if _, err := write.Exec("INSERT INTO tasks VALUES (?,3,'open')", id); err != nil {
		t.Fatal(err)
	}
	for i, outcome := range []string{"failed", "succeeded", "cancelled", "interrupted"} {
		args := []string{"step-start", "Review", "--session-id", id}
		task := "null"
		if i < 2 {
			args = append(args, "--task-id", "3")
			task = "3"
		}
		step := strings.TrimSpace(run(args...))
		if step != fmt.Sprint(i+1) {
			t.Fatalf("step %q", step)
		}
		var start int64
		if err := db.QueryRow("SELECT started_at FROM steps WHERE session_id=? AND step_id=? AND name='Review' AND outcome IS NULL AND finished_at IS NULL AND finish_observed=0", id, step).Scan(&start); err != nil {
			t.Fatal(err)
		}
		if outcome == "interrupted" {
			run("server-stop")
			run("server-start")
			testOwner(t, scope)
			var unchanged int
			err := db.QueryRow(`SELECT count(*) FROM steps JOIN sessions USING(session_id)
 WHERE session_id=? AND step_id=? AND steps.started_at=last_activity_at AND steps.started_at=? AND steps.finished_at IS NULL AND outcome IS NULL AND finish_observed=0`, id, step, start).Scan(&unchanged)
			if err != nil || unchanged != 1 {
				t.Fatalf("after restart %d: %v", unchanged, err)
			}
		}
		args = []string{"step-finish", step, "--outcome", outcome, "--session-id", "{" + id + "}"}
		if i%2 == 1 {
			args = append(args, "--json")
		}
		want := step + " " + outcome + "\n"
		var finish, activity int64
		var observed bool
		var size int
		got := run(args...)
		err := db.QueryRow(`SELECT p.finished_at,s.last_activity_at,p.finish_observed,i.response_bytes FROM steps p
 JOIN sessions s USING(session_id) JOIN command_invocations i USING(session_id,step_id)
 JOIN events e USING(session_id,invocation_id,step_id)
 WHERE p.session_id=? AND p.step_id=? AND p.started_at=? AND p.outcome=? AND p.task_id IS i.task_id AND p.task_id IS e.task_id
 AND e.kind='step-finished' AND e.recorded_at=p.finished_at AND i.command='step-finish' AND i.outcome='succeeded' AND i.origin='server'`, id, step, start, outcome).Scan(&finish, &activity, &observed, &size)
		if err != nil || finish < start || finish != activity || observed != (outcome == "interrupted") {
			t.Fatalf("finish %d, activity %d, observed %t: %v", finish, activity, observed, err)
		}
		result := fmt.Sprintf(`{"session_id":"%s","project_id":"ader","step_id":%s,"task_id":%s,"finished_at":"%s","outcome":"%s","finish_observed":%t}`, id, step, task, time.UnixMicro(finish).UTC().Format(time.RFC3339Nano), outcome, observed)
		if i%2 == 1 {
			want = result + "\n"
		}
		if got != want || size != len(result) {
			t.Fatalf("got %q, want %q, result bytes %d", got, want, size)
		}
	}
	run("server-stop")
	var n int
	if err := db.QueryRow("SELECT count(*) FROM tasks WHERE state='open' AND task_id=3").Scan(&n); err != nil || n != 1 {
		t.Fatalf("task %d: %v", n, err)
	}
	var outcomes string
	if err := db.QueryRow("SELECT group_concat(outcome) FROM (SELECT outcome FROM steps ORDER BY step_id)").Scan(&outcomes); err != nil || outcomes != "failed,succeeded,cancelled,interrupted" {
		t.Fatalf("outcomes %s: %v", outcomes, err)
	}
}

func TestStepErrors(t *testing.T) {
	cmd, db := sessionServer(t)
	id := strings.TrimSpace(output(t, cmd("session-start", "--project-id", "ader", "--issue", "goal", "--branch", "main", "--working-tree", "/missing")))
	other := strings.TrimSpace(output(t, cmd("session-start", "--project-id", "other", "--issue", "goal", "--branch", "main", "--working-tree", "/missing")))
	unknown := "51a935b3-1f24-4832-92e4-712ce2504917"
	failure(t, cmd("step-start", "Review", "--session-id", unknown, "--json"), "session not found")
	if got := output(t, cmd("step-start", "Review", "--session-id", id)); got != "1\n" {
		t.Fatal(got)
	}
	for _, session := range []string{unknown, other} {
		hint := "step not found"
		if session == unknown {
			hint = "session not found"
		}
		failure(t, cmd("step-finish", "1", "--session-id", session, "--outcome", "failed", "--json"), hint)
	}
	if got := output(t, cmd("step-finish", "1", "--session-id", id, "--outcome", "succeeded")); got != "1 succeeded\n" {
		t.Fatal(got)
	}
	failure(t, cmd("step-finish", "1", "--session-id", id, "--outcome", "failed", "--json"), "already finished")
	output(t, cmd("server-stop"))
	var rows int
	if err := db.QueryRow("SELECT (SELECT count(*) FROM events)+(SELECT count(*) FROM command_invocations)").Scan(&rows); err != nil || rows != 10 {
		t.Fatalf("history %d: %v", rows, err)
	}
}
