package rpc_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

const finishClaim = `{"session_id":"` + stepSession + `","step_id":1,"outcome":"failed"}`

func TestTaskDoneRace(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name           string
		claimed        bool
		method, params string
	}{
		{"claimed", true, "task.done", claimThree},
		{"unclaimed", false, "task.done", claimThree},
		{"explicit finish", true, "step.finish", finishClaim},
		{"checkpoint", true, "checkpoint.set", checkpointB},
		{"invalidation", true, "task.check", taskCheckPrefix + strings.Replace(checkInput, "failed", "invalidated", 1) + "}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.UnixMicro(stepEpoch)
			var refreshes atomic.Int32
			server, _ := stepServerWithCommit(t, func() time.Time { return now }, func(string) { refreshes.Add(1) })
			doc := planThree
			if tc.method == "task.check" || tc.method == "checkpoint.set" {
				doc = strings.Replace(doc, "Three", `Three\n### Checks\n- go test ./...`, 1)
			}
			expectDoneCall(t, server, "plan.import", doc, `"revision":1`)
			expectDoneCall(t, server, "plan.approve", decisionOne, `"approved"`)
			if tc.claimed {
				expectDoneCall(t, server, "task.start", claimThree, `"step_id":1`)
			}
			if tc.method == "task.check" {
				expectDoneCall(t, server, "task.check", taskCheckPrefix+strings.Replace(checkInput, "failed", "passed", 1)+"}", `"passed"`)
			}
			if tc.method == "checkpoint.set" {
				expectDoneCall(t, server, "task.check", taskCheckPrefix+strings.TrimSuffix(strings.Replace(checkInput, "failed", "passed", 1), "}")+`,"source_revision":"base","source_digest":"A"}}`, `"passed"`)
			}
			refreshes.Store(0)
			now = now.Add(time.Microsecond)
			start := make(chan struct{})
			race := func(method, params string) <-chan string {
				result := make(chan string, 1)
				go func() {
					<-start
					result <- sendStep(server, method, params).Body.String()
				}()
				return result
			}
			first, second := race("task.done", claimThree), race(tc.method, tc.params)
			close(start)
			done, other := <-first, <-second
			if tc.method == "task.done" && hasErrorCode(done, rpc.CodeScopeClosed) {
				done, other = other, done
			}
			history := expectDoneCall(t, server, "session.history", claimThree)
			log := expectDoneCall(t, server, "session.history", strings.TrimSuffix(claimThree, "}")+`,"commands":true}`)
			status := expectDoneCall(t, server, "session.status", querySession, `"last_activity_at":"2026-01-01T00:00:00.000001Z"`)
			if tc.method == "checkpoint.set" {
				if !strings.Contains(other, `"verified_digest":"B"`) {
					t.Fatal(other)
				}
				if strings.Contains(done, `"version":`) {
					expectDoneCall(t, server, "task.show", claimThree, `"status":"closed"`, `"outcome":"passed"`)
					if refreshes.Load() != 2 || !strings.Contains(status, `"completed":1`) || !strings.Contains(history, "step-finished") {
						t.Fatal(done, other, history, status)
					}
					return
				}
			}
			if (tc.method == "task.check" || tc.method == "checkpoint.set") && hasErrorCode(done, rpc.CodeTaskEvidencePending) {
				if tc.method == "task.check" && !strings.Contains(other, `"outcome":"invalidated"`) {
					t.Fatal(other)
				}
				if !strings.Contains(status, `"completed":0`) || !strings.Contains(log, `"command":"task-done","actor_id":"agent","origin":"server","outcome":"rejected"`) || strings.Contains(history, "task-completed") || strings.Contains(history, "step-finished") || refreshes.Load() != 1 {
					t.Fatal(done, other, history, status, log)
				}
				expectDoneCall(t, server, "task.show", claimThree, `"claim":{"actor":"agent","step_id":1}`)
				return
			}
			if !strings.Contains(done, `"version":`) || !strings.Contains(status, `"completed":1,"total":2`) || strings.Count(history, `"kind":"task-completed"`) != 1 || strings.Count(log, `"command":"task-done","actor_id":"agent","origin":"server","outcome":"succeeded"`) != 1 {
				t.Fatal(done, other, history, status, log)
			}
			if tc.claimed && strings.Count(history, `"kind":"step-finished"`) != 1 || !tc.claimed && strings.Contains(history, "step-finished") {
				t.Fatal(history)
			}
			if tc.method == "step.finish" && strings.Contains(other, `"outcome":"failed"`) {
				if refreshes.Load() != 2 || !strings.Contains(history, `"outcome":"failed"`) || strings.Contains(log, `"command":"task-done","actor_id":"agent","origin":"server","outcome":"succeeded","task_id":3,"step_id"`) {
					t.Fatal(other, history, log)
				}
				return
			}
			code := rpc.CodeScopeClosed
			if tc.method == "step.finish" {
				code = rpc.CodeStepFinished
			}
			if !hasErrorCode(other, code) || refreshes.Load() != 1 || tc.claimed && !strings.Contains(history, `"outcome":"succeeded"`) {
				t.Fatal(other, history, refreshes.Load())
			}
			if tc.method == "task.done" && !strings.Contains(log, `"command":"task-done","actor_id":"agent","origin":"server","outcome":"rejected"`) {
				t.Fatal(log)
			}
		})
	}
}

