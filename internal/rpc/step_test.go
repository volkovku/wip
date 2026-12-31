package rpc_test

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

const stepSession = "51a935b3-1f24-4832-92e4-712ce2504917"
const stepEpoch = 1767225600000000

func stepServer(t *testing.T, now func() time.Time) (http.Handler, *sql.DB) {
	return stepServerWithCommit(t, now, nil)
}

func stepServerWithCommit(t *testing.T, now func() time.Time, committed func(string)) (http.Handler, *sql.DB) {
	t.Helper()
	return stepServerIn(t, now, committed, t.TempDir())
}

func stepServerIn(t *testing.T, now func() time.Time, committed func(string), dataHome string) (http.Handler, *sql.DB) {
	t.Helper()
	db, err := store.OpenIn(t.Context(), dataHome)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`INSERT INTO projects VALUES ('ader');
 INSERT INTO sessions VALUES (?,'ader','prompt','goal','main','/missing',1767225600000000,NULL,1767225600000000);
 INSERT INTO tasks VALUES (?,3,'open')`, stepSession, stepSession); err != nil {
		t.Fatal(err)
	}
	methods := rpc.SessionMethods{EditPlan: store.EditPlan(db, now), Committed: committed, CompleteTask: store.CompleteTask(db, now), Now: now, TrackQuery: store.TrackQuery(db, now), TaskShow: store.TaskShow(db), History: store.History(db), StartTask: store.StartTask(db, now), BlockTask: store.BlockTask(db, now), HandoffTask: store.HandoffTask(db, now), RecordCheck: store.RecordCheck(db, now), UnblockTask: store.UnblockTask(db, now), ApprovePlan: store.ApprovePlan(db, now), RejectPlan: store.RejectPlan(db, now), ImportPlan: store.ImportPlan(db, now), ReadPlan: store.ReadPlan(db), PlanScope: store.PlanScope(db), StartStep: store.StartStep(db, now), FinishStep: store.FinishStep(db, now), Status: store.SessionStatus(db)}
	methods.SetCheckpoint = store.SetCheckpoint(db, now)
	methods.AddUsage = store.AddUsage(db, now)
	return rpc.Handler(endpoint, credential, func() {}, methods), db
}

func sendStep(handler http.Handler, method, params string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, stepRequest(method, params))
	return rec
}

func stepRequest(method, params string) *http.Request {
	return signed(`{"jsonrpc":"2.0","id":9,"method":"` + method + `","params":` + params + `}`)
}

func TestStepClock(t *testing.T) {
	at := time.UnixMicro(stepEpoch)
	handler, db := stepServer(t, func() time.Time { return at })
	const start = `{"session_id":"` + stepSession + `","name":"implementation","task_id":3}`
	const result = `{"jsonrpc":"2.0","id":9,"result":{"session_id":"` + stepSession + `","project_id":"ader","step_id":`
	check := func(method, params, want string) {
		t.Helper()
		if got := sendStep(handler, method, params).Body.String(); got != result+want+"}}\n" {
			t.Fatalf("%s: %q", method, got)
		}
	}
	check("step.start", start, `1,"task_id":3,"started_at":"2026-01-01T00:00:00Z"`)
	const failed = `{"session_id":"` + stepSession + `","step_id":1,"outcome":"failed"}`
	at = time.UnixMicro(stepEpoch - 1)
	if got := sendStep(handler, "step.finish", failed).Body.String(); !hasErrorCode(got, rpc.CodeInternalError) {
		t.Fatalf("earlier finish: %s", got)
	}
	at = time.UnixMicro(stepEpoch)
	check("step.finish", failed, `1,"task_id":3,"finished_at":"2026-01-01T00:00:00Z","outcome":"failed","finish_observed":false`)
	check("step.start", start, `2,"task_id":3,"started_at":"2026-01-01T00:00:00Z"`)
	check("step.finish", `{"session_id":"`+stepSession+`","step_id":2,"outcome":"succeeded"}`, `2,"task_id":3,"finished_at":"2026-01-01T00:00:00Z","outcome":"succeeded","finish_observed":false`)
	check("step.start", `{"session_id":"`+stepSession+`","name":"review"}`, `3,"task_id":null,"started_at":"2026-01-01T00:00:00Z"`)
	at = time.UnixMicro(stepEpoch + 3)
	check("step.finish", `{"session_id":"`+stepSession+`","step_id":3,"outcome":"interrupted"}`, `3,"task_id":null,"finished_at":"2026-01-01T00:00:00.000003Z","outcome":"interrupted","finish_observed":true`)
	var history string
	err := db.QueryRow(`SELECT group_concat(kind||':'||step_id||':'||recorded_at) FROM (SELECT * FROM events ORDER BY event_id)`).Scan(&history)
	if err != nil || history != "step-started:1:1767225600000000,step-finished:1:1767225600000000,step-started:2:1767225600000000,step-finished:2:1767225600000000,step-started:3:1767225600000000,step-finished:3:1767225600000003" {
		t.Fatalf("history %s: %v", history, err)
	}
	var rows int
	err = db.QueryRow(`SELECT count(*) FROM steps WHERE name='implementation' AND task_id=3 AND started_at=1767225600000000 AND finished_at=started_at AND ((step_id=1 AND outcome='failed') OR (step_id=2 AND outcome='succeeded'))`).Scan(&rows)
	if err != nil || rows != 2 {
		t.Fatalf("attempts %d: %v", rows, err)
	}
}

