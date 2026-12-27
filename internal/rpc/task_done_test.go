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

func expectDoneCall(t *testing.T, server http.Handler, method, params string, parts ...string) string {
	t.Helper()
	got := sendStep(server, method, params).Body.String()
	for _, part := range parts {
		if !strings.Contains(got, part) {
			t.Fatalf("%s: expected %q in %s", method, part, got)
		}
	}
	return got
}

func TestTaskDone(t *testing.T) {
	at := time.UnixMicro(stepEpoch)
	var notifications []string
	server, db := stepServerWithCommit(t, func() time.Time { return at }, func(id string) {
		notifications = append(notifications, id)
	})
	expectDoneCall(t, server, "plan.import", planThree, `"revision":1`)
	expectDoneCall(t, server, "plan.approve", decisionOne, `"approval":"approved"`)
	expectDoneCall(t, server, "task.start", claimThree, `"step_id":1`)
	expectDoneCall(t, server, "session.status", querySession, `"completed":0,"total":2`)
	notifications = nil
	at = at.Add(15 * time.Microsecond)
	const params = `{"session_id":"` + stepSession + `","task_id":3,"actor":"Ada","if_version":4}`
	got := expectDoneCall(t, server, "task.done", params, `"task_id":3,"revision":1,"version":6`)
	if len(notifications) != 1 || notifications[0] != stepSession {
		t.Fatal(notifications)
	}
	expectDoneCall(t, server, "task.show", claimThree, `"status":"closed"`, `"claim":null`, `"version":6`)
	expectDoneCall(t, server, "session.status", querySession, `"completed":1,"total":2`, `"approval":"approved"`, `"last_activity_at":"2026-01-01T00:00:00.000015Z"`)
	expectDoneCall(t, queryServer(db), "session.next", querySession, `"action":"start"`, `"task_id":4`)
	var history struct{ Result rpc.History }
	if err := json.Unmarshal([]byte(expectDoneCall(t, server, "session.history", claimThree, `"kind":"task-completed"`)), &history); err != nil {
		t.Fatal(err)
	}
	events := history.Result.Events
	if len(events) != 4 {
		t.Fatal(events)
	}
	step, task := events[2], events[3]
	if step.Kind != "step-finished" || step.StepID == nil || *step.StepID != 1 || step.Outcome != "succeeded" || step.Observed || task.StepID != nil || task.ID != 6 || step.InvocationID != task.InvocationID {
		t.Fatal(step, task)
	}
	for _, event := range events[2:] {
		if event.Actor != "Ada" || event.TaskID == nil || *event.TaskID != 3 || event.Revision == nil || *event.Revision != 1 || event.Time != "2026-01-01T00:00:00.000015Z" {
			t.Fatal(event)
		}
	}
	var commands struct{ Result rpc.History }
	if err := json.Unmarshal([]byte(expectDoneCall(t, server, "session.history", `{"session_id":"`+stepSession+`","commands":true}`, `"command":"task-done"`)), &commands); err != nil {
		t.Fatal(err)
	}
	for _, call := range commands.Result.Commands.Rows {
		if call.ID == task.InvocationID {
			if call.Outcome != "succeeded" || call.Actor != "Ada" || call.StepID == nil || *call.StepID != 1 || call.TaskID == nil || *call.TaskID != 3 || call.ResponseBytes == nil || *call.ResponseBytes != int64(len(got)-len(`{"jsonrpc":"2.0","id":9,"result":}`)-1) {
				t.Fatal(call)
			}
			return
		}
	}
	t.Fatal("missing completion invocation")
}

func rejectDone(t *testing.T, server http.Handler, params string, code int) string {
	t.Helper()
	got := sendStep(server, "task.done", params).Body.String()
	if !hasErrorCode(got, code) {
		t.Fatalf("expected %d in %s", code, got)
	}
	return got
}

