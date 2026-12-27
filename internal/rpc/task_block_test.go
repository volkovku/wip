package rpc_test

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func TestTaskBlocks(t *testing.T) {
	server, db := stepServer(t, time.Now)
	check := func(method, params, part string) string {
		t.Helper()
		got := sendStep(server, method, params).Body.String()
		if !strings.Contains(got, part) {
			t.Fatal(got)
		}
		return got
	}
	reject := func(method, params string, code int) {
		t.Helper()
		if got := sendStep(server, method, params).Body.String(); !hasErrorCode(got, code) {
			t.Fatal(got)
		}
	}
	const block = `{"session_id":"` + stepSession + `","task_id":3,"reason":"  Wait\r\n\tmore  ","actor":"Ada"}`
	reject("task.block", block, rpc.CodePlanNotFound)
	check("plan.import", planThree, `"revision":1`)
	reject("task.unblock", claimThree, rpc.CodeNotBlocked)
	for _, reason := range []string{`null`, `" "`, `"\u001b"`, `"\ud800"`, `false`} {
		reject("task.block", strings.TrimSuffix(claimThree, "}")+`,"reason":`+reason+"}", rpc.CodeInvalidParams)
	}
	reject("task.block", claimThree, rpc.CodeInvalidParams)
	reject("task.unblock", block, rpc.CodeInvalidParams)
	reject("task.block", strings.Replace(block, ":3", ":0", 1), rpc.CodeInvalidParams)
	reject("task.block", strings.Replace(block, ":3", ":9", 1), rpc.CodeTaskNotFound)
	results := make(chan string, 2)
	for range 2 {
		go func() { results <- sendStep(server, "task.block", block).Body.String() }()
	}
	a, b := <-results, <-results
	if hasErrorCode(a, rpc.CodeAlreadyBlocked) {
		a, b = b, a
	}
	if !strings.Contains(a, `"revision":1,"version":2`) || !hasErrorCode(b, rpc.CodeAlreadyBlocked) {
		t.Fatal(a, b)
	}
	check("task.show", claimThree, `"block_reason":"  Wait\r\n\tmore  "`)
	check("plan.approve", decisionOne, `"approval":"approved"`)
	reject("task.start", claimThree, rpc.CodeTaskBlocked)
	check("task.unblock", claimThree, `"version":4`)
	check("task.start", claimThree, `"step_id":1`)
	check("task.block", block, `"version":7`)
	reject("task.unblock", strings.TrimSuffix(claimThree, "}")+`,"if_version":2}`, rpc.CodeStaleTask)
	check("step.finish", `{"session_id":"`+stepSession+`","step_id":1,"outcome":"failed"}`, `"outcome":"failed"`)
	check("task.show", claimThree, `"claim":null,"block_reason":"  Wait\r\n\tmore  "`)
	check("task.unblock", claimThree, `"version":9`)
	if _, err := db.Exec("CREATE TRIGGER reject_event BEFORE INSERT ON events BEGIN SELECT RAISE(ABORT,'fail'); END"); err != nil {
		t.Fatal(err)
	}
	reject("task.block", block, rpc.CodeInternalError)
	if _, err := db.Exec("DROP TRIGGER reject_event"); err != nil {
		t.Fatal(err)
	}
	check("task.show", claimThree, `"version":9`)
	check("task.block", block, `"version":10`)
	rec := httptest.NewRecorder()
	const body = `{"jsonrpc":"2.0","id":"%s","method":"task.unblock","params":` + claimThree + "}"
	server.ServeHTTP(rec, signed(fmt.Sprintf(body, strings.Repeat("x", 8<<20-len(body)+2))))
	if rec.Code != 413 {
		t.Fatal(rec.Code)
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM command_invocations WHERE command='task-unblock' AND outcome='failed' AND response_bytes IS NULL").Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
	check("task.show", claimThree, `"version":10`)
	check("plan.import", planFour, `"revision":2`)
	check("task.show", claimThree, `"version":10`)
	check("plan.approve", strings.Replace(decisionOne, ":1", ":2", 1), `"approval":"approved"`)
	reject("task.unblock", claimThree, rpc.CodeTaskNotFound)
	if _, err := db.Exec("UPDATE tasks SET state='closed' WHERE task_id=4"); err != nil {
		t.Fatal(err)
	}
	reject("task.block", strings.Replace(block, ":3", ":4", 1), rpc.CodeScopeClosed)
	if _, err := db.Exec("UPDATE sessions SET finished_at=last_activity_at"); err != nil {
		t.Fatal(err)
	}
	reject("task.block", block, rpc.CodeScopeClosed)
}