func TestStepInvalidParams(t *testing.T) {
	handler, db := stepServer(t, func() time.Time { return time.UnixMicro(stepEpoch) })
	const session = `"session_id":"` + stepSession + `"`
	const start = `"name":"x"`
	const finish = `"step_id":1,"outcome":"failed"`
	for method, valid := range map[string]string{"step.start": start, "task.start": `"task_id":3`, "step.finish": finish} {
		for _, params := range []string{`null`, `[]`, `{}`, `{` + valid + `}`, `{` + session + `}`, `{"session_id":null,` + valid + `}`, `{"session_id":"invalid",` + valid + `}`, `{` + session + `,` + session + `,` + valid + `}`, `{` + session + `,` + valid + `,` + valid + `}`, `{` + session + `,` + valid + `,"time":1}`} {
			if got := sendStep(handler, method, params).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
				t.Errorf("%s %q: %s", method, params, got)
			}
		}
	}
	for _, name := range []string{`null`, `1`, `""`, `" \t "`, `"\u2003"`, `"\u0000x"`, `"\ud800"`} {
		if got := sendStep(handler, "step.start", `{`+session+`,"name":`+name+`}`).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Errorf("name %s: %s", name, got)
		}
	}
	for _, id := range []string{`null`, `"3"`, `false`, `0`, `-1`, `1.0`, `1e3`, `9223372036854775808`} {
		for method, params := range map[string]string{"step.start": start + `,"task_id":` + id, "step.finish": `"outcome":"failed","step_id":` + id} {
			if got := sendStep(handler, method, `{`+session+`,`+params+`}`).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
				t.Errorf("%s ID %s: %s", method, id, got)
			}
		}
	}
	for _, outcome := range []string{`null`, `false`, `"success"`, `"canceled"`, `"FAILED"`, `"failed "`} {
		if got := sendStep(handler, "step.finish", `{`+session+`,"step_id":1,"outcome":`+outcome+`}`).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Errorf("outcome %s: %s", outcome, got)
		}
	}
	if got := sendStep(handler, "step.start", `{`+session+`,"name":"`+"\xff"+`"}`).Body.String(); !hasErrorCode(got, rpc.CodeParseError) {
		t.Errorf("UTF-8 %s", got)
	}
	var rows int
	if err := db.QueryRow("SELECT (SELECT count(*) FROM steps)+(SELECT count(*) FROM events)+(SELECT count(*) FROM command_invocations WHERE outcome!='rejected')").Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("rows %d: %v", rows, err)
	}
	if err := db.QueryRow("SELECT count(*) FROM command_invocations WHERE command='task-start' AND outcome='rejected'").Scan(&rows); err != nil || rows != 3 {
		t.Fatal(rows, err)
	}
	for _, tc := range []struct {
		method, params string
		code           int
	}{
		{"step.start", start + `,"task_id":9223372036854775807`, rpc.CodeTaskNotFound},
		{"step.finish", `"step_id":9223372036854775807,"outcome":"failed"`, rpc.CodeStepNotFound},
	} {
		if got := sendStep(handler, tc.method, `{`+session+`,`+tc.params+`}`).Body.String(); !hasErrorCode(got, tc.code) {
			t.Errorf("%s max ID: %s", tc.method, got)
		}
	}
}

