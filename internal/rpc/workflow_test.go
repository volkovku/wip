package rpc_test

import (
	"strings"
	"testing"
	"time"
)

func TestWorkEligibility(t *testing.T) {
	writes, db := stepServer(t, time.Now)
	reads := queryServer(db)
	check := func(method, params string, expected ...string) {
		t.Helper()
		server := writes
		if method == "task.show" || method == "session.next" || method == "task.list" {
			server = reads
		}
		got := sendStep(server, method, params).Body.String()
		for _, part := range expected {
			if !strings.Contains(got, part) {
				t.Fatal(got)
			}
		}
	}
	next := func(expected ...string) { t.Helper(); check("session.next", querySession, expected...) }
	seed := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	const doc = `{"session_id":"` + stepSession + `","markdown":"# Goal\n## Task 4 Four\n## Task 3 Three\n## Task 5 Five"}`
	check("plan.import", doc, `"revision":1`)
	check("plan.reject", rejectOne, `"approval":"rejected"`)
	seed("INSERT INTO session_pauses VALUES (?,?)", stepSession, "Awaiting answer")
	next(`"action":"session-resume"`, "Awaiting answer")
	seed("DELETE FROM session_pauses")
	next(`"action":"correct"`)
	check("plan.approve", decisionOne, `"approval":"approved"`)
	check("task.start", claimThree, `"step_id":1`)
	seed("INSERT INTO session_pauses VALUES (?,NULL)", stepSession)
	next(`"action":"session-resume"`)
	seed("DELETE FROM session_pauses")
	next(`"action":"continue"`, `"task_id":3`)
	check("task.block", strings.TrimSuffix(claimThree, "}")+`,"reason":"Waiting for input"}`, `"version":`)
	seed("INSERT INTO task_dependencies VALUES (?,1,3,5),(?,1,3,4)", stepSession, stepSession)
	check("task.show", claimThree, `"status":"blocked"`, `"claim":{"actor":"agent","step_id":1}`, `"block_reason":"Waiting for input"`, `"unmet_prerequisites":[4,5]`)
	check("task.list", querySession, `"task_id":3,"status":"blocked"`)
	next(`"action":"start"`, `"task_id":4`)
	seed("INSERT INTO task_blocks VALUES (?,4,'Waiting for review'),(?,5,'Waiting for build')", stepSession, stepSession)
	next(`"action":"blocked"`, "#3", "Waiting for input", "#4", "Waiting for review", "#5", "Waiting for build", "task-show")
	check("task.unblock", claimThree, `"version":`)
	check("task.show", claimThree, `"block_reason":null`, `"status":"blocked"`, `"unmet_prerequisites":[4,5]`)
	seed("UPDATE tasks SET state='closed' WHERE task_id=4")
	next(`"action":"blocked"`, "#3", "#5")
	check("task.show", claimThree, `"unmet_prerequisites":[5]`)
	seed("UPDATE tasks SET state='closed' WHERE task_id=5")
	next(`"action":"continue"`, `"task_id":3`)
	check("task.show", claimThree, `"status":"active"`, `"unmet_prerequisites":[]`)
	seed("UPDATE tasks SET state='open' WHERE task_id=5")
	seed("INSERT INTO task_blocks VALUES (?,3,'Still waiting')", stepSession)
	check("plan.import", doc, `"revision":2`)
	check("task.show", claimThree, `"status":"blocked"`, `"unmet_prerequisites":[5]`, `"block_reason":"Still waiting"`)
	next(`"action":"blocked"`, `"draft":{"revision":2,"approval":"pending"}`)
	seed("UPDATE sessions SET finished_at=last_activity_at")
	seed("INSERT INTO session_pauses VALUES (?,NULL)", stepSession)
	next(`"action":"finished"`)
}
