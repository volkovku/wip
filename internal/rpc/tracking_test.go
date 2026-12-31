package rpc_test

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

func trackedCalls(t *testing.T, server http.Handler, selector string) rpc.CommandLog {
	t.Helper()
	got := sendStep(server, "session.history", strings.TrimSuffix(selector, "}")+`,"commands":true}`).Body.String()
	var reply struct{ Result rpc.History }
	if err := json.Unmarshal([]byte(got), &reply); err != nil || reply.Result.Commands == nil {
		t.Fatal(got, err)
	}
	return *reply.Result.Commands
}

func TestPlanStepTracking(t *testing.T) {
	server, _ := stepServer(t, func() time.Time { return time.UnixMicro(stepEpoch) })
	type attempt struct{ method, params, outcome string }
	attempts := []attempt{
		{"plan.import", planThree, "succeeded"},
		{"plan.approve", decisionOne, "succeeded"},
		{"session.history", querySession, "succeeded"},
		{"plan.preview", querySession, "succeeded"},
		{"plan.preview", querySession, "succeeded"},
		{"plan.export", querySession, "succeeded"},
		{"plan.reject", querySession, "rejected"},
		{"step.start", claimThree, "rejected"},
		{"step.start", `{"session_id":"` + stepSession + `","task_id":3,"name":"review"}`, "succeeded"},
		{"step.finish", `{"session_id":"` + stepSession + `","step_id":1,"outcome":"failed"}`, "succeeded"},
		{"step.finish", `{"session_id":"` + stepSession + `","step_id":1,"outcome":"failed"}`, "rejected"},
		{"session.history", querySession, "succeeded"},
	}
	var sizes []int
	var preview string
	for _, call := range attempts {
		got := sendStep(server, call.method, call.params).Body.String()
		var reply struct{ Result, Error json.RawMessage }
		if err := json.Unmarshal([]byte(got), &reply); err != nil || (reply.Error != nil) != (call.outcome == "rejected") {
			t.Fatal(got, err)
		}
		sizes = append(sizes, len(reply.Result)+len(reply.Error))
		if call.method == "plan.preview" {
			if preview != "" && preview != got {
				t.Fatal("preview changed", got)
			}
			preview = got
		}
		if call.method == "session.history" && strings.Count(got, `"event_id":`) != 2 && len(sizes) == 3 {
			t.Fatal(got)
		}
		if len(sizes) == len(attempts) && strings.Count(got, `"event_id":`) != 4 {
			t.Fatal(got)
		}
	}
	log := trackedCalls(t, server, querySession)
	if len(log.Rows) != len(attempts) {
		t.Fatalf("got %d calls, want %d", len(log.Rows), len(attempts))
	}
	for i, row := range log.Rows {
		if row.ID != int64(i+1) || row.Command != strings.Replace(attempts[i].method, ".", "-", 1) || row.Outcome != attempts[i].outcome || row.ResponseBytes == nil || *row.ResponseBytes != int64(sizes[i]) {
			t.Fatal(i, row)
		}
	}
	if log.Rows[1].Actor != "owner" || log.Rows[7].TaskID == nil || *log.Rows[7].TaskID != 3 || log.Rows[9].TaskID == nil || *log.Rows[9].TaskID != 3 || log.Rows[10].StepID == nil || *log.Rows[10].StepID != 1 {
		t.Fatal(log.Rows)
	}
}

func TestDeliveryCommandHistory(t *testing.T) {
	server, _ := stepServer(t, func() time.Time { return time.UnixMicro(stepEpoch) })
	const start = `{"session_id":"` + stepSession + `","name":"Apply changes","delivery_task":3`
	sendStep(server, "step.start", start+`}`)
	sendStep(server, "step.start", start+`,"task_id":1}`)
	rows := trackedCalls(t, server, querySession).Rows
	if len(rows) != 2 || rows[0].TaskID == nil || *rows[0].TaskID != 3 || rows[1].TaskID != nil {
		t.Fatal(rows)
	}
}