func TestTaskDoneEligibility(t *testing.T) {
	server, db := stepServer(t, time.Now)
	seed := func(stmt string, args ...any) {
		t.Helper()
		if _, err := db.Exec(stmt, args...); err != nil {
			t.Fatal(err)
		}
	}
	rejectDone(t, server, strings.ReplaceAll(claimThree, stepSession, "c57f0636-9391-43dd-9bcb-00dae2bfba4a"), rpc.CodeSessionNotFound)
	rejectDone(t, server, claimThree, rpc.CodePlanNotFound)
	const doc = `{"session_id":"` + stepSession + `","markdown":"# Goal\n## Task 4 Four\n## Task 3 Three\n## Task 5 Five"}`
	expectDoneCall(t, server, "plan.import", doc, `"revision":1`)
	rejectDone(t, server, claimThree, rpc.CodeApprovalRequired)
	expectDoneCall(t, server, "plan.approve", decisionOne, `"approved"`)
	rejectDone(t, server, strings.Replace(claimThree, ":3", ":9", 1), rpc.CodeTaskNotFound)
	expectDoneCall(t, server, "step.start", strings.Replace(openThree, "review", "implementation", 1), `"step_id":1`)
	expectDoneCall(t, server, "task.start", strings.TrimSuffix(claimThree, "}")+`,"actor":"Ada"}`, `"step_id":2`)
	expectDoneCall(t, server, "plan.reject", rejectOne, `"rejected"`)
	rejectDone(t, server, claimThree, rpc.CodeApprovalRequired)
	seed("INSERT INTO task_dependencies VALUES (?,1,3,4)", stepSession)
	expectDoneCall(t, server, "plan.import", doc, `"revision":2`)
	rejectDone(t, server, claimThree, rpc.CodeApprovalRequired)
	expectDoneCall(t, server, "plan.approve", strings.Replace(decisionOne, `"revision":1`, `"revision":2`, 1), `"approved"`)
	expectDoneCall(t, server, "task.show", claimThree, `"unmet_prerequisites":[]`, `"claim":{"actor":"Ada","step_id":2}`)
	if got := rejectDone(t, server, strings.TrimSuffix(claimThree, "}")+`,"if_version":5}`, rpc.CodeStaleTask); !strings.Contains(got, "wip task-show 3 --session-id "+stepSession) {
		t.Fatal(got)
	}
	seed("INSERT INTO session_pauses VALUES (?,NULL)", stepSession)
	rejectDone(t, server, claimThree, rpc.CodeTaskBlocked)
	seed("DELETE FROM session_pauses")
	expectDoneCall(t, server, "task.block", strings.TrimSuffix(claimThree, "}")+`,"reason":"wait"}`, `"version":`)
	rejectDone(t, server, claimThree, rpc.CodeTaskBlocked)
	seed("INSERT INTO task_dependencies VALUES (?,2,3,4),(?,2,3,5)", stepSession, stepSession)
	rejectDone(t, server, claimThree, rpc.CodeTaskBlocked)
	expectDoneCall(t, server, "task.unblock", claimThree, `"version":`)
	rejectDone(t, server, claimThree, rpc.CodeTaskBlocked)
	const four = `{"session_id":"` + stepSession + `","task_id":4}`
	expectDoneCall(t, server, "task.done", four, `"revision":2`)
	rejectDone(t, server, four, rpc.CodeScopeClosed)
	rejectDone(t, server, claimThree, rpc.CodeTaskBlocked)
	const five = `{"session_id":"` + stepSession + `","task_id":5}`
	expectDoneCall(t, server, "task.start", five, `"step_id":3`)
	expectDoneCall(t, server, "step.finish", `{"session_id":"`+stepSession+`","step_id":3,"outcome":"failed"}`, `"failed"`)
	expectDoneCall(t, server, "task.done", five, `"revision":2`)
	expectDoneCall(t, server, "task.show", claimThree, `"claim":{"actor":"Ada","step_id":2}`)
	expectDoneCall(t, server, "task.done", strings.TrimSuffix(claimThree, "}")+`,"actor":"Ben"}`, `"revision":2`)
	expectDoneCall(t, server, "step.finish", `{"session_id":"`+stepSession+`","step_id":1,"outcome":"cancelled"}`, `"cancelled"`)
	history := expectDoneCall(t, server, "session.history", querySession, `"actor":"Ada","kind":"task-started"`, `"actor":"Ben","kind":"step-finished"`, `"actor":"Ben","kind":"task-completed"`)
	if strings.Count(history, `"actor":"agent","kind":"task-completed"`) != 2 || strings.Count(history, `"kind":"step-finished"`) != 3 {
		t.Fatal(history)
	}
	log := expectDoneCall(t, server, "session.history", strings.TrimSuffix(querySession, "}")+`,"commands":true}`, `"command":"task-done","actor_id":"Ben","origin":"server","outcome":"succeeded","task_id":3,"step_id":2`)
	if strings.Count(log, `"command":"task-done","actor_id":"agent","origin":"server","outcome":"succeeded","task_id":`) != 2 {
		t.Fatal(log)
	}
	seed("UPDATE sessions SET finished_at=last_activity_at")
	rejectDone(t, server, claimThree, rpc.CodeScopeClosed)
}

