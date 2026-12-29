package rpc_test

import (
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

func TestRequiredChecksRPC(t *testing.T) {
	_, db := stepServer(t, time.Now)
	handler := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{
		EditPlan: store.EditPlan(db, time.Now), ListPlan: store.ListPlan(db),
		TrackQuery: store.TrackQuery(db, time.Now), History: store.History(db),
	})
	const params = `{"session_id":"` + stepSession + `"`
	if got := sendStep(handler, "task.add", params+`,"summary":"One"}`).Body.String(); !strings.Contains(got, `"revision":1`) {
		t.Fatal(got)
	}
	if got := sendStep(handler, "check.add", params+`,"name":"Build","task_id":4}`).Body.String(); !strings.Contains(got, `"revision":2`) {
		t.Fatal(got)
	}
	if got := sendStep(handler, "check.list", params+`,"task_id":4}`).Body.String(); !strings.Contains(got, `"checks":["Build"]`) || !strings.Contains(got, `"scope":"task"`) {
		t.Fatal(got)
	}
	for _, bad := range []string{`,"name":null`, `,"name":" "`, `,"name":"Build","task_id":0`, `,"name":"Build","name":"Other"`, `,"name":"Build","text":"wrong"`} {
		if got := sendStep(handler, "check.add", params+bad+"}").Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Fatal(got)
		}
	}
	if got := sendStep(handler, "check.list", params+`,"task_id":null}`).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
		t.Fatal(got)
	}
	if got := sendStep(handler, "session.history", params+`,"commands":true}`).Body.String(); !strings.Contains(got, `"rejected":6`) || !strings.Contains(got, `"succeeded":3`) || strings.Contains(got, "Build") {
		t.Fatal(got)
	}
}

func TestRequiredChecksEditRPC(t *testing.T) {
	t.Parallel()
	_, db := stepServer(t, time.Now)
	handler := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{
		EditPlan: store.EditPlan(db, time.Now), ListPlan: store.ListPlan(db),
		TrackQuery: store.TrackQuery(db, time.Now), History: store.History(db),
	})
	const params = `{"session_id":"` + stepSession + `"`
	sendStep(handler, "task.add", params+`,"summary":"One"}`)
	sendStep(handler, "check.add", params+`,"name":"Build"}`)
	for _, bad := range []string{`,"name":"Build"`, `,"name":"Build","new_name":null`, `,"name":"Build","new_name":" "`, `,"name":"Build","new_name":"Build","task_id":-1`} {
		if got := sendStep(handler, "check.edit", params+bad+"}").Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Fatal(got)
		}
	}
	if got := sendStep(handler, "check.delete", params+`,"name":"Build","new_name":"Other"}`).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
		t.Fatal(got)
	}
	if got := sendStep(handler, "check.edit", params+`,"name":"Build","new_name":"Review"}`).Body.String(); !strings.Contains(got, `"revision":3`) {
		t.Fatal(got)
	}
	if got := sendStep(handler, "check.delete", params+`,"name":"Build"}`).Body.String(); !hasErrorCode(got, rpc.CodeCheckNotFound) {
		t.Fatal(got)
	}
	if got := sendStep(handler, "check.delete", params+`,"name":"Review"}`).Body.String(); !strings.Contains(got, `"revision":4`) {
		t.Fatal(got)
	}
	if got := sendStep(handler, "check.add", params+`,"name":"`+strings.Repeat("x", rpc.MaxIssueBytes+1)+`"}`).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
		t.Fatal(got)
	}
	if got := sendStep(handler, "check.add", params+`,"name":"`+strings.Repeat("<", rpc.MaxIssueBytes)+`"}`).Body.String(); !hasErrorCode(got, rpc.CodePlanTooLarge) {
		t.Fatal(got)
	}
	if got := sendStep(handler, "check.list", params+"}").Body.String(); !strings.Contains(got, `"checks":[]`) || !strings.Contains(got, `"revision":4`) {
		t.Fatal(got)
	}
}
