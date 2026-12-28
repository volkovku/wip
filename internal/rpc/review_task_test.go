package rpc_test

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

func TestReviewTaskRPC(t *testing.T) {
	server, db := stepServer(t, time.Now)
	reviews := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{RecordReview: store.RecordReview(db, time.Now), RecordTaskReview: store.RecordTaskReview(db, time.Now), TrackQuery: store.TrackQuery(db, time.Now)})
	const add = `{"session_id":"` + stepSession + `","summary":"Review #1","review_task":true`
	for _, bad := range []string{`,"requires":3}`, `,"review_id":1}`, `,"finding":2}`, `,"review_id":0,"finding":1}`, `,"review_id":1,"finding":null}`, `,"task_id":3}`} {
		if got := sendStep(server, "task.add", add+bad).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Fatal(got)
		}
	}
	expectDoneCall(t, server, "plan.import", planThree, `"revision":1`)
	if got := sendStep(server, "task.add", add+"}").Body.String(); !hasErrorCode(got, rpc.CodeApprovalRequired) {
		t.Fatal(got)
	}
	expectDoneCall(t, server, "plan.approve", decisionOne, `"approval":"approved"`)
	expectDoneCall(t, server, "task.done", claimThree, `"task_id":3`)
	const request = `{"session_id":"` + stepSession + `","task_id":3,"report":{"revision":1,"reporter":"Lin","source_revision":"base","source_digest":"B",`
	got := expectDoneCall(t, reviews, "task.review", request+`"risk":"boundary"}}`, `"event_id":`)
	var response struct{ Result rpc.ReviewActivityResult }
	if err := json.Unmarshal([]byte(got), &response); err != nil {
		t.Fatal(err)
	}
	expectDoneCall(t, server, "task.add", add+"}", `"task_id":5`, `"review_task":true`, `"approval":"approved"`)
	expectDoneCall(t, reviews, "task.review", request+fmt.Sprintf(`"request_id":%d,"decision":"approved","findings":[]}}`, response.Result.EventID), `"event_id":`)
	expectDoneCall(t, server, "task.show", `{"session_id":"`+stepSession+`","task_id":5}`, `"review_target":3`, `"status":"closed"`)
	expectDoneCall(t, server, "task.done", `{"session_id":"`+stepSession+`","task_id":4}`, `"task_id":4`)
	expectDoneCall(t, server, "task.add", `{"session_id":"`+stepSession+`","summary":"Review #2","review_task":true}`, `"task_id":6`, `"revision":1`)
	expectDoneCall(t, reviews, "session.review", `{"session_id":"`+stepSession+`","report":{"revision":1,"reporter":"Lin","source_revision":"base","source_digest":"B","decision":"approved","findings":[]}}`, `"decision":"approved"`)
	expectDoneCall(t, server, "session.status", querySession, `"completed":4,"total":4`, `"stage":"session-finish"`)
}