func TestTaskDoneInputs(t *testing.T) {
	server, _ := stepServer(t, time.Now)
	for _, field := range []string{`"actor":null`, `"actor":" "`, `"actor":"\u001b"`, `"task_id":3`, `"step_id":1`, `"report":{}`, `"revision":1`, `"outcome":"succeeded"`, `"if_version":null`, `"if_version":0`, `"if_version":-1`, `"if_version":1.5`, `"if_version":9223372036854775808`} {
		rejectDone(t, server, strings.TrimSuffix(claimThree, "}")+","+field+"}", rpc.CodeInvalidParams)
	}
	for _, id := range []string{"0", "-1", "null", "1.5", "9223372036854775808"} {
		rejectDone(t, server, strings.Replace(claimThree, ":3", ":"+id, 1), rpc.CodeInvalidParams)
	}
	expectDoneCall(t, server, "plan.import", planThree, `"revision":1`)
	expectDoneCall(t, server, "plan.import", planFour, `"revision":2`)
	rejectDone(t, server, claimThree, rpc.CodeTaskNotFound)
}

func TestTaskDoneClient(t *testing.T) {
	const valid = `{"session_id":"` + stepSession + `","project_id":"ader","task_id":3,"revision":1,"version":6}`
	version := int64(4)
	for _, body := range []string{valid, strings.Replace(valid, `"version":6`, `"version":4`, 1), strings.Replace(valid, `"revision":1`, `"revision":null`, 1), strings.Replace(valid, `"task_id":3`, `"task_id":4`, 1), strings.TrimSuffix(valid, "}") + `,"step_id":1}`, strings.TrimSuffix(valid, "}") + `,"version":7}`} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var request struct{ ID json.RawMessage }
			json.NewDecoder(r.Body).Decode(&request)
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":%s}`, request.ID, body)
		}))
		_, err := rpc.CompleteTask(t.Context(), server.URL, credential, rpc.TaskChange{TaskStartParams: rpc.TaskStartParams{SessionID: stepSession, TaskID: 3, IfVersion: &version}})
		server.Close()
		if body == valid && err != nil || body != valid && !errors.Is(err, rpc.ErrProtocol) {
			t.Fatal(body, err)
		}
	}
}

func TestTaskDoneEvidence(t *testing.T) {
	server, db := stepServer(t, time.Now)
	const doc = `{"session_id":"` + stepSession + `","markdown":"# Goal\n## Checks\n- go test ./...\n## Task 3 Three\n### Criterion 1\nFirst\n### Checks\n- go test ./...\n### Criterion 2\nSecond\n## Task 4 Four\n### Checks\n- go test ./...\n## Task 5 Five\n### Criterion 3\nProse only"}`
	expectDoneCall(t, server, "plan.import", doc, `"revision":1`)
	expectDoneCall(t, server, "plan.approve", decisionOne, `"approved"`)
	expectDoneCall(t, server, "task.start", claimThree, `"step_id":1`)
	const other = "d57f0636-9391-43dd-9bcb-00dae2bfba4a"
	if _, err := db.Exec(`INSERT INTO sessions SELECT ?,'ader','prompt','other','main','/missing',started_at,NULL,last_activity_at FROM sessions`, other); err != nil {
		t.Fatal(err)
	}
	expectDoneCall(t, server, "plan.import", strings.Replace(doc, stepSession, other, 1), `"revision":1`)
	pass := strings.Replace(checkInput, "failed", "passed", 1)
	criterion := func(id int) string { return strings.TrimSuffix(pass, "}") + fmt.Sprintf(`,"criterion_id":%d}`, id) }
	expectDoneCall(t, server, "task.check", strings.Replace(taskCheckPrefix, stepSession, other, 1)+criterion(1)+"}", `"passed"`)
	expectDoneCall(t, server, "task.check", strings.Replace(taskCheckPrefix, ":3", ":4", 1)+pass+"}", `"passed"`)
	expectDoneCall(t, server, "session.verify", strings.Replace(taskCheckPrefix, `"task_id":3,`, "", 1)+pass+"}", `"passed"`)
	pending := func(item, state string) {
		t.Helper()
		got := rejectDone(t, server, claimThree, rpc.CodeTaskEvidencePending)
		for _, part := range []string{"Task #3", "revision 1", item, state, "wip task-check 3", "wip task-show 3 --session-id " + stepSession} {
			if !strings.Contains(got, part) {
				t.Fatal(got)
			}
		}
	}
	pending("criterion_id 1", "missing")
	report := func(input string) {
		t.Helper()
		expectDoneCall(t, server, "task.check", taskCheckPrefix+input+"}", `"version":`)
	}
	report(criterion(1))
	pending("go test ./...", "missing")
	report(pass)
	pending("criterion_id 2", "missing")
	report(strings.Replace(criterion(2), "passed", "failed", 1))
	pending("criterion_id 2", "failed")
	report(strings.Replace(criterion(2), "passed", "invalidated", 1))
	pending("criterion_id 2", "invalidated")
	report(strings.Replace(criterion(2), "go test ./...", "Renamed", 1))
	report(strings.Replace(checkInput, "go test ./...", "Extra", 1))
	expectDoneCall(t, server, "plan.import", doc, `"revision":2`)
	expectDoneCall(t, server, "plan.approve", strings.Replace(decisionOne, `"revision":1`, `"revision":2`, 1), `"approved"`)
	if got := rejectDone(t, server, claimThree, rpc.CodeTaskEvidencePending); !strings.Contains(got, "revision 2") || !strings.Contains(got, "criterion_id 1") || !strings.Contains(got, "missing") {
		t.Fatal(got)
	}
	for _, input := range []string{criterion(1), criterion(2), pass} {
		report(strings.Replace(input, `"revision":1`, `"revision":2`, 1))
	}
	expectDoneCall(t, server, "task.done", claimThree, `"revision":2`)
	const five = `{"session_id":"` + stepSession + `","task_id":5}`
	if got := rejectDone(t, server, five, rpc.CodeTaskEvidencePending); !strings.Contains(got, "criterion_id 3") {
		t.Fatal(got)
	}
	expectDoneCall(t, server, "task.check", strings.Replace(taskCheckPrefix, ":3", ":5", 1)+strings.Replace(criterion(3), `"revision":1`, `"revision":2`, 1)+"}", `"passed"`)
	expectDoneCall(t, server, "task.done", five, `"revision":2`)
}

