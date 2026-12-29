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

const checkInput = `{"reporter":"Ada","revision":1,"name":"go test ./...","outcome":"failed","started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:00:08Z","evidence":["old","new"]}`
const taskCheckPrefix = `{"session_id":"` + stepSession + `","task_id":3,"report":`

func TestCheckAttempts(t *testing.T) {
	server, db := stepServer(t, func() time.Time { return time.UnixMicro(stepEpoch) })
	call := func(method, params string, parts ...string) string {
		t.Helper()
		got := sendStep(server, method, params).Body.String()
		for _, part := range parts {
			if !strings.Contains(got, part) {
				t.Fatal(got)
			}
		}
		return got
	}
	reject := func(params string, code int) {
		t.Helper()
		if got := call("task.check", params); !hasErrorCode(got, code) {
			t.Fatal(got)
		}
	}
	write := func(report string) string { return taskCheckPrefix + report + "}" }
	invalid := strings.Replace(checkInput, "failed", "invalidated", 1)
	call("plan.import", planThree, `"revision":1`)
	reject(write(invalid), rpc.CodeInvalidParams)
	call("plan.approve", decisionOne, `"approval":"approved"`)
	call("task.start", claimThree, `"step_id":1`)
	call("task.block", strings.TrimSuffix(claimThree, "}")+`,"reason":"wait"}`, `"version":5`)
	if _, err := db.Exec("INSERT INTO session_pauses VALUES (?,NULL)", stepSession); err != nil {
		t.Fatal(err)
	}
	call("task.check", write(checkInput), `"version":6`, `"step_id":2`)
	retry := strings.ReplaceAll(strings.Replace(strings.Replace(checkInput, "go test ./...", ` go  test\t./... `, 1), "failed", "passed", 1), "2026", "2025")
	call("task.check", write(retry), `"version":7`, `"step_id":3`)
	reject(taskCheckPrefix+retry+`,"if_version":6}`, rpc.CodeStaleTask)
	call("task.check", write(invalid), `"version":8`)
	reject(write(invalid), rpc.CodeInvalidParams)
	show := call("task.show", claimThree, `"claim":{"actor":"agent","step_id":1}`, `"status":"blocked"`, `"outcome":"invalidated"`, `"version":8`)
	if strings.Contains(show, "passed") || strings.Contains(show, "failed") {
		t.Fatal(show)
	}
	history := call("session.history", claimThree, `"event_id":6`, `"event_id":7`, `"event_id":8`)
	if strings.Count(history, `"check_report":`) != 3 || strings.Count(history, "2026-01-01T00:00:00Z") != 6 || strings.Index(history, "2025-12-27") <= strings.Index(history, "2026-12-27") {
		t.Fatal(history)
	}
	call("task.check", write(retry), `"step_id":4`)
	call("task.show", strings.Replace(claimThree, ":3", ":4", 1), `"version":2`)
	call("task.check", strings.Replace(write(checkInput), ":3", ":4", 1), `"step_id":5`)
	call("task.show", claimThree, `"outcome":"passed"`, `"version":9`)
	call("step.finish", `{"session_id":"`+stepSession+`","step_id":1,"outcome":"succeeded"}`, `"outcome":"succeeded"`)
	call("plan.import", strings.Replace(planThree, `\n## Task 4 Four`, "", 1), `"revision":2`)
	call("task.show", claimThree, `"outcome":"passed"`, `"revision":1`)
	call("plan.approve", strings.Replace(decisionOne, ":1", ":2", 1), `"approval":"approved"`)
	reject(write(checkInput), rpc.CodeStaleRevision)
	reject(strings.Replace(write(checkInput), `"revision":1`, `"revision":3`, 1), rpc.CodeStaleRevision)
	if got := call("task.show", claimThree); strings.Contains(got, "latest_reports") {
		t.Fatal(got)
	}
	call("session.history", strings.Replace(claimThree, ":3", ":4", 1), `"outcome":"failed"`)
	const other = "d57f0636-9391-43dd-9bcb-00dae2bfba4a"
	if _, err := db.Exec(`INSERT INTO sessions SELECT ?,'ader','prompt','other','main','/missing',started_at,NULL,last_activity_at FROM sessions`, other); err != nil {
		t.Fatal(err)
	}
	call("plan.import", strings.Replace(planThree, stepSession, other, 1), `"revision":1`)
	call("task.check", strings.Replace(write(checkInput), stepSession, other, 1), `"outcome":"failed"`)
	if got := call("task.show", claimThree); strings.Contains(got, "latest_reports") {
		t.Fatal(got)
	}
	call("task.show", strings.Replace(claimThree, stepSession, other, 1), `"outcome":"failed"`)
}

