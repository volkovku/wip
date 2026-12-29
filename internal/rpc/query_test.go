package rpc_test

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

const querySession = `{"session_id":"` + stepSession + `"}`

func queryServer(db *sql.DB) http.Handler {
	return rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{TrackQuery: store.TrackQuery(db, time.Now), Context: store.SessionContext(db), Next: store.SessionNext(db), TaskList: store.TaskList(db), TaskShow: store.TaskShow(db), Status: store.SessionStatus(db)})
}

func TestQueryTracking(t *testing.T) {
	_, db := stepServer(t, time.Now)
	handler := queryServer(db)
	check := func(params string, code int) {
		t.Helper()
		reply := sendStep(handler, "session.next", params)
		var body struct{ Result, Error json.RawMessage }
		if err := json.Unmarshal(reply.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		outcome, data := "succeeded", body.Result
		if code != 0 {
			if !hasErrorCode(reply.Body.String(), code) {
				t.Fatal(reply.Body.String())
			}
			outcome, data = "rejected", body.Error
			if code == rpc.CodeInternalError {
				outcome = "failed"
			}
		} else if len(data) == 0 {
			t.Fatal(reply.Body.String())
		}
		var size int
		var logged sql.NullString
		err := db.QueryRow(`SELECT response_bytes,error_code FROM command_invocations WHERE session_id=? AND command='session-next' AND origin='server' AND finished_at>=started_at AND duration_ms>=0 AND after_finish=0 AND outcome=? ORDER BY invocation_id DESC LIMIT 1`, stepSession, outcome).Scan(&size, &logged)
		if err != nil || size != len(data) || logged.Valid != (code != 0) {
			t.Fatal(size, logged, err)
		}
	}
	check(querySession, 0)
	check(querySession, 0)
	check(openThree, rpc.CodeInvalidParams)
	for _, params := range []string{`{}`, `{"session_id":"bad"}`, `{"session_id":"` + stepSession + `","session_id":"` + stepSession + `"}`, `{"session_id":"51a935b3-1f24-4832-92e4-712ce2504918"}`} {
		if got := sendStep(handler, "session.next", params).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) && !hasErrorCode(got, rpc.CodeSessionNotFound) {
			t.Fatal(got)
		}
	}
	req := signed(`{"jsonrpc":"2.0","id":9,"method":"session.next","params":` + querySession + `}`)
	req.Header.Del("Authorization")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatal(rec.Code)
	}
	if _, err := db.Exec("DROP TABLE plans"); err != nil {
		t.Fatal(err)
	}
	check(querySession, rpc.CodeInternalError)
	var count int
	if err := db.QueryRow("SELECT count(*) FROM command_invocations").Scan(&count); err != nil || count != 4 {
		t.Fatal(count, err)
	}
	if _, err := db.Exec("CREATE TRIGGER reject_log BEFORE UPDATE ON command_invocations BEGIN SELECT RAISE(ABORT,'log failure'); END"); err != nil {
		t.Fatal(err)
	}
	if got := sendStep(handler, "session.next", openThree).Body.String(); !hasErrorCode(got, rpc.CodeInternalError) {
		t.Fatal(got)
	}
}

func TestQueryRecords(t *testing.T) {
	writes, db := stepServer(t, time.Now)
	reads := queryServer(db)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests.Add(1) }))
	defer server.Close()
	doc := strings.Replace(planThree, "Three", "Three "+server.URL+" λ", 1)
	if got := sendStep(writes, "plan.import", doc).Body.String(); !strings.Contains(got, `"revision":1`) {
		t.Fatal(got)
	}
	if got := sendStep(writes, "plan.approve", decisionOne).Body.String(); !strings.Contains(got, `"approval":"approved"`) {
		t.Fatal(got)
	}
	var activity int64
	if err := db.QueryRow("SELECT last_activity_at FROM sessions").Scan(&activity); err != nil {
		t.Fatal(err)
	}
	var logged int
	for _, method := range []string{"session.status", "session.next", "task.list", "task.show"} {
		params := querySession
		var task int64
		if method == "task.show" {
			params = claimThree
			task = 3
		}
		for _, query := range []string{params, strings.TrimSuffix(params, "}") + `,"extra":"private"}`, strings.TrimSuffix(params, "}") + `,"extra":1,"extra":2}`} {
			var want string
			for range 2 {
				got := sendStep(reads, method, query).Body.String()
				if want != "" && want != got {
					t.Fatal(got)
				}
				want = got
				var payload struct{ Result, Error json.RawMessage }
				if err := json.Unmarshal([]byte(got), &payload); err != nil {
					t.Fatal(err)
				}
				data, outcome, code := payload.Result, "succeeded", ""
				if query != params {
					if !hasErrorCode(got, rpc.CodeInvalidParams) {
						t.Fatal(got)
					}
					data, outcome, code = payload.Error, "rejected", strconv.Itoa(rpc.CodeInvalidParams)
				}
				logged++
				var count int
				err := db.QueryRow(`SELECT count(*) FROM command_invocations WHERE invocation_id=? AND session_id=? AND command=? AND origin='server' AND actor_id IS NULL AND step_id IS NULL AND retrospective=0 AND after_finish=0 AND coalesce(task_id,0)=? AND outcome=? AND coalesce(error_code,'')=? AND response_bytes=? AND started_at<=finished_at AND duration_ms>=0`, logged+2, stepSession, strings.Replace(method, ".", "-", 1), task, outcome, code, len(data)).Scan(&count)
				if err != nil || count != 1 {
					t.Fatal(got, count, err)
				}
			}
		}
	}
	var events, steps int
	var final int64
	if err := db.QueryRow("SELECT count(*),(SELECT count(*) FROM steps),(SELECT last_activity_at FROM sessions) FROM events").Scan(&events, &steps, &final); err != nil || events != 2 || steps != 0 || activity != final || requests.Load() != 0 {
		t.Fatal(events, steps, final, err, requests.Load())
	}
	if _, err := db.Exec("UPDATE sessions SET finished_at=last_activity_at"); err != nil {
		t.Fatal(err)
	}
	if got := sendStep(reads, "session.status", querySession).Body.String(); !strings.Contains(got, `"stage":"finished"`) {
		t.Fatal(got)
	}
	var flag int
	if err := db.QueryRow("SELECT after_finish FROM command_invocations ORDER BY invocation_id DESC LIMIT 1").Scan(&flag); err != nil || flag != 1 {
		t.Fatal(flag, err)
	}
}

