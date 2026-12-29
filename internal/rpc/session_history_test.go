package rpc_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func TestSessionHistory(t *testing.T) {
	server, db := stepServer(t, func() time.Time { return time.UnixMicro(stepEpoch) })
	check := func(method, params, part string) string {
		t.Helper()
		got := sendStep(server, method, params).Body.String()
		if !strings.Contains(got, part) {
			t.Fatal(got)
		}
		return got
	}
	check("session.history", querySession, `"events":[]`)
	check("plan.import", planThree, `"revision":1`)
	check("plan.approve", decisionOne, `"approval":"approved"`)
	check("task.start", claimThree, `"step_id":1`)
	check("task.block", strings.TrimSuffix(claimThree, "}")+`,"reason":"Hold"}`, `"version":5`)
	for _, report := range []string{reportJSON, strings.Replace(reportJSON, "first", "later", 1)} {
		check("task.handoff", strings.TrimSuffix(claimThree, "}")+`,"report":`+report+"}", `"version":`)
	}
	check("task.unblock", claimThree, `"version":8`)
	check("step.finish", `{"session_id":"`+stepSession+`","step_id":1,"outcome":"interrupted"}`, `"finish_observed":true`)
	check("plan.import", planFour, `"revision":2`)
	const other = "c57f0636-9391-43dd-9bcb-00dae2bfba4a"
	if _, err := db.Exec("INSERT INTO sessions VALUES (?,'ader','prompt','other','main','/missing',1767225600000000,NULL,1767225600000000)", other); err != nil {
		t.Fatal(err)
	}
	check("plan.import", strings.Replace(planThree, stepSession, other, 1), `"revision":1`)
	if _, err := db.Exec("UPDATE sessions SET finished_at=last_activity_at WHERE session_id=?", stepSession); err != nil {
		t.Fatal(err)
	}
	all := check("session.history", querySession, `"event_id":10`)
	if strings.Contains(all, other) || strings.Contains(all, `"event_id":11`) || strings.Contains(all, `"command"`) {
		t.Fatal(all)
	}
	got := check("session.history", claimThree, `"task_id":3`)
	if got != check("session.history", claimThree, `"task_id":3`) {
		t.Fatal(got)
	}
	var reply struct{ Result rpc.History }
	if err := json.Unmarshal([]byte(got), &reply); err != nil {
		t.Fatal(err)
	}
	events := reply.Result.Events
	if len(events) != 7 || events[2].Reason != "Hold" || events[3].Report == nil || events[3].Report.Done[0] != "first" || events[4].Report == nil || events[4].Report.Done[0] != "later" || !events[6].Observed || events[6].Outcome != "interrupted" {
		t.Fatal(got)
	}
	for i, event := range events {
		if event.ID != int64(i+3) || event.Time != "2026-01-01T00:00:00Z" || event.InvocationID <= 0 {
			t.Fatal(got)
		}
	}
	check("session.history", strings.Replace(claimThree, ":3", ":8", 1), `"events":[]`)
	check("session.history", strings.Replace(querySession, stepSession, other, 1), `"event_id":11`)
	if got := sendStep(server, "session.history", strings.Replace(querySession, stepSession, "d57f0636-9391-43dd-9bcb-00dae2bfba4a", 1)).Body.String(); !hasErrorCode(got, rpc.CodeSessionNotFound) {
		t.Fatal(got)
	}
}
func TestHistoryLimit(t *testing.T) {
	t.Parallel()
	server, _ := stepServer(t, time.Now)
	if got := sendStep(server, "plan.import", planThree).Body.String(); !strings.Contains(got, `"revision":1`) {
		t.Fatal(got)
	}
	for range 2 {
		report := strings.Replace(reportJSON, "first", strings.Repeat("<", 710000), 1)
		if got := sendStep(server, "task.handoff", strings.TrimSuffix(claimThree, "}")+`,"report":`+report+"}").Body.String(); !strings.Contains(got, `"version":`) {
			t.Fatal(len(got))
		}
	}
	if rec := sendStep(server, "session.history", claimThree); rec.Code != 413 || !strings.Contains(rec.Body.String(), "exceeds 8 MiB") || strings.Contains(rec.Body.String(), `"events"`) {
		t.Fatal(rec.Code, rec.Body.Len())
	}
}