func TestCheckRaceAndRollback(t *testing.T) {
	now := time.UnixMicro(stepEpoch)
	server, db := stepServer(t, func() time.Time { return now })
	sendStep(server, "plan.import", planThree)
	params := taskCheckPrefix + checkInput + `,"if_version":1}`
	results := make(chan string, 2)
	for range 2 {
		go func() { results <- sendStep(server, "task.check", params).Body.String() }()
	}
	first, second := <-results, <-results
	if hasErrorCode(first, rpc.CodeStaleTask) {
		first, second = second, first
	}
	if !strings.Contains(first, `"version":2`) || !hasErrorCode(second, rpc.CodeStaleTask) {
		t.Fatal(first, second)
	}
	before := sendStep(server, "session.status", querySession).Body.String()
	now = now.Add(time.Hour)
	if _, err := db.Exec(`CREATE TRIGGER reject_event BEFORE INSERT ON events BEGIN SELECT RAISE(ABORT,'failure'); END`); err != nil {
		t.Fatal(err)
	}
	if got := sendStep(server, "task.check", taskCheckPrefix+checkInput+"}").Body.String(); !hasErrorCode(got, rpc.CodeInternalError) {
		t.Fatal(got)
	}
	if got := sendStep(server, "session.status", querySession).Body.String(); got != before {
		t.Fatal(got)
	}
	if got := sendStep(server, "session.history", claimThree).Body.String(); strings.Count(got, "check_report") != 1 {
		t.Fatal(got)
	}
	if got := sendStep(server, "session.history", strings.TrimSuffix(claimThree, "}")+`,"commands":true}`).Body.String(); !strings.Contains(got, `"task-check":3`) || !strings.Contains(got, `"rejected":1`) || !strings.Contains(got, `"failed":1`) {
		t.Fatal(got)
	}
}

func TestCheckValidation(t *testing.T) {
	server, _ := stepServer(t, time.Now)
	sendStep(server, "plan.import", planThree)
	for _, bad := range []string{`{}`, `null`, `[]`, strings.TrimSuffix(checkInput, "}") + `,"unknown":"text"}`, strings.Replace(checkInput, `"reporter":"Ada"`, `"reporter":" "`, 1), strings.Replace(checkInput, `"reporter":"Ada"`, `"reporter":"Ada","reporter":"Bo"`, 1), strings.Replace(checkInput, `"revision":1`, `"revision":1.0`, 1), strings.Replace(checkInput, `"revision":1`, `"revision":0`, 1), strings.Replace(checkInput, `"revision":1,`, "", 1), strings.Replace(checkInput, `"evidence":["old","new"]`, `"evidence":[null]`, 1), strings.Replace(checkInput, `"evidence":["old","new"]`, `"evidence":null`, 1), strings.Replace(checkInput, `"evidence":["old","new"]`, `"notes":null`, 1), strings.Replace(checkInput, "old", `\u202e`, 1), strings.Replace(checkInput, "old", `\ud800`, 1), strings.Replace(checkInput, "failed", "cancelled", 1), strings.Replace(checkInput, "09:00:08Z", "09:00:08.1234567Z", 1), strings.Replace(checkInput, "09:00:08Z", "09:00:08+25:00", 1), strings.Replace(checkInput, "09:00:08Z", "09:00:08", 1), strings.Replace(checkInput, "09:00:08Z", "08:00:08Z", 1)} {
		if got := sendStep(server, "task.check", taskCheckPrefix+bad+"}").Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Fatal(bad, got)
		}
	}
	for _, suffix := range []string{`,"actor":"other"}`, `,"if_version":null}`} {
		if got := sendStep(server, "task.check", taskCheckPrefix+checkInput+suffix).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Fatal(got)
		}
	}
	if got := sendStep(server, "task.check", taskCheckPrefix+strings.Replace(checkInput, "old", "\xff", 1)+"}").Body.String(); !hasErrorCode(got, rpc.CodeParseError) {
		t.Fatal(got)
	}
}

