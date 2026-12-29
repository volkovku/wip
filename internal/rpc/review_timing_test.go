package rpc_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

func TestReviewTimingRaceAndRollback(t *testing.T) {
	server, db := stepServer(t, time.Now)
	reviews := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{
		RecordReview: store.RecordReview(db, time.Now), AddCorrections: store.AddCorrections(db, time.Now),
		CheckCorrection: store.CheckCorrection(db, time.Now), TrackQuery: store.TrackQuery(db, time.Now),
	})
	expectDoneCall(t, server, "plan.import", planThree, `"revision":1`)
	expectDoneCall(t, server, "plan.approve", decisionOne, `"approval":"approved"`)
	expectDoneCall(t, server, "task.done", claimThree, `"task_id":3`)
	expectDoneCall(t, server, "task.done", `{"session_id":"`+stepSession+`","task_id":4}`, `"task_id":4`)
	const prefix = `{"session_id":"` + stepSession + `","report":{"revision":1,"reporter":"Lin",`
	got := expectDoneCall(t, reviews, "session.review", prefix+`"source_revision":"base","source_digest":"B","decision":"changes_requested","findings":["Fix"]}}`, `"event_id":`)
	var decision struct{ Result rpc.ReviewResult }
	if err := json.Unmarshal([]byte(got), &decision); err != nil {
		t.Fatal(err)
	}
	id := decision.Result.EventID
	expectDoneCall(t, reviews, "correction.add", prefix+fmt.Sprintf(`"review_id":%d,"corrections":[{"finding":1,"location":"ui","trigger":"resize","check":"smoke"}]}}`, id), `"event_id":`)
	expectDoneCall(t, server, "task.add", fmt.Sprintf(`{"session_id":"%s","review_task":true,"summary":"Fix","review_id":%d,"finding":1}`, stepSession, id), `"task_id":5`)
	const start = `{"session_id":"` + stepSession + `","name":"Fix","review_task":5,"actor":"tdd"}`
	for _, bad := range []string{`"review_task":null`, `"review_task":0`, `"review_task":5,"task_id":3`, `"review_task":5,"delivery_task":4`} {
		if got := sendStep(server, "step.start", strings.Replace(start, `"review_task":5`, bad, 1)).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Fatal(got)
		}
	}
	begin := make(chan struct{})
	replies := make(chan string, 2)
	for range 2 {
		go func() { <-begin; replies <- sendStep(server, "step.start", start).Body.String() }()
	}
	close(begin)
	first, second := <-replies, <-replies
	if hasErrorCode(first, rpc.CodeSessionPending) {
		first, second = second, first
	}
	if !strings.Contains(first, `"step_id":`) || !hasErrorCode(second, rpc.CodeSessionPending) {
		t.Fatalf("%s %s", first, second)
	}
	check := prefix + fmt.Sprintf(`"review_id":%d,"finding":1,"name":"smoke","outcome":"passed","started_at":"2026-01-01T10:00:00Z","finished_at":"2026-01-01T10:00:01Z","source_revision":"base","source_digest":"C"}}`, id)
	if _, err := db.Exec(`CREATE TRIGGER reject_report BEFORE INSERT ON review_activity BEGIN SELECT RAISE(ABORT,'report failure'); END`); err != nil {
		t.Fatal(err)
	}
	if got := sendStep(reviews, "correction.check", check).Body.String(); !hasErrorCode(got, rpc.CodeInternalError) {
		t.Fatal(got)
	}
	const show = `{"session_id":"` + stepSession + `","task_id":5}`
	expectDoneCall(t, server, "task.show", show, `"status":"open"`, `"claim":null`)
	if got := timedRead(server, "task.show", show); !strings.Contains(got, `"status":"active"`) || !strings.Contains(got, `"claim":null`) {
		t.Fatal(got)
	}
	if _, err := db.Exec("DROP TRIGGER reject_report"); err != nil {
		t.Fatal(err)
	}
	expectDoneCall(t, reviews, "correction.check", check, `"event_id":`)
	if got := timedRead(server, "task.show", show); !strings.Contains(got, `"status":"closed"`) || !strings.Contains(got, `"outcome":"succeeded"`) {
		t.Fatal(got)
	}
}

func timedRead(server http.Handler, method, params string) string {
	request := signed(`{"jsonrpc":"2.0","id":9,"method":"` + method + `","params":` + params + `}`)
	request.Header.Set("Wip-Work-Time", "1")
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, request)
	return recorder.Body.String()
}