func TestFiveTaskCalls(t *testing.T) {
	now := time.UnixMicro(stepEpoch)
	server, _ := stepServer(t, func() time.Time { now = now.Add(2 * time.Millisecond); return now })
	const doc = `{"session_id":"` + stepSession + `","markdown":"# Goal\n## Task 3 Three\n### Criterion 1\nFirst"}`
	expectDoneCall(t, server, "plan.import", doc, `"revision":1`)
	expectDoneCall(t, server, "plan.approve", decisionOne, `"approval":"approved"`)
	expectDoneCall(t, server, "task.start", claimThree, `"step_id":1`)
	first := expectDoneCall(t, server, "task.show", claimThree, `"status":"active"`)
	second := expectDoneCall(t, server, "task.show", claimThree, `"status":"active"`)
	if first != second {
		t.Fatal(first, second)
	}
	rejected := rejectDone(t, server, claimThree, rpc.CodeTaskEvidencePending)
	report := strings.TrimSuffix(strings.Replace(checkInput, "failed", "passed", 1), "}") + `,"criterion_id":1,"notes":"private report"}`
	check := expectDoneCall(t, server, "task.check", taskCheckPrefix+report+"}", `"passed"`)
	done := expectDoneCall(t, server, "task.done", claimThree, `"version":7`)
	log := trackedCalls(t, server, claimThree)
	if log.Work.Count != 6 || len(log.Rows) != 6 || log.Work.ByOutcome["succeeded"] != 5 || log.Work.ByOutcome["rejected"] != 1 {
		t.Fatal(log)
	}
	for i, body := range []string{first, second, rejected, check, done} {
		var envelope struct{ Result, Error json.RawMessage }
		if err := json.Unmarshal([]byte(body), &envelope); err != nil {
			t.Fatal(err)
		}
		row := log.Rows[i+1]
		if row.ID != int64(i+4) || row.ResponseBytes == nil || *row.ResponseBytes != int64(len(envelope.Result)+len(envelope.Error)) || row.DurationMS == nil || *row.DurationMS != []int64{2, 2, 4, 4, 4}[i] {
			t.Fatal(i, row, body)
		}
	}
	history := expectDoneCall(t, server, "session.history", claimThree, `"task-completed"`)
	if strings.Count(history, `"task-completed"`) != 1 || !strings.Contains(history, `"invocation_id":8`) {
		t.Fatal(history)
	}
	raw, _ := json.Marshal(log)
	if strings.Contains(string(raw), "private report") || strings.Contains(string(raw), "go test") {
		t.Fatal(string(raw))
	}
}

func TestConcurrentSessionTracking(t *testing.T) {
	_, db := stepServer(t, time.Now)
	server := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{
		Start: store.StartSession(db), TrackQuery: store.TrackQuery(db, time.Now), History: store.History(db),
		ImportPlan: store.ImportPlan(db, time.Now), StartStep: store.StartStep(db, time.Now), FinishStep: store.FinishStep(db, time.Now),
	})
	const params = `{"project_id":"ader","issue":{"kind":"prompt","value":"private prompt"},"branch":"main","working_tree":"/missing/private"}`
	var sessions []string
	for range 2 {
		var reply struct{ Result rpc.StartResult }
		got := sendStep(server, "session.start", params).Body.String()
		if err := json.Unmarshal([]byte(got), &reply); err != nil || reply.Result.SessionID == "" {
			t.Fatal(got, err)
		}
		sessions = append(sessions, reply.Result.SessionID)
	}
	results := make(chan rpc.StepStartResult, 2)
	for _, session := range sessions {
		go func() {
			sendStep(server, "plan.import", strings.Replace(planThree, stepSession, session, 1))
			got := sendStep(server, "step.start", `{"session_id":"`+session+`","name":"private credential","task_id":3}`).Body.String()
			var reply struct{ Result rpc.StepStartResult }
			if err := json.Unmarshal([]byte(got), &reply); err != nil {
				t.Error(got, err)
			}
			results <- reply.Result
		}()
	}
	first, second := <-results, <-results
	if first.StepID == 0 || second.StepID == 0 || first.SessionID == second.SessionID {
		t.Fatal(first, second)
	}
	for _, session := range sessions {
		selector := strings.Replace(querySession, stepSession, session, 1)
		wrong := first.StepID
		if session == first.SessionID {
			wrong = second.StepID
		}
		if got := sendStep(server, "step.finish", strings.TrimSuffix(selector, "}")+`,"step_id":`+strconv.FormatInt(wrong, 10)+`,"outcome":"failed"}`).Body.String(); !hasErrorCode(got, rpc.CodeStepNotFound) {
			t.Fatal(got)
		}
		log := trackedCalls(t, server, selector)
		if len(log.Rows) != 4 || log.Rows[0].Command != "session-start" || log.Rows[2].TaskID == nil || *log.Rows[2].TaskID != 3 || log.Rows[3].StepID != nil || log.Rows[3].TaskID != nil {
			t.Fatal(log)
		}
		data, _ := json.Marshal(log)
		if strings.Contains(string(data), "private") {
			t.Fatal(string(data))
		}
	}
}