func TestCheckClientReplies(t *testing.T) {
	const valid = `{"session_id":"` + stepSession + `","project_id":"ader","revision":1,"event_id":2,"task_id":3,"version":2,"step_id":1,"name":"go test ./...","outcome":"failed","reporter":"Ada","finished_at":"2026-12-27T09:00:08Z"}`
	var report rpc.CheckReport
	if err := json.Unmarshal([]byte(checkInput), &report); err != nil {
		t.Fatal(err)
	}
	task := int64(3)
	for _, body := range []string{valid, strings.Replace(valid, "Ada", "Bo", 1), strings.Replace(valid, `"step_id":1`, `"step_id":null`, 1), strings.Replace(valid, `"version":2`, `"version":1`, 1), strings.Replace(valid, `"event_id":2`, `"event_id":0`, 1), strings.Replace(valid, `"task_id":3`, `"task_id":4`, 1), strings.Replace(valid, "failed", "passed", 1), strings.Replace(valid, `"revision":1`, `"revision":2`, 1), strings.TrimSuffix(valid, "}") + `,"notes":"private"}`} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var request struct{ ID json.RawMessage }
			json.NewDecoder(r.Body).Decode(&request)
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":%s}`, request.ID, body)
		}))
		_, err := rpc.CheckTask(t.Context(), server.URL, credential, rpc.CheckParams{SessionID: stepSession, TaskID: &task, Report: report})
		server.Close()
		if body == valid && err != nil || body != valid && !errors.Is(err, rpc.ErrProtocol) {
			t.Fatal(body, err)
		}
	}
}
func TestCheckLimits(t *testing.T) {
	t.Parallel()
	server, db := stepServer(t, time.Now)
	const project = "long-project-identifier-for-size-boundary-tests"
	if _, err := db.Exec("INSERT INTO projects VALUES (?); UPDATE sessions SET project_id=?", project, project); err != nil {
		t.Fatal(err)
	}
	sendStep(server, "plan.import", planThree)
	const limit = 8 << 20
	const prefix = `{"jsonrpc":"2.0","id":"`
	const suffix = `","result":{"session_id":"` + stepSession + `","project_id":"` + project + `","revision":1,"event_id":2,"task_id":3,"version":2,"step_id":1,"name":"go test ./...","outcome":"failed","reporter":"Ada","finished_at":"2026-12-27T09:00:08Z"}}` + "\n"
	for _, extra := range []int{1, 0} {
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, signed(prefix+strings.Repeat("x", limit-len(prefix)-len(suffix)+extra)+`","method":"task.check","params":`+taskCheckPrefix+strings.TrimSuffix(checkInput, `,"evidence":["old","new"]}`)+"}}}"))
		if extra == 1 && rec.Code != 413 || extra == 0 && (rec.Code != 200 || rec.Body.Len() != limit || !strings.HasSuffix(rec.Body.String(), suffix)) {
			t.Fatal(extra, rec.Code, rec.Body.Len())
		}
	}
	huge := strings.Replace(checkInput, "go test ./...", strings.Repeat("<", 1400000), 1)
	if got := sendStep(server, "task.check", taskCheckPrefix+huge+"}").Body.String(); !hasErrorCode(got, rpc.CodeTaskTooLarge) {
		t.Fatal(len(got))
	}
	for range 2 {
		report := strings.Replace(checkInput, "old", strings.Repeat("<", 710000), 1)
		if got := sendStep(server, "task.check", taskCheckPrefix+report+"}").Body.String(); !strings.Contains(got, `"event_id":`) {
			t.Fatal(len(got))
		}
	}
	if got := sendStep(server, "session.history", claimThree); got.Code != 413 || strings.Contains(got.Body.String(), "events") {
		t.Fatal(got.Code, got.Body.Len())
	}
}