func TestTaskDoneCheckItems(t *testing.T) {
	server, _ := stepServer(t, time.Now)
	prefix := strings.Repeat("界", 300)
	doc := `{"session_id":"` + stepSession + `","markdown":"# Goal\n## Task 3 Three\n### Checks\n- \u00a0\n- Run **UI**\n  with tabs\n- Run  **UI** with tabs\n- ` + prefix + `A\n- ` + prefix + `B"}`
	expectDoneCall(t, server, "plan.import", doc, `"revision":1`)
	expectDoneCall(t, server, "plan.approve", decisionOne, `"approved"`)
	report := func(name, outcome string) {
		t.Helper()
		input := strings.Replace(strings.Replace(checkInput, "go test ./...", name, 1), "failed", outcome, 1)
		if outcome == "passed" {
			input = strings.ReplaceAll(input, "2026", "2025")
		}
		expectDoneCall(t, server, "task.check", taskCheckPrefix+input+"}", `"version":`)
	}
	report("run **UI** with tabs", "passed")
	report("Run UI with tabs", "passed")
	if got := rejectDone(t, server, claimThree, rpc.CodeTaskEvidencePending); !strings.Contains(got, "Run **UI** with tabs") || !strings.Contains(got, "missing") {
		t.Fatal(got)
	}
	report(`Run\t**UI** with tabs`, "passed")
	for i, name := range []string{prefix + "A", prefix + "B"} {
		got := rejectDone(t, server, claimThree, rpc.CodeTaskEvidencePending)
		if !strings.Contains(got, fmt.Sprintf("check #%d", i+4)) || !strings.Contains(got, "界") || !strings.Contains(got, "…") || strings.Contains(got, "�") || len(got) > 1024 {
			t.Fatal(got)
		}
		report(name, "passed")
	}
	report(prefix+"B", "failed")
	if got := rejectDone(t, server, claimThree, rpc.CodeTaskEvidencePending); !strings.Contains(got, "failed") {
		t.Fatal(got)
	}
	report(prefix+"B", "invalidated")
	if got := rejectDone(t, server, claimThree, rpc.CodeTaskEvidencePending); !strings.Contains(got, "invalidated") {
		t.Fatal(got)
	}
	report(prefix+"B", "passed")
	expectDoneCall(t, server, "task.done", claimThree, `"version":`)
	history := expectDoneCall(t, server, "session.history", claimThree, `"kind":"task-completed"`)
	if strings.Count(history, `"check_report":`) != 8 {
		t.Fatal(history)
	}
}