func TestClientReportValidation(t *testing.T) {
	_, db := stepServer(t, time.Now)
	server := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{History: store.History(db), TrackQuery: store.TrackQuery(db, time.Now), ReportRejection: store.ReportRejection(db)})
	good := `{"session_id":"` + stepSession + `","command":"task-check","task_id":3,"started_at":"2026-01-01T00:00:00Z","duration_ms":7,"error_code":` + strconv.Itoa(rpc.CodeInvalidParams) + "}"
	for _, bad := range []string{strings.Replace(good, "task-check", "server-stop", 1), strings.Replace(good, "task-check", "private value", 1), strings.Replace(good, "task-check", "plan-import", 1), strings.Replace(good, ":7", ":-7", 1), strings.TrimSuffix(good, "}") + `,"message":"private"}`} {
		if got := sendStep(server, "invocation.report", bad).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Fatal(got)
		}
	}
	if got := sendStep(server, "invocation.report", good).Body.String(); !strings.Contains(got, `"result":true`) {
		t.Fatal(got)
	}
	log := trackedCalls(t, server, querySession)
	if len(log.Rows) != 1 || log.Work.ClientMS != 7 || log.Work.ServerMS != 0 || log.Rows[0].Finished != "2026-01-01T00:00:00.007Z" {
		t.Fatal(log)
	}
}

func TestSessionCommandTracking(t *testing.T) {
	now := func() time.Time { return time.UnixMicro(stepEpoch) }
	_, db := stepServer(t, now)
	server := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{History: store.History(db), TrackQuery: store.TrackQuery(db, now)})
	methods := []string{"task.add", "task.edit", "task.delete", "task.move", "dependency.add", "dependency.remove", "dependency.list", "requirement.add", "requirement.edit", "requirement.delete", "requirement.list", "criterion.add", "criterion.edit", "criterion.delete", "criterion.list", "criterion.map", "example.add", "example.edit", "example.delete", "example.list", "session.pause", "session.resume", "session.finish", "session.review", "comment.add", "decision.add", "plan.import", "plan.preview", "plan.export", "plan.approve", "plan.reject", "step.start", "step.finish", "task.check", "task.start", "task.done", "task.reopen", "task.block", "task.unblock", "task.handoff", "task.list", "task.show", "session.next", "session.stats", "session.status", "session.verify", "session.history", "usage.add", "usage.list", "usage.summary"}
	for _, method := range methods {
		if got := sendStep(server, method, strings.TrimSuffix(querySession, "}")+`,"private":"credential"}`).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Fatal(method, got)
		}
	}
	for _, method := range []string{"server.state", "session.start", "session.list", "project.list", "invocation.report", "not.registered"} {
		sendStep(server, method, querySession)
	}
	log := trackedCalls(t, server, querySession)
	if len(log.Rows) != len(methods) || log.Work.ByOutcome["rejected"] != len(methods)-1 || log.Other.ByCommand["session-stats"] != 1 {
		t.Fatal(log)
	}
	for i, row := range log.Rows {
		if row.Command != strings.Replace(methods[i], ".", "-", 1) || row.ErrorCode != strconv.Itoa(rpc.CodeInvalidParams) {
			t.Fatal(row)
		}
	}
}