func TestTaskDoneRollback(t *testing.T) {
	t.Parallel()
	now := time.UnixMicro(stepEpoch)
	var notifications int
	server, db := stepServerWithCommit(t, func() time.Time { return now }, func(string) { notifications++ })
	const project = "long-project-identifier-for-size-boundary-tests"
	if _, err := db.Exec("INSERT INTO projects VALUES (?); UPDATE sessions SET project_id=?", project, project); err != nil {
		t.Fatal(err)
	}
	expectDoneCall(t, server, "plan.import", planThree, `"revision":1`)
	expectDoneCall(t, server, "plan.approve", decisionOne, `"approved"`)
	expectDoneCall(t, server, "task.start", claimThree, `"step_id":1`)
	notifications = 0
	before := func() string {
		t.Helper()
		return expectDoneCall(t, server, "session.status", querySession) + expectDoneCall(t, server, "task.show", claimThree) + expectDoneCall(t, server, "session.history", claimThree)
	}
	initial := before()
	now = now.Add(time.Hour)
	if _, err := db.Exec(`CREATE TRIGGER reject_completion BEFORE INSERT ON events WHEN NEW.kind='task-completed' BEGIN SELECT RAISE(ABORT,'failure'); END`); err != nil {
		t.Fatal(err)
	}
	rejectDone(t, server, claimThree, rpc.CodeInternalError)
	if _, err := db.Exec("DROP TRIGGER reject_completion"); err != nil {
		t.Fatal(err)
	}
	const limit = 8 << 20
	const prefix = `{"jsonrpc":"2.0","id":"`
	const suffix = `","result":{"session_id":"` + stepSession + `","project_id":"` + project + `","task_id":3,"revision":1,"version":6}}` + "\n"
	request := func(params string, n int) *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, signed(prefix+strings.Repeat("x", n)+`","method":"task.done","params":`+params+"}"))
		return rec
	}
	if rec := request(claimThree, limit-len(prefix)-len(suffix)+1); rec.Code != 413 {
		t.Fatal(rec.Code)
	}
	stale := strings.TrimSuffix(claimThree, "}") + `,"if_version":1}`
	envelope := `","method":"task.done","params":` + stale + "}"
	if rec := request(stale, limit-len(prefix)-len(envelope)); rec.Code != 413 {
		t.Fatal(rec.Code)
	}
	if after := before(); after != initial || notifications != 0 {
		t.Fatal(after, notifications)
	}
	if rec := request(claimThree, limit-len(prefix)-len(suffix)); rec.Code != http.StatusOK || rec.Body.Len() != limit || !strings.HasSuffix(rec.Body.String(), suffix) {
		t.Fatal(rec.Code, rec.Body.Len())
	}
	if notifications != 1 {
		t.Fatal(notifications)
	}
	if got := sendStep(server, "step.finish", finishClaim).Body.String(); !hasErrorCode(got, rpc.CodeStepFinished) {
		t.Fatal(got)
	}
	expectDoneCall(t, server, "session.history", claimThree, `"outcome":"succeeded"`, `"kind":"task-completed"`)
	log := expectDoneCall(t, server, "session.history", strings.TrimSuffix(claimThree, "}")+`,"commands":true}`, `"task-done":4`, `"failed":3`)
	if strings.Count(log, `"command":"task-done","actor_id":"agent","origin":"server","outcome":"failed"`) != 3 || strings.Count(log, `"response_bytes":null`) != 2 {
		t.Fatal(log)
	}
}

