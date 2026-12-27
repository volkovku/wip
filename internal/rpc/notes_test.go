package rpc_test

import (
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

func TestCommentRPC(t *testing.T) {
	now := func() time.Time { return time.UnixMicro(stepEpoch) }
	_, db := stepServer(t, now)
	server := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{TrackQuery: store.TrackQuery(db, now), History: store.History(db), AddComment: store.AddComment(db, now)})
	const base = `{"session_id":"` + stepSession + `","text":"  check https://example.invalid/ && echo hi  "`
	for _, bad := range []string{`,"reason":"why"}`, `,"actor":null}`, `,"task_id":0}`, `,"text":"duplicate"}`, `,"extra":"private"}`} {
		if got := sendStep(server, "comment.add", base+bad).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Fatal(got)
		}
	}
	if got := sendStep(server, "comment.add", base+`,"task_id":19}`).Body.String(); !hasErrorCode(got, rpc.CodeTaskNotFound) {
		t.Fatal(got)
	}
	expectDoneCall(t, server, "comment.add", base+"}", `"event_id":1`, `"recorded_at":"2026-01-01T00:00:00Z"`)
	expectDoneCall(t, server, "session.history", querySession, `"actor":"agent"`, `"kind":"comment-added"`, `"text":"  check https://example.invalid/ \u0026\u0026 echo hi  "`)
	log := trackedCalls(t, server, querySession)
	if len(log.Rows) != 8 || log.Rows[6].Command != "comment-add" || log.Rows[6].Actor != "agent" || log.Rows[6].Outcome != "succeeded" || log.Work.ByOutcome["rejected"] != 6 {
		t.Fatal(log)
	}
}

func TestDecisionRPC(t *testing.T) {
	now := func() time.Time { return time.UnixMicro(stepEpoch) }
	_, db := stepServer(t, now)
	server := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{TrackQuery: store.TrackQuery(db, now), History: store.History(db), AddDecision: store.AddDecision(db, now)})
	const base = `{"session_id":"` + stepSession + `","text":"Keep it","actor":"Ada"`
	for _, bad := range []string{`,"reason":null}`, `,"reason":" "}`, `,"reason":"\u0000"}`, `,"reason":true}`} {
		if got := sendStep(server, "decision.add", base+bad).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Fatal(got)
		}
	}
	expectDoneCall(t, server, "decision.add", base+`,"reason":"Why"}`, `"event_id":1`)
	expectDoneCall(t, server, "session.history", querySession, `"actor":"Ada"`, `"kind":"decision-added"`, `"text":"Keep it"`, `"reason":"Why"`)
}