func TestCommandHistory(t *testing.T) {
	server, db := stepServer(t, func() time.Time { return time.UnixMicro(stepEpoch) })
	read := func(params string) rpc.CommandLog {
		t.Helper()
		got := sendStep(server, "session.history", params).Body.String()
		var reply struct{ Result rpc.History }
		if err := json.Unmarshal([]byte(got), &reply); err != nil || reply.Result.Commands == nil || strings.Contains(got, `"events"`) || strings.Contains(got, "private") {
			t.Fatal(got, err)
		}
		return *reply.Result.Commands
	}
	const task = `{"session_id":"` + stepSession + `","task_id":3,"commands":true}`
	const all = `{"session_id":"` + stepSession + `","commands":true}`
	if got := read(task); len(got.Rows) != 0 || got.Work.Count != 0 || got.Other.Count != 0 {
		t.Fatal(got)
	}
	if got := sendStep(server, "task.start", claimThree).Body.String(); !hasErrorCode(got, rpc.CodePlanNotFound) {
		t.Fatal(got)
	}
	if got := sendStep(server, "session.history", claimThree).Body.String(); !strings.Contains(got, `"events":[]`) {
		t.Fatal(got)
	}
	if got := sendStep(server, "task.block", strings.TrimSuffix(claimThree, "}")+`,"reason":"private"}`).Body.String(); !hasErrorCode(got, rpc.CodePlanNotFound) {
		t.Fatal(got)
	}
	first := read(task)
	if len(first.Rows) != 4 || first.Work.Count != 3 || first.Work.ByOutcome["rejected"] != 2 || first.Other.Count != 1 || !first.Rows[0].Retrospective || first.Rows[2].Retrospective {
		t.Fatal(first)
	}
	second := read(task)
	if len(second.Rows) != 5 || second.Work.ResponseBytes != first.Work.ResponseBytes || second.Other.Count != 2 || second.Rows[4].ID != 5 {
		t.Fatal(second)
	}
	if _, err := db.Exec("UPDATE sessions SET finished_at=last_activity_at"); err != nil {
		t.Fatal(err)
	}
	if got := sendStep(server, "task.start", strings.Replace(claimThree, ":3", ":9", 1)).Body.String(); !hasErrorCode(got, rpc.CodeScopeClosed) {
		t.Fatal(got)
	}
	unknown := read(strings.Replace(task, ":3", ":9", 1))
	if unknown.Work.Count != 0 || unknown.Other.Count != 1 || !unknown.Rows[0].AfterFinish {
		t.Fatal(unknown)
	}
	got := read(all)
	if got.Work.Count != 3 || got.Other.Count != 5 || !got.Rows[7].AfterFinish || !got.Rows[7].Retrospective {
		t.Fatal(got)
	}
	results := make(chan string, 2)
	for range 2 {
		go func() { results <- sendStep(server, "session.history", all).Body.String() }()
	}
	a, b := <-results, <-results
	if len(a) > len(b) {
		a, b = b, a
	}
	if strings.Contains(a, `"invocation_id":10`) || !strings.Contains(b, `"invocation_id":10`) || strings.Contains(b, `"invocation_id":11`) {
		t.Fatal(a, b)
	}
	for _, bad := range []string{"null", "1", `"true"`} {
		if got := sendStep(server, "session.history", strings.Replace(all, "true", bad, 1)).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Fatal(got)
		}
	}
}