func TestStepRejections(t *testing.T) {
	handler, db := stepServer(t, func() time.Time { return time.UnixMicro(stepEpoch + 3) })
	const other = "c57f0636-9391-43dd-9bcb-00dae2bfba4a"
	const unknown = "a34aaf27-6877-4e16-ad37-ba859949e135"
	if _, err := db.Exec(`INSERT INTO sessions VALUES (?,'ader','prompt','other','main','/missing',1767225600000000,NULL,1767225600000000);
 INSERT INTO steps(session_id,name,started_at) VALUES (?2,'open',1767225600000000)`, other, stepSession); err != nil {
		t.Fatal(err)
	}
	const finish = `{"session_id":"` + stepSession + `","step_id":1,"outcome":"succeeded"}`
	reject := func(method, params string, code int) {
		t.Helper()
		got := sendStep(handler, method, params).Body.String()
		if !hasErrorCode(got, code) || strings.Contains(got, "ader") {
			t.Fatalf("%s: %s", method, got)
		}
	}
	reject("step.finish", strings.Replace(finish, stepSession, unknown, 1), rpc.CodeSessionNotFound)
	reject("step.finish", strings.Replace(finish, stepSession, other, 1), rpc.CodeStepNotFound)
	reject("step.finish", strings.Replace(finish, `"step_id":1`, `"step_id":2`, 1), rpc.CodeStepNotFound)
	if got := sendStep(handler, "step.finish", finish).Body.String(); !strings.Contains(got, `"outcome":"succeeded"`) {
		t.Fatal(got)
	}
	reject("step.finish", strings.Replace(finish, "succeeded", "interrupted", 1), rpc.CodeStepFinished)
	if _, err := db.Exec("UPDATE sessions SET finished_at=last_activity_at WHERE session_id=?", stepSession); err != nil {
		t.Fatal(err)
	}
	reject("step.start", `{"session_id":"`+stepSession+`","name":"late"}`, rpc.CodeScopeClosed)
	reject("step.finish", finish, rpc.CodeScopeClosed)
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM steps WHERE step_id=1 AND outcome='succeeded' AND finish_observed=0 AND finished_at=1767225600000003
 AND (SELECT count(*) FROM steps)=1 AND (SELECT count(*) FROM events)=1 AND (SELECT count(*) FROM command_invocations)=6`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("rows %d: %v", n, err)
	}
}

func TestStepRollback(t *testing.T) {
	now := time.UnixMicro(stepEpoch + 3)
	handler, db := stepServer(t, func() time.Time { return now })
	const start = `{"session_id":"` + stepSession + `","name":"review"}`
	const finish = `{"session_id":"` + stepSession + `","step_id":1,"outcome":"cancelled"}`
	for i, method := range []string{"step.start", "step.finish"} {
		if _, err := db.Exec(`CREATE TRIGGER fail_step BEFORE INSERT ON events BEGIN SELECT RAISE(ABORT,'step failure'); END`); err != nil {
			t.Fatal(err)
		}
		params := []string{start, finish}[i]
		if got := sendStep(handler, method, params).Body.String(); !hasErrorCode(got, rpc.CodeInternalError) || strings.Contains(got, "step failure") {
			t.Fatalf("rollback: %s", got)
		}
		var steps, events, invocations, closed int
		var activity int64
		if err := db.QueryRow(`SELECT (SELECT count(*) FROM steps),(SELECT count(*) FROM events),(SELECT count(*) FROM command_invocations),
 (SELECT count(*) FROM steps WHERE finished_at IS NOT NULL OR outcome IS NOT NULL OR finish_observed!=0),last_activity_at FROM sessions`).Scan(&steps, &events, &invocations, &closed, &activity); err != nil || steps != i || events != i || invocations != 2*i+1 || closed != 0 || activity != []int64{stepEpoch, stepEpoch + 3}[i] {
			t.Fatalf("rollback %d %d %d %d %d: %v", steps, events, invocations, closed, activity, err)
		}
		if _, err := db.Exec("DROP TRIGGER fail_step"); err != nil {
			t.Fatal(err)
		}
		if got := sendStep(handler, method, params).Body.String(); !strings.Contains(got, `"step_id":1`) {
			t.Fatalf("retry %s", got)
		}
		now = now.Add(time.Microsecond)
	}
}

func TestStepFinishRace(t *testing.T) {
	handler, db := stepServer(t, func() time.Time { return time.Now() })
	if got := sendStep(handler, "step.start", `{"session_id":"`+stepSession+`","name":"review"}`).Body.String(); !strings.Contains(got, `"step_id":1`) {
		t.Fatal(got)
	}
	start := make(chan struct{})
	replies := make(chan string, 2)
	for _, outcome := range []string{"failed", "interrupted"} {
		go func() {
			<-start
			replies <- sendStep(handler, "step.finish", `{"session_id":"`+stepSession+`","step_id":1,"outcome":"`+outcome+`"}`).Body.String()
		}()
	}
	close(start)
	first, second := <-replies, <-replies
	if hasErrorCode(first, rpc.CodeStepFinished) {
		first, second = second, first
	}
	if !strings.Contains(first, `"result":`) || !hasErrorCode(second, rpc.CodeStepFinished) {
		t.Fatalf("replies %q %q", first, second)
	}
	var outcome string
	var finish int64
	err := db.QueryRow(`SELECT p.outcome,p.finished_at FROM steps p JOIN sessions s USING(session_id)
 JOIN events e USING(session_id,step_id) JOIN command_invocations i USING(session_id,step_id,invocation_id)
 WHERE e.kind='step-finished' AND p.finished_at=e.recorded_at AND p.finished_at=s.last_activity_at AND i.command='step-finish'
 AND (SELECT count(*) FROM events)=2 AND (SELECT count(*) FROM command_invocations)=3`).Scan(&outcome, &finish)
	if err != nil || !strings.Contains(first, `"outcome":"`+outcome+`"`) || !strings.Contains(first, time.UnixMicro(finish).UTC().Format(time.RFC3339Nano)) {
		t.Fatalf("stored %s %d: %v", outcome, finish, err)
	}
}

func TestStepReplyLimits(t *testing.T) {
	t.Parallel()
	handler, db := stepServer(t, func() time.Time { return time.UnixMicro(stepEpoch + 3) })
	const limit = 8 << 20
	const result = `","result":{"session_id":"` + stepSession + `","project_id":"ader","step_id":1,"task_id":null,`
	for i, tc := range []struct{ method, params, end string }{
		{"step.start", `{"session_id":"` + stepSession + `","name":"review"}`, `"started_at":"2026-01-01T00:00:00.000003Z"`},
		{"step.finish", `{"session_id":"` + stepSession + `","step_id":1,"outcome":"interrupted"}`, `"finished_at":"2026-01-01T00:00:00.000003Z","outcome":"interrupted","finish_observed":true`},
	} {
		const prefix = `{"jsonrpc":"2.0","id":"`
		suffix := result + tc.end + "}}\n"
		send := func(extra int) *httptest.ResponseRecorder {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, signed(prefix+strings.Repeat("i", limit-len(prefix)-len(suffix)+extra)+`","method":"`+tc.method+`","params":`+tc.params+`}`))
			return rec
		}
		if rec := send(1); rec.Code != 413 {
			t.Fatalf("%s overflow %d", tc.method, rec.Code)
		}
		var steps, invocations, events, finished int
		var activity int64
		if err := db.QueryRow(`SELECT (SELECT count(*) FROM steps),(SELECT count(*) FROM command_invocations),(SELECT count(*) FROM events),
 (SELECT count(*) FROM steps WHERE finished_at IS NOT NULL),last_activity_at FROM sessions`).Scan(&steps, &invocations, &events, &finished, &activity); err != nil || steps != i || events != i || invocations != 2*i+1 || finished != 0 || activity != []int64{stepEpoch, stepEpoch + 3}[i] {
			t.Fatalf("overflow rows: %d %d %d %d %d %v", steps, invocations, events, finished, activity, err)
		}
		if rec := send(0); rec.Code != 200 || rec.Body.Len() != limit || !strings.HasSuffix(rec.Body.String(), suffix) {
			t.Fatalf("%s fitting %d bytes %d", tc.method, rec.Code, rec.Body.Len())
		}
	}
}

