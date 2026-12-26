package main_test

import (
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"uuid"
)

func TestSessionStep(t *testing.T) {
	cmd, db := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	id := strings.TrimSuffix(run("session-start", "--project-id", "ader", "--issue", "Preserve link selection across resize", "--branch", "issue/link-navigation", "--working-tree", "/src/ader-links"), "\n")
	if parsed, err := uuid.Parse(id); err != nil || parsed.String() != id {
		t.Fatalf("session ID %q", id)
	}
	var started, activity int64
	if err := db.QueryRow("SELECT started_at,last_activity_at FROM sessions WHERE session_id=?", id).Scan(&started, &activity); err != nil || started != activity {
		t.Fatalf("new activity %d, start %d, %v", activity, started, err)
	}
	if got := run("step-start", "Check links", "--session-id", id); got != "1\n" {
		t.Fatalf("step %q", got)
	}
	var at int64
	var size int
	err := db.QueryRow(`SELECT p.started_at,s.last_activity_at,i.response_bytes FROM steps p
 JOIN sessions s USING(session_id) JOIN command_invocations i USING(session_id,step_id)
 JOIN events e USING(session_id,invocation_id,step_id)
 WHERE s.session_id=? AND p.step_id=1 AND p.name='Check links' AND p.finished_at IS NULL AND p.outcome IS NULL AND p.finish_observed=0
 AND p.task_id IS NULL AND i.task_id IS NULL AND e.task_id IS NULL AND e.kind='step-started' AND e.recorded_at=p.started_at
 AND i.command='step-start' AND i.outcome='succeeded' AND i.origin='server' AND i.started_at<=p.started_at AND i.finished_at>=p.started_at AND i.duration_ms>=0`, id).Scan(&at, &activity, &size)
	if err != nil || at != activity || at < started {
		t.Fatalf("step %d, activity %d: %v", at, activity, err)
	}
	stamp := time.UnixMicro(at).UTC().Format(time.RFC3339Nano)
	want := fmt.Sprintf(`{"session_id":"%s","project_id":"ader","step_id":1,"task_id":null,"started_at":"%s"}`, id, stamp)
	if size != len(want) {
		t.Fatalf("result bytes %d, want %d", size, len(want))
	}
	for range 2 {
		if got := run("session-status", "--session-id", id); !strings.HasSuffix(got, "Started  "+time.UnixMicro(started).UTC().Format(time.RFC3339Nano)+"\nActivity "+stamp+"\n") {
			t.Errorf("status %q", got)
		}
		if got := run("session-status", "--session-id", id, "--json"); !strings.Contains(got, `"last_activity_at":"`+stamp+`"`) {
			t.Errorf("status %q", got)
		}
	}
	run("server-stop")
	var n int
	if err := db.QueryRow("SELECT (SELECT count(*) FROM steps)+(SELECT count(*) FROM events)+(SELECT count(*) FROM command_invocations)").Scan(&n); err != nil || n != 5 {
		t.Fatalf("rows %d, %v", n, err)
	}
}

func TestTaskStep(t *testing.T) {
	cmd, db := sessionServer(t)
	run := func(args ...string) string { return output(t, cmd(args...)) }
	session := func(project string) string {
		return strings.TrimSpace(run("session-start", "--project-id", project, "--issue", "goal", "--branch", "main", "--working-tree", "/missing"))
	}
	first, second := session(" ader "), session("other")
	write, err := sql.Open("sqlite", cmd("server-state").Dir+"/data/wip/wip.db")
	if err != nil {
		t.Fatal(err)
	}
	defer write.Close()
	if _, err := write.Exec("INSERT INTO tasks(session_id,task_id,state) VALUES (?,3,'open'),(?,3,'open'),(?,4,'closed'),(?,5,'open')", first, second, first, second); err != nil {
		t.Fatal(err)
	}
	if got := run("step-start", "Check links", "--session-id", first); got != "1\n" {
		t.Fatal(got)
	}
	for task, hint := range map[string]string{"2": "task not found", "4": "closed", "5": "task not found"} {
		failure(t, cmd("step-start", "Review", "--session-id", first, "--task-id", task, "--json"), hint)
	}
	for i, id := range []string{first, second} {
		got := run("step-start", "Review", "--session-id", strings.ToUpper(id), "--task-id", "3", "--json")
		var at int64
		var project string
		err := db.QueryRow(`SELECT s.project_id,p.started_at FROM steps p JOIN sessions s USING(session_id)
 JOIN command_invocations i USING(session_id,task_id,step_id)
 JOIN events e USING(session_id,invocation_id,step_id,task_id)
 WHERE p.session_id=? AND p.step_id=? AND p.name='Review' AND p.task_id=3 AND p.finished_at IS NULL
 AND i.command='step-start' AND e.kind='step-started' AND e.recorded_at=p.started_at`, id, i+2).Scan(&project, &at)
		want := fmt.Sprintf(`{"session_id":"%s","project_id":"%s","step_id":%d,"task_id":3,"started_at":"%s"}`+"\n", id, project, i+2, time.UnixMicro(at).UTC().Format(time.RFC3339Nano))
		if err != nil || got != want {
			t.Fatalf("step %q, want %q: %v", got, want, err)
		}
	}
	run("server-stop")
	for query, want := range map[string]int{"SELECT count(*) FROM tasks": 4, "SELECT count(*) FROM tasks WHERE state='open'": 3, "SELECT count(*) FROM steps WHERE finished_at IS NULL": 3, "SELECT count(*) FROM events": 5, "SELECT count(*) FROM command_invocations": 5} {
		var n int
		if err := db.QueryRow(query).Scan(&n); err != nil || n != want {
			t.Errorf("%s: %d, %v", query, n, err)
		}
	}
}

func TestStepInertNames(t *testing.T) {
	cmd, db := sessionServer(t)
	id := strings.TrimSpace(output(t, cmd("session-start", "--project-id", "ader", "--issue", "goal", "--branch", "main", "--working-tree", "/missing")))
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls.Add(1) }))
	defer server.Close()
	path := t.TempDir() + "/missing"
	for i, name := range []string{server.URL, path, "touch " + path, "  review\x1b[2J\n\u202e  ", "-dash"} {
		got := output(t, cmd("step-start", "--session-id", id, "--", name))
		if got != fmt.Sprintln(i+1) {
			t.Fatalf("start %q", got)
		}
		var stored string
		if err := db.QueryRow("SELECT name FROM steps WHERE step_id=?", i+1).Scan(&stored); err != nil || stored != name {
			t.Fatalf("stored %q: %v", stored, err)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("step fetched URL")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("step touched path: %v", err)
	}
	output(t, cmd("server-stop"))
}
