package rpc_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

const claimThree = `{"session_id":"` + stepSession + `","task_id":3}`

func TestTaskClaims(t *testing.T) {
	handler, db := stepServer(t, func() time.Time { return time.UnixMicro(stepEpoch + 9) })
	check := func(method, params, want string) {
		t.Helper()
		if got := sendStep(handler, method, params).Body.String(); !strings.Contains(got, want) {
			t.Fatalf("%s: %s", method, got)
		}
	}
	refuse := func(method, params string, code int) {
		t.Helper()
		if got := sendStep(handler, method, params).Body.String(); !hasErrorCode(got, code) {
			t.Fatalf("%s: %s", method, got)
		}
	}
	finish := func(id int, outcome string) string {
		t.Helper()
		params := fmt.Sprintf(`{"session_id":"%s","step_id":%d,"outcome":"%s"}`, stepSession, id, outcome)
		check("step.finish", params, `"outcome":"`+outcome+`"`)
		return params
	}
	refuse("task.start", claimThree, rpc.CodePlanNotFound)
	check("plan.import", planThree, `"revision":1`)
	refuse("task.start", claimThree, rpc.CodeApprovalRequired)
	check("plan.reject", rejectOne, `"approval":"rejected"`)
	refuse("task.start", claimThree, rpc.CodeApprovalRequired)
	check("step.start", strings.Replace(openThree, "review", "implementation", 1), `"step_id":1`)
	check("plan.approve", decisionOne, `"approval":"approved"`)
	if _, err := db.Exec("INSERT INTO tasks VALUES (?,5,'open')", stepSession); err != nil {
		t.Fatal(err)
	}
	refuse("task.start", strings.Replace(claimThree, ":3", ":5", 1), rpc.CodeTaskNotFound)
	refuse("task.start", strings.Replace(claimThree, ":3", ":9", 1), rpc.CodeTaskNotFound)
	if _, err := db.Exec("UPDATE tasks SET state='closed' WHERE task_id=4"); err != nil {
		t.Fatal(err)
	}
	refuse("task.start", strings.Replace(claimThree, ":3", ":4", 1), rpc.CodeScopeClosed)
	start := make(chan struct{})
	replies := make(chan string, 2)
	for _, actor := range []string{"worker A", "worker B"} {
		go func() {
			<-start
			replies <- sendStep(handler, "task.start", strings.TrimSuffix(claimThree, "}")+`,"actor":"`+actor+`"}`).Body.String()
		}()
	}
	close(start)
	a, b := <-replies, <-replies
	if hasErrorCode(a, rpc.CodeTaskClaimed) {
		a, b = b, a
	}
	if !hasErrorCode(b, rpc.CodeTaskClaimed) || !strings.Contains(a, `"step_id":2,"task_id":3,"started_at":"2026-01-01T00:00:00.000009Z"`) {
		t.Fatal(a, b)
	}
	var events string
	err := db.QueryRow(`SELECT group_concat(e.kind||':'||coalesce(e.step_id,'-')) FROM
 (SELECT * FROM events ORDER BY event_id) e JOIN command_invocations i USING(session_id,invocation_id)
 JOIN steps s ON s.session_id=i.session_id AND s.step_id=i.step_id
 WHERE i.command='task-start' AND i.outcome='succeeded' AND i.actor_id IN ('worker A','worker B') AND i.actor_id=e.actor_id
 AND i.task_id=3 AND e.task_id=3 AND e.revision=1 AND e.recorded_at=s.started_at AND s.step_id=2 AND s.name='implementation'`).Scan(&events)
	if err != nil || events != "task-started:-,step-started:2" {
		t.Fatal(events, err)
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM command_invocations WHERE command='task-start' AND outcome='succeeded'").Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
	if err := db.QueryRow("SELECT count(*) FROM command_invocations WHERE command='task-start' AND outcome='rejected'").Scan(&count); err != nil || count != 7 {
		t.Fatal(count, err)
	}
	finish(1, "succeeded")
	refuse("task.start", claimThree, rpc.CodeTaskClaimed)
	refuse("plan.import", planFour, rpc.CodeActiveTask)
	check("plan.reject", rejectOne, `"approval":"rejected"`)
	finish(2, "cancelled")
	refuse("task.start", claimThree, rpc.CodeApprovalRequired)
	check("plan.approve", decisionOne, `"approval":"approved"`)
	check("task.start", claimThree, `"step_id":3`)
	check("plan.import", strings.Replace(planThree, "Three", "Three\\n### Requirement 2\\nChanged", 1), `"revision":2`)
	finish(3, "interrupted")
	check("task.start", claimThree, `"step_id":4`)
	check("plan.approve", strings.Replace(decisionOne, "revision\":1", "revision\":2", 1), `"approval":"approved"`)
	refuse("task.start", claimThree, rpc.CodeTaskClaimed)
	failed := finish(4, "failed")
	refuse("step.finish", failed, rpc.CodeStepFinished)
	check("task.start", claimThree, `"step_id":5`)
	finish(5, "succeeded")
	check("plan.preview", `{"session_id":"`+stepSession+`"}`, `"approval":"approved"`)
	const other = "c57f0636-9391-43dd-9bcb-00dae2bfba4a"
	if _, err := db.Exec("INSERT INTO sessions VALUES (?,'ader','prompt','other','main','/missing',1767225600000000,NULL,1767225600000000)", other); err != nil {
		t.Fatal(err)
	}
	check("task.start", claimThree, `"step_id":6`)
	check("plan.import", strings.Replace(planThree, stepSession, other, 1), `"revision":1`)
	check("plan.approve", strings.Replace(decisionOne, stepSession, other, 1), `"approval":"approved"`)
	check("task.start", strings.Replace(claimThree, stepSession, other, 1), `"step_id":7`)
	finish(6, "succeeded")
	check("plan.import", planFour, `"revision":3`)
	check("plan.approve", strings.Replace(decisionOne, "revision\":1", "revision\":3", 1), `"approval":"approved"`)
	refuse("task.start", claimThree, rpc.CodeTaskNotFound)
	if _, err := db.Exec("UPDATE sessions SET finished_at=last_activity_at WHERE session_id=?", stepSession); err != nil {
		t.Fatal(err)
	}
	refuse("task.start", claimThree, rpc.CodeScopeClosed)
}

func TestGuardedClaims(t *testing.T) {
	server, db := stepServer(t, time.Now)
	check := func(method, params, part string) string {
		t.Helper()
		got := sendStep(server, method, params).Body.String()
		if !strings.Contains(got, part) {
			t.Fatal(got)
		}
		return got
	}
	check("plan.import", planThree, `"revision":1`)
	check("plan.approve", decisionOne, `"approval":"approved"`)
	version := func() int64 {
		t.Helper()
		var reply struct{ Result rpc.TaskDetail }
		got := check("task.show", claimThree, `"version":`)
		if err := json.Unmarshal([]byte(got), &reply); err != nil || reply.Result.Version <= 0 {
			t.Fatal(got, err)
		}
		return reply.Result.Version
	}
	first := version()
	check("step.start", strings.Replace(openThree, ":3", ":4", 1), `"step_id":1`)
	if version() != first {
		t.Fatal("unrelated step changed task version")
	}
	guarded := fmt.Sprintf(`{"session_id":"%s","task_id":3,"if_version":%d}`, strings.ToUpper(stepSession), first)
	results := make(chan string, 2)
	for range 2 {
		go func() { results <- sendStep(server, "task.start", guarded).Body.String() }()
	}
	a, b := <-results, <-results
	if hasErrorCode(a, rpc.CodeStaleTask) {
		a, b = b, a
	}
	if !strings.Contains(a, `"step_id":2`) || !hasErrorCode(b, rpc.CodeStaleTask) || !strings.Contains(b, "wip task-show 3 --session-id "+stepSession) {
		t.Fatal(a, b)
	}
	check("step.finish", `{"session_id":"`+stepSession+`","step_id":2,"outcome":"failed"}`, `"outcome":"failed"`)
	if got := sendStep(server, "task.start", guarded).Body.String(); !hasErrorCode(got, rpc.CodeStaleTask) {
		t.Fatal(got)
	}
	released := version()
	check("plan.import", planThree, `"revision":2`)
	if version() != released {
		t.Fatal("draft changed live version")
	}
	check("plan.approve", strings.Replace(decisionOne, "revision\":1", "revision\":2", 1), `"approval":"approved"`)
	if version() <= released {
		t.Fatal("approval did not update version")
	}
	if got := sendStep(server, "task.start", fmt.Sprintf(`{"session_id":"%s","task_id":3,"if_version":%d}`, stepSession, released)).Body.String(); !hasErrorCode(got, rpc.CodeStaleTask) {
		t.Fatal(got)
	}
	for _, fixture := range []string{"INSERT INTO task_blocks VALUES (?,3,'hold')", "INSERT INTO task_dependencies VALUES (?,2,3,4)", "INSERT INTO session_pauses VALUES (?,NULL)"} {
		if _, err := db.Exec(fixture, stepSession); err != nil {
			t.Fatal(err)
		}
		if got := sendStep(server, "task.start", claimThree).Body.String(); !hasErrorCode(got, rpc.CodeTaskBlocked) {
			t.Fatal(got)
		}
		if _, err := db.Exec("DELETE FROM task_blocks; DELETE FROM task_dependencies; DELETE FROM session_pauses"); err != nil {
			t.Fatal(err)
		}
	}
	check("task.start", claimThree, `"step_id":3`)
	for _, v := range []string{"0", "-1", "null", "1.5", "9223372036854775808"} {
		if got := sendStep(server, "task.start", strings.TrimSuffix(claimThree, "}")+`,"if_version":`+v+"}").Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Fatal(got)
		}
	}
}