func TestStepClientReplies(t *testing.T) {
	const base = `{"session_id":"` + stepSession + `","project_id":"ader","step_id":1,"task_id":null,`
	oversize := strings.Repeat(" ", 8<<20)
	const start = base + `"started_at":"2026-01-01T00:00:00Z"}`
	const finish = base + `"finished_at":"2026-01-01T00:00:00Z","outcome":"failed","finish_observed":false}`
	for method, valid := range map[string]string{"step.start": start, "task.start": strings.Replace(start, "task_id\":null", "task_id\":3", 1), "step.finish": finish} {
		task := `"task_id":null`
		if method == "task.start" {
			task = `"task_id":3`
		}
		replies := []string{valid, "", strings.Replace(valid, stepSession, "c57f0636-9391-43dd-9bcb-00dae2bfba4a", 1), strings.Replace(valid, "ader", " ", 1), strings.Replace(valid, "ader", "\\ud800", 1), strings.Replace(valid, `"step_id":1`, `"step_id":0`, 1), strings.Replace(valid, `"step_id":1`, `"step_id":1.5`, 1), strings.Replace(valid, task+",", "", 1), strings.Replace(valid, task, `"task_id":0`, 1), strings.Replace(valid, "00Z", "00+00:00", 1), strings.Replace(valid, task, task+","+task, 1), strings.TrimSuffix(valid, "}") + `,"extra":false}`, valid + oversize}
		if method == "step.finish" {
			replies = append(replies, strings.Replace(valid, `"step_id":1`, `"step_id":2`, 1), strings.Replace(valid, "failed", "succeeded", 1), strings.Replace(valid, "false", "true", 1), strings.Replace(valid, "false", "null", 1))
		} else if method == "task.start" {
			replies = append(replies, strings.Replace(valid, `"task_id":3`, `"task_id":4`, 1), strings.Replace(valid, `"task_id":3`, `"task_id":null`, 1))
		} else {
			replies = append(replies, strings.Replace(valid, `"task_id":null`, `"task_id":3`, 1))
		}
		for i, result := range replies {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				var req struct {
					ID     json.RawMessage
					Method string
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Method != method || r.Header.Get("Authorization") == "" {
					t.Errorf("request %v", err)
				}
				if result == "" {
					conn, _, err := w.(http.Hijacker).Hijack()
					if err != nil {
						t.Error(err)
						return
					}
					conn.Close()
					return
				}
				w.Header().Set("Content-Type", "application/json")
				io.WriteString(w, `{"jsonrpc":"2.0","id":`+string(req.ID)+`,"result":`+result+`}`)
			}))
			var err error
			if method == "task.start" {
				_, err = rpc.StartTask(t.Context(), server.URL+"/rpc", credential, rpc.TaskStartParams{SessionID: stepSession, TaskID: 3})
			} else if method == "step.start" {
				_, err = rpc.StartStep(t.Context(), server.URL+"/rpc", credential, rpc.StepStartParams{SessionID: stepSession, Name: "review"})
			} else {
				_, err = rpc.FinishStep(t.Context(), server.URL+"/rpc", credential, rpc.StepFinishParams{SessionID: stepSession, StepID: 1, Outcome: "failed"})
			}
			server.Close()
			if calls.Load() != 1 || (i == 0 && err != nil) || (i == 1 && (err == nil || errors.Is(err, rpc.ErrProtocol))) || (i > 1 && !errors.Is(err, rpc.ErrProtocol)) {
				t.Errorf("%s reply %d: calls %d, error %v", method, i, calls.Load(), err)
			}
		}
	}
}