func TestWorkflowStages(t *testing.T) {
	writes, db := stepServer(t, time.Now)
	reads := queryServer(db)
	check := func(stage string, completed, total, blocked int) {
		t.Helper()
		var status struct{ Result rpc.SessionStatus }
		var next struct{ Result rpc.SessionNext }
		if err := json.Unmarshal(sendStep(reads, "session.status", querySession).Body.Bytes(), &status); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(sendStep(reads, "session.next", querySession).Body.Bytes(), &next); err != nil {
			t.Fatal(err)
		}
		w := status.Result.Workflow
		if w.Stage != stage || w.Stage != next.Result.Action || w.Completed != completed || w.Completed != next.Result.Completed || w.Total != total || w.Total != next.Result.Total || w.Blocked != blocked || w.LatestReports == nil || w.Reason == "" || status.Result.Goal != "goal" {
			t.Fatal(w, next)
		}
		if stage == "session-resume" && status.Result.State != "paused" || stage == "finished" && status.Result.State != "finished" {
			t.Fatal(status)
		}
	}
	seed := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	check("import", 0, 0, 0)
	sendStep(writes, "plan.import", planThree)
	check("approve", 0, 2, 0)
	sendStep(writes, "plan.reject", rejectOne)
	check("correct", 0, 2, 0)
	sendStep(writes, "plan.approve", decisionOne)
	check("start", 0, 2, 0)
	seed("INSERT INTO task_blocks VALUES (?,3,'Manual')", stepSession)
	seed("INSERT INTO task_dependencies VALUES (?,1,3,4)", stepSession)
	check("start", 0, 2, 1)
	seed("INSERT INTO session_pauses VALUES (?,?)", stepSession, "Wait")
	check("session-resume", 0, 2, 1)
	seed("DELETE FROM session_pauses")
	seed("INSERT INTO task_blocks VALUES (?,4,'Manual')", stepSession)
	check("blocked", 0, 2, 2)
	seed("UPDATE tasks SET state='closed'")
	check("review", 2, 2, 0)
	sendStep(writes, "plan.import", strings.Replace(planThree, "## Task", `## Checks\n- go test ./...\n## Task`, 1))
	sendStep(writes, "plan.approve", strings.Replace(decisionOne, ":1", ":2", 1))
	check("blocked", 0, 2, 2)
	seed("UPDATE tasks SET state='closed'")
	check("verify", 2, 2, 0)
	seed("UPDATE sessions SET finished_at=last_activity_at")
	check("finished", 2, 2, 0)
}

func TestSessionContextTracking(t *testing.T) {
	_, db := stepServer(t, time.Now)
	handler := queryServer(db)
	for _, params := range []string{"{}", `{"session_id":"bad"}`, `{"session_id":"` + stepSession + `","task_id":0}`, `{"session_id":"` + stepSession + `","extra":1}`} {
		if got := sendStep(handler, "session.context", params).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Fatal(got)
		}
	}
	first := sendStep(handler, "session.context", querySession).Body.String()
	if second := sendStep(handler, "session.context", querySession).Body.String(); first != second || !strings.Contains(first, `"action":"import"`) {
		t.Fatal(first, second)
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM command_invocations WHERE command='session-context' AND outcome='succeeded'").Scan(&count); err != nil || count != 2 {
		t.Fatal(count, err)
	}
}

func TestSessionContextDecoding(t *testing.T) {
	_, db := stepServer(t, time.Now)
	reply := sendStep(queryServer(db), "session.context", querySession)
	var body struct{ Result json.RawMessage }
	if err := json.Unmarshal(reply.Body.Bytes(), &body); err != nil || len(body.Result) == 0 {
		t.Fatal(reply.Body.String())
	}
	for _, raw := range []string{
		strings.Replace(string(body.Result), stepSession, "51a935b3-1f24-4832-92e4-712ce2504918", 1),
		strings.Replace(string(body.Result), `"pending":0`, `"pending":1`, 1),
		strings.Replace(string(body.Result), `"task":null`, `"unexpected":null`, 1),
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var request struct{ ID json.RawMessage }
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Error(err)
			}
			w.Write([]byte(`{"jsonrpc":"2.0","id":` + string(request.ID) + `,"result":` + raw + `}`))
		}))
		_, err := rpc.GetSessionContext(t.Context(), server.URL, credential, stepSession, nil)
		server.Close()
		if err != rpc.ErrProtocol {
			t.Fatal(raw, err)
		}
	}
}
