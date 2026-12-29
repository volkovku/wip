package rpc_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func TestTaskOrder(t *testing.T) {
	writes, db := stepServer(t, time.Now)
	reads := queryServer(db)
	check := func(method, params, expected string) {
		t.Helper()
		server := writes
		if method == "task.list" || method == "session.next" {
			server = reads
		}
		if got := sendStep(server, method, params).Body.String(); !strings.Contains(got, expected) {
			t.Fatal(got)
		}
	}
	next := func(want string) { t.Helper(); check("session.next", querySession, want) }
	check("plan.import", planThree, `"revision":1`)
	check("plan.approve", decisionOne, `"approval":"approved"`)
	check("task.list", querySession, `"tasks":[{"task_id":3,"status":"open","summary":"Three"},{"task_id":4,"status":"open","summary":"Four"}]`)
	replies := make(chan string, 2)
	for _, params := range []string{claimThree, strings.Replace(claimThree, ":3", ":4", 1)} {
		go func() { replies <- sendStep(writes, "task.start", params).Body.String() }()
	}
	for range 2 {
		if got := <-replies; !strings.Contains(got, `"step_id":`) {
			t.Fatal(got)
		}
	}
	next(`"task_id":3`)
	check("task.list", querySession, `"task_id":4,"status":"active"`)
	for _, step := range []string{"1", "2"} {
		check("step.finish", `{"session_id":"`+stepSession+`","step_id":`+step+`,"outcome":"failed"}`, `"outcome":"failed"`)
	}
	next(`"action":"start"`)
	check("task.start", claimThree, `"step_id":3`)
	check("step.finish", `{"session_id":"`+stepSession+`","step_id":3,"outcome":"succeeded"}`, `"outcome":"succeeded"`)
	check("plan.import", planFour, `"revision":2`)
	check("plan.approve", strings.Replace(decisionOne, ":1", ":2", 1), `"approval":"approved"`)
	next(`"task_id":4`)
	if _, err := db.Exec("UPDATE tasks SET state='closed' WHERE task_id=4"); err != nil {
		t.Fatal(err)
	}
	next(`"action":"review"`)
	check("plan.import", strings.Replace(planFour, "## Task", `## Checks\n- go test ./...\n## Task`, 1), `"revision":3`)
	check("plan.approve", strings.Replace(decisionOne, ":1", ":3", 1), `"approval":"approved"`)
	next(`"action":"start"`)
	check("task.done", strings.Replace(claimThree, ":3", ":4", 1), `"revision":3`)
	next(`"action":"verify"`)
	if _, err := db.Exec("UPDATE sessions SET finished_at=last_activity_at"); err != nil {
		t.Fatal(err)
	}
	next(`"action":"finished"`)
	check("task.list", querySession, `"tasks":[{"task_id":4,"status":"closed","summary":"Four"}]`)
	raw := timedRead(reads, "task.list", querySession)
	var response struct{ Result rpc.TaskList }
	if err := json.Unmarshal([]byte(raw), &response); err != nil || len(response.Result.Tasks) != 1 {
		t.Fatal(raw, err)
	}
	work := response.Result.Tasks[0].Work
	if work == nil || work.ElapsedUS < 0 || work.RunningSince != "" {
		t.Fatal(raw)
	}
	value, err := json.Marshal(work)
	if err != nil || !strings.Contains(strings.Replace(raw, `"work":`+string(value)+",", "", 1), `"tasks":[{"task_id":4,"status":"closed","summary":"Four"}]`) {
		t.Fatal(raw, err)
	}
	if got := sendStep(reads, "task.list", openThree).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
		t.Fatal(got)
	}
}