func TestStepActivityMonotonic(t *testing.T) {
	now := time.UnixMicro(stepEpoch + 3)
	handler, db := stepServer(t, func() time.Time { return now })
	const start = `{"session_id":"` + stepSession + `","name":"review"}`
	if got := sendStep(handler, "step.start", start).Body.String(); !strings.Contains(got, `"step_id":1`) {
		t.Fatal(got)
	}
	now = time.UnixMicro(stepEpoch + 1)
	if got := sendStep(handler, "step.start", start).Body.String(); !strings.Contains(got, `"step_id":2`) {
		t.Fatal(got)
	}
	if got := sendStep(handler, "step.finish", `{"session_id":"`+stepSession+`","step_id":2,"outcome":"failed"}`).Body.String(); !strings.Contains(got, `"outcome":"failed"`) {
		t.Fatal(got)
	}
	var activity int64
	if err := db.QueryRow("SELECT last_activity_at FROM sessions").Scan(&activity); err != nil || activity != stepEpoch+3 {
		t.Fatalf("activity %d: %v", activity, err)
	}
}

func TestIndependentRPCFixtures(t *testing.T) {
	for _, goal := range []string{"First goal", "Second goal"} {
		t.Run(goal, func(t *testing.T) {
			t.Parallel()
			handler, _ := stepServer(t, time.Now)
			doc := strings.Replace(planThree, "Goal", goal, 1)
			if got := sendStep(handler, "plan.import", doc).Body.String(); !strings.Contains(got, `"revision":1`) {
				t.Fatal(got)
			}
			if got := sendStep(handler, "plan.show", querySession).Body.String(); !strings.Contains(got, goal) {
				t.Fatal(got)
			}
		})
	}
}