func TestCriterionReports(t *testing.T) {
	server, _ := stepServer(t, time.Now)
	const doc = `{"session_id":"` + stepSession + `","markdown":"# Goal\n## Task 3 Three\n### Criterion 1\nFirst\n### Criterion 2\nSecond\n## Task 4 Four\n### Criterion 3\nOther"}`
	expectDoneCall(t, server, "plan.import", doc, `"revision":1`)
	criterion := func(id string) string { return strings.TrimSuffix(checkInput, "}") + `,"criterion_id":` + id + "}" }
	reject := func(method, params string) {
		t.Helper()
		if got := sendStep(server, method, params).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Fatal(got)
		}
	}
	for _, id := range []string{"0", "-1", "null", "1.5", "9223372036854775808", `"1"`, "3", "9", `1,"criterion_id":2`} {
		reject("task.check", taskCheckPrefix+criterion(id)+"}")
	}
	reject("session.verify", strings.Replace(taskCheckPrefix, `"task_id":3,`, "", 1)+criterion("1")+"}")
	expectDoneCall(t, server, "task.check", taskCheckPrefix+checkInput+"}", `"outcome":"failed"`)
	expectDoneCall(t, server, "task.check", taskCheckPrefix+criterion("1")+"}", `"criterion_id":1`)
	expectDoneCall(t, server, "task.check", taskCheckPrefix+criterion("2")+"}", `"criterion_id":2`)
	invalid := strings.Replace(criterion("1"), "failed", "invalidated", 1)
	expectDoneCall(t, server, "task.check", taskCheckPrefix+invalid+"}", `"outcome":"invalidated"`)
	reject("task.check", taskCheckPrefix+invalid+"}")
	show := expectDoneCall(t, server, "task.show", claimThree, `"criterion_id":1,"name":"go test ./...","outcome":"invalidated"`, `"criterion_id":2,"name":"go test ./...","outcome":"failed"`)
	if strings.Count(show, `"outcome":"failed"`) != 2 {
		t.Fatal(show)
	}
	retry := strings.Replace(strings.Replace(criterion("1"), "failed", "passed", 1), "go test ./...", "New name", 1)
	expectDoneCall(t, server, "task.check", taskCheckPrefix+retry+"}", `"criterion_id":1`)
	show = expectDoneCall(t, server, "task.show", claimThree, `"criterion_id":1,"name":"New name","outcome":"passed"`)
	if strings.Count(show, `"criterion_id":1`) != 1 || strings.Count(show, `"outcome":"failed"`) != 2 {
		t.Fatal(show)
	}
	history := expectDoneCall(t, server, "session.history", claimThree, `"outcome":"invalidated"`)
	if strings.Count(history, `"criterion_id":1`) != 3 || strings.Count(history, `"check_report":`) != 5 {
		t.Fatal(history)
	}
}

func TestCriterionReportReplies(t *testing.T) {
	server, _ := stepServer(t, time.Now)
	doc := strings.Replace(planThree, "Three", `Three\n### Criterion 1\nFirst`, 1)
	expectDoneCall(t, server, "plan.import", doc, `"revision":1`)
	expectDoneCall(t, server, "task.check", taskCheckPrefix+checkInput+"}", `"outcome":"failed"`)
	var reply struct{ Result json.RawMessage }
	if err := json.Unmarshal(sendStep(server, "task.show", claimThree).Body.Bytes(), &reply); err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"1", "2", "0", "null"} {
		body := strings.Replace(string(reply.Result), `"name":"go test ./..."`, `"criterion_id":`+value+`,"name":"go test ./..."`, 1)
		remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var request struct{ ID json.RawMessage }
			json.NewDecoder(r.Body).Decode(&request)
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":%s}`, request.ID, body)
		}))
		_, err := rpc.GetTaskShow(t.Context(), remote.URL, credential, stepSession, 3)
		remote.Close()
		if value == "1" && err != nil || value != "1" && !errors.Is(err, rpc.ErrProtocol) {
			t.Fatal(value, err)
		}
	}
}