func TestTaskDonePendingEnvelopeLimit(t *testing.T) {
	t.Parallel()
	server, _ := stepServer(t, time.Now)
	doc := strings.Replace(planThree, "Three", `Three\n### Checks\n- Build & test`, 1)
	expectDoneCall(t, server, "plan.import", doc, `"revision":1`)
	expectDoneCall(t, server, "plan.approve", decisionOne, `"approved"`)
	expectDoneCall(t, server, "task.start", claimThree, `"step_id":1`)
	workflow := func() string {
		t.Helper()
		return expectDoneCall(t, server, "task.show", claimThree, `"status":"active"`) +
			expectDoneCall(t, server, "session.status", querySession, `"completed":0`) +
			expectDoneCall(t, server, "session.history", claimThree, `"kind":"step-started"`)
	}
	before := workflow()
	request := func(id string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, signed(`{"jsonrpc":"2.0","id":"`+id+`","method":"task.done","params":`+claimThree+"}"))
		return rec
	}
	initial := request("x")
	if initial.Code != http.StatusOK || !hasErrorCode(initial.Body.String(), rpc.CodeTaskEvidencePending) {
		t.Fatal(initial.Code, initial.Body.String())
	}
	var reply struct{ Error json.RawMessage }
	if err := json.Unmarshal(initial.Body.Bytes(), &reply); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(reply.Error), "Build & test") || !strings.Contains(string(reply.Error), "<report>") {
		t.Fatal(string(reply.Error))
	}
	const limit = 8 << 20
	id := strings.Repeat("x", limit-initial.Body.Len()+1)
	fitting := request(id)
	if fitting.Code != http.StatusOK || fitting.Body.Len() != limit || !hasErrorCode(fitting.Body.String(), rpc.CodeTaskEvidencePending) {
		t.Fatal(fitting.Code, fitting.Body.Len())
	}
	if overflow := request(id + "x"); overflow.Code != http.StatusRequestEntityTooLarge {
		t.Fatal(overflow.Code)
	}
	if after := workflow(); before != after {
		t.Fatal(after)
	}
	var log struct{ Result rpc.History }
	got := expectDoneCall(t, server, "session.history", strings.TrimSuffix(claimThree, "}")+`,"commands":true}`, `"task-done":3`)
	if err := json.Unmarshal([]byte(got), &log); err != nil || log.Result.Commands == nil {
		t.Fatal(got, err)
	}
	var calls []rpc.CommandCall
	for _, call := range log.Result.Commands.Rows {
		if call.Command == "task-done" {
			calls = append(calls, call)
		}
	}
	if len(calls) != 3 {
		t.Fatal(got)
	}
	for _, call := range calls[:2] {
		if call.Outcome != "rejected" || call.ResponseBytes == nil || *call.ResponseBytes != int64(len(reply.Error)) {
			t.Fatal(got)
		}
	}
	if calls[2].Outcome != "failed" || calls[2].ResponseBytes != nil {
		t.Fatal(got)
	}
}
