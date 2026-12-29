package rpc_test

import (
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

func TestTaskHandoffs(t *testing.T) {
	dataHome := t.TempDir()
	writes, db := stepServerIn(t, time.Now, nil, dataHome)
	check := func(method, params, expected string) string {
		t.Helper()
		server := writes
		if method == "task.show" || method == "session.next" {
			server = queryServer(db)
		}
		got := sendStep(server, method, params).Body.String()
		if !strings.Contains(got, expected) {
			t.Fatal(got)
		}
		return got
	}
	check("plan.import", planThree, `"revision":1`)
	check("plan.approve", decisionOne, `"approval":"approved"`)
	const other = "51a935b3-1f24-4832-92e4-712ce2504918"
	if _, err := db.Exec(`INSERT INTO sessions VALUES (?,'ader','prompt','other','main','/missing',1767225600000000,NULL,1767225600000000);
INSERT INTO tasks VALUES (?,3,'open')`, other, other); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct{ id, name string }{{stepSession, "old"}, {other, "other"}, {stepSession, "Ada"}} {
		if _, err := db.Exec(`INSERT INTO task_handoffs(session_id,task_id,reporter,done,remaining,decisions,uncertainties) VALUES (?,3,?,'["one"]','["two"]','["three"]','["four"]')`, item.id, item.name); err != nil {
			t.Fatal(err)
		}
	}
	const report = `"handoff":{"reporter":"Ada","done":["one"],"remaining":["two"],"decisions":["three"],"uncertainties":["four"]}`
	want := check("task.show", claimThree, report)
	if strings.Contains(want, "old") || strings.Contains(want, "other") {
		t.Fatal(want)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	var err error
	db, err = store.OpenIn(t.Context(), dataHome)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if got := check("task.show", claimThree, report); got != want {
		t.Fatal(got)
	}
	check("session.next", querySession, `"action":"resume"`)
	if _, err := db.Exec("UPDATE tasks SET state='closed' WHERE session_id=? AND task_id=3", stepSession); err != nil {
		t.Fatal(err)
	}
	check("task.show", claimThree, `"status":"closed"`)
	check("session.next", querySession, `"task_id":4`)
	for _, params := range []string{querySession, openThree, strings.Replace(claimThree, ":3", ":0", 1), strings.Replace(claimThree, ":3", ":3.0", 1), strings.Replace(claimThree, ":3", ":9223372036854775808", 1)} {
		if got := sendStep(queryServer(db), "task.show", params).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Fatal(got)
		}
	}
}
