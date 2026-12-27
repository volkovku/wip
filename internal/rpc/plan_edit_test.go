package rpc_test

import (
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

func TestEditorRPC(t *testing.T) {
	_, db := stepServer(t, time.Now)
	handler := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{EditPlan: store.EditPlan(db, time.Now), TrackQuery: store.TrackQuery(db, time.Now), History: store.History(db)})
	const params = `{"session_id":"` + stepSession + `","summary":"One"`
	for _, bad := range []string{params + `,"details":null}`, params + `,"task_id":7}`, params + `,"summary":"duplicate"}`, `{"summary":"no session"}`} {
		if got := sendStep(handler, "task.add", bad).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Fatal(got)
		}
	}
	if got := sendStep(handler, "task.add", strings.Replace(params, stepSession, "00000000-0000-0000-0000-000000000001", 1)+"}").Body.String(); !hasErrorCode(got, rpc.CodeSessionNotFound) {
		t.Fatal(got)
	}
	got := sendStep(handler, "task.add", params+"}").Body.String()
	if !strings.Contains(got, `"revision":1,"approval":"pending","task_id":4`) {
		t.Fatal(got)
	}
	log := sendStep(handler, "session.history", `{"session_id":"`+stepSession+`","commands":true}`).Body.String()
	if !strings.Contains(log, `"rejected":3`) || !strings.Contains(log, `"succeeded":1`) {
		t.Fatal(log)
	}
}

func TestEditorBodyValidation(t *testing.T) {
	_, db := stepServer(t, time.Now)
	handler := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{EditPlan: store.EditPlan(db, time.Now), TrackQuery: store.TrackQuery(db, time.Now), History: store.History(db)})
	const params = `{"session_id":"` + stepSession + `","summary":"One"`
	if got := sendStep(handler, "task.add", params+`,"details":"`+strings.Repeat("x", rpc.MaxIssueBytes+1)+`"}`).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
		t.Fatal(got)
	}
	if got := sendStep(handler, "task.add", params+"}").Body.String(); !strings.Contains(got, `"revision":1`) {
		t.Fatal(got)
	}
	if got := sendStep(handler, "task.add", params+"}").Body.String(); !strings.Contains(got, `"revision":2`) {
		t.Fatal(got)
	}
	for _, bad := range []string{`"details":"~~~\nUnfinished"`, `"details":"## Task 9 Hidden"`} {
		if got := sendStep(handler, "task.edit", `{"session_id":"`+stepSession+`","task_id":4,`+bad+"}").Body.String(); !hasErrorCode(got, rpc.CodeInvalidPlan) {
			t.Fatal(got)
		}
	}
}