func TestRejectedEnvelopeLimit(t *testing.T) {
	t.Parallel()
	server, _ := stepServer(t, time.Now)
	if got := sendStep(server, "plan.import", planThree).Body.String(); !strings.Contains(got, `"revision":1`) {
		t.Fatal(got)
	}
	const limit = 8 << 20
	request := func(id string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, signed(`{"jsonrpc":"2.0","id":"`+id+`","method":"task.unblock","params":`+claimThree+"}"))
		return rec
	}
	initial := request("x")
	if initial.Code != 200 || !hasErrorCode(initial.Body.String(), rpc.CodeNotBlocked) {
		t.Fatal(initial.Code, initial.Body.String())
	}
	var reply struct{ Error json.RawMessage }
	if err := json.Unmarshal(initial.Body.Bytes(), &reply); err != nil {
		t.Fatal(err)
	}
	id := strings.Repeat("x", limit-initial.Body.Len()+1)
	fitting := request(id)
	if fitting.Code != 200 || fitting.Body.Len() != limit || !hasErrorCode(fitting.Body.String(), rpc.CodeNotBlocked) {
		t.Fatal(fitting.Code, fitting.Body.Len())
	}
	if overflow := request(id + "x"); overflow.Code != 413 {
		t.Fatal(overflow.Code)
	}
	got := sendStep(server, "session.history", strings.TrimSuffix(claimThree, "}")+`,"commands":true}`).Body.String()
	var log struct{ Result rpc.History }
	if err := json.Unmarshal([]byte(got), &log); err != nil || log.Result.Commands == nil {
		t.Fatal(got, err)
	}
	calls := log.Result.Commands.Rows
	if len(calls) != 3 {
		t.Fatal(got)
	}
	for _, call := range calls[:2] {
		if call.Outcome != "rejected" || call.ResponseBytes == nil || *call.ResponseBytes != int64(len(reply.Error)) {
			t.Fatal(got)
		}
	}
	if calls[2].Outcome != "failed" || calls[2].ResponseBytes != nil || log.Result.Commands.Work.ResponseBytes != 2*int64(len(reply.Error)) {
		t.Fatal(got)
	}
}

func TestHistoryEventContract(t *testing.T) {
	const task = `"actor":"Ada","task_id":3,"revision":1`
	const block = task + `,"reason":"Hold"`
	const handoff = task + `,"report":` + reportJSON
	check := func(kind, fields string, valid bool) {
		t.Helper()
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var request struct{ ID string }
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Error(err)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%q,"result":{"project_id":"p","session_id":%q,"events":[{"kind":%q,"event_id":1,"invocation_id":1,"recorded_at":"2026-01-01T00:00:00Z","finish_observed":false%s}]}}`, request.ID, stepSession, kind, fields)
		}))
		defer server.Close()
		result, err := rpc.GetHistory(t.Context(), server.URL, credential, rpc.HistoryParams{SessionID: stepSession})
		if valid && (err != nil || len(result.Events) != 1) || !valid && !errors.Is(err, rpc.ErrProtocol) {
			t.Errorf("%s %q: %#v %v", kind, fields, result, err)
		}
	}
	for _, event := range []struct{ kind, fields string }{
		{"session-started", ""},
		{"plan-imported", `"revision":1`},
		{"plan-approved", `"revision":1,"actor":"owner"`},
		{"plan-rejected", `"revision":1,"actor":"owner","reason":"Revise"`},
		{"step-started", `"step_id":1`},
		{"step-started", `"step_id":1,"task_id":3`},
		{"step-started", task + `,"step_id":1`},
		{"step-finished", `"step_id":1,"outcome":"failed"`},
		{"task-started", task},
		{"task-unblocked", task},
		{"task-blocked", block},
		{"task-handoff", handoff},
	} {
		fields := event.fields
		if fields != "" {
			fields = "," + fields
		}
		check(event.kind, fields, true)
	}
	for _, kind := range []string{"task-started", "task-blocked", "task-unblocked", "task-handoff"} {
		check(kind, "", false)
	}
	for _, field := range []string{`"actor":"Ada"`, `"task_id":3`, `"revision":1`, `"reason":"Hold"`} {
		check("task-blocked", strings.Replace(","+block, ","+field, "", 1), false)
		key, _, _ := strings.Cut(field, ":")
		check("task-blocked", strings.Replace(","+block, field, key+":null", 1), false)
	}
	for _, fields := range []string{task, strings.Replace(handoff, "Ada", "Bo", 1), strings.Replace(handoff, `"revision":1`, `"revision":null`, 1), strings.Replace(handoff, `"actor":"Ada"`, `"actor":null`, 1), strings.Replace(handoff, `"task_id":3`, `"task_id":null`, 1)} {
		check("task-handoff", ","+fields, false)
	}
	check("task-unblocked", ","+block, false)
	check("task-started", ","+task+`,"step_id":1`, false)
	check("step-started", "", false)
	check("step-finished", `,"step_id":1`, false)
	check("plan-imported", "", false)
	check("plan-approved", `,"revision":1`, false)
	check("plan-rejected", `,"revision":1,"actor":"owner"`, false)
	check("session-started", `,"task_id":3`, false)
}
