package rpc_test

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func TestDecisionLimits(t *testing.T) {
	t.Parallel()
	handler, db := stepServer(t, func() time.Time { return time.UnixMicro(stepEpoch + 9) })
	project := strings.Repeat("&", 400000)
	if _, err := db.Exec("INSERT INTO projects VALUES (?)", project); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE sessions SET project_id=?", project); err != nil {
		t.Fatal(err)
	}
	if got := sendStep(handler, "plan.import", planThree).Body.String(); !strings.Contains(got, `"revision":1`) {
		t.Fatal(len(got))
	}
	const limit = 8 << 20
	const prefix = `{"jsonrpc":"2.0","id":"`
	request := func(method, params string, idLen int) *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, signed(prefix+strings.Repeat("x", idLen)+`","method":"`+method+`","params":`+params+`}`))
		return rec
	}
	reason := func(n int) string {
		return strings.TrimSuffix(decisionOne, "}") + `,"reason":"` + strings.Repeat("&", n) + `"}`
	}
	if rec := request("plan.reject", reason(10000), 36); rec.Code != 200 {
		t.Fatal(rec.Code)
	}
	initial := request("plan.preview", decisionOne, 36).Body.Len()
	if initial < 2400000 || initial > limit {
		t.Fatal(initial)
	}
	// Each ampersand in escaped HTML occupies ten JSON bytes as \u0026amp;.
	fitting := 10000 + (limit-initial)/10
	if rec := request("plan.reject", reason(fitting), 36); rec.Code != 200 {
		t.Fatal(rec.Code)
	}
	if rec := request("plan.preview", decisionOne, 36); rec.Code != 200 || rec.Body.Len() > limit || rec.Body.Len() < limit-9 {
		t.Fatal(rec.Code, rec.Body.Len())
	}
	if got := sendStep(handler, "plan.reject", reason(fitting+1)).Body.String(); !hasErrorCode(got, rpc.CodePlanTooLarge) {
		t.Fatal(len(got))
	}
	if rec := request("plan.approve", decisionOne, limit-1000); rec.Code != 413 {
		t.Fatal(rec.Code)
	}
	if rec := request("plan.preview", decisionOne, 36); rec.Code != 200 || rec.Body.Len() < limit-9 {
		t.Fatal(rec.Code, rec.Body.Len())
	}
	if rec := request("plan.approve", decisionOne, 36); rec.Code != 200 {
		t.Fatal(rec.Code)
	}
	if rec := request("task.start", claimThree, limit-1000); rec.Code != 413 {
		t.Fatal(rec.Code)
	}
	var count int
	if err := db.QueryRow("SELECT (SELECT count(*) FROM events)+(SELECT count(*) FROM command_invocations WHERE outcome!='failed')+(SELECT count(*) FROM steps)").Scan(&count); err != nil || count != 12 {
		t.Fatal(count, err)
	}
	if err := db.QueryRow("SELECT count(*) FROM command_invocations WHERE command='task-start' AND outcome='failed' AND response_bytes IS NULL").Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
	if got := sendStep(handler, "task.start", claimThree).Body.String(); !strings.Contains(got, `"step_id":1`) {
		t.Fatal(len(got))
	}
}

func TestDecisionRollback(t *testing.T) {
	now := time.UnixMicro(stepEpoch + 5)
	handler, db := stepServer(t, func() time.Time { return now })
	check := func(method, params, want string) {
		t.Helper()
		if got := sendStep(handler, method, params).Body.String(); !strings.Contains(got, want) {
			t.Fatal(got)
		}
	}
	state := func(events, invocations, steps, finished int, activity int64) {
		t.Helper()
		var e, i, s, f int
		var at int64
		err := db.QueryRow(`SELECT (SELECT count(*) FROM events),(SELECT count(*) FROM command_invocations WHERE outcome!='failed'),(SELECT count(*) FROM steps),
 (SELECT count(*) FROM steps WHERE finished_at IS NOT NULL),last_activity_at FROM sessions`).Scan(&e, &i, &s, &f, &at)
		if err != nil || e != events || i != invocations || s != steps || f != finished || at != activity {
			t.Fatal(e, i, s, f, at, err)
		}
	}
	check("plan.import", planThree, `"revision":1`)
	const finish = `{"session_id":"` + stepSession + `","step_id":1,"outcome":"failed"}`
	for _, tc := range []struct {
		kind, method, params, want string
		events, invocations, steps int
	}{
		{"plan-approved", "plan.approve", decisionOne, `"approval":"approved"`, 1, 1, 0},
		{"step-started", "task.start", claimThree, `"step_id":1`, 2, 2, 0},
		{"step-finished", "step.finish", finish, `"outcome":"failed"`, 4, 3, 1},
	} {
		now = now.Add(time.Microsecond)
		if _, err := db.Exec("CREATE TRIGGER stop_event BEFORE INSERT ON events WHEN NEW.kind='" + tc.kind + "' BEGIN SELECT RAISE(ABORT,'failed'); END"); err != nil {
			t.Fatal(err)
		}
		if got := sendStep(handler, tc.method, tc.params).Body.String(); !hasErrorCode(got, rpc.CodeInternalError) {
			t.Fatal(got)
		}
		state(tc.events, tc.invocations, tc.steps, 0, now.UnixMicro()-1)
		if _, err := db.Exec("DROP TRIGGER stop_event"); err != nil {
			t.Fatal(err)
		}
		check(tc.method, tc.params, tc.want)
	}
	state(5, 4, 1, 1, stepEpoch+8)
	var failed int
	if err := db.QueryRow("SELECT count(*) FROM command_invocations WHERE command='task-start' AND outcome='failed'").Scan(&failed); err != nil || failed != 1 {
		t.Fatal(failed, err)
	}
	now = time.UnixMicro(stepEpoch + 1)
	check("plan.reject", rejectOne, `"approval":"rejected"`)
	check("plan.approve", decisionOne, `"approval":"approved"`)
	check("task.start", claimThree, `"step_id":2`)
	state(9, 7, 2, 1, stepEpoch+8)
}

func TestDecisionRaces(t *testing.T) {
	for _, tc := range []struct {
		first, params, second, other, success string
		failure                               int
	}{
		{"plan.approve", decisionOne, "plan.import", planThree, `"approval":"approved"`, rpc.CodeStaleRevision},
		{"task.start", claimThree, "plan.reject", rejectOne, `"step_id":1`, rpc.CodeApprovalRequired},
		{"task.start", claimThree, "plan.import", planThree, `"step_id":1`, rpc.CodeApprovalRequired},
	} {
		t.Run(tc.first+"-"+tc.second, func(t *testing.T) {
			handler, db := stepServer(t, time.Now)
			if got := sendStep(handler, "plan.import", planThree).Body.String(); !strings.Contains(got, `"revision":1`) {
				t.Fatal(got)
			}
			if tc.first == "task.start" {
				if got := sendStep(handler, "plan.approve", decisionOne).Body.String(); !strings.Contains(got, `"approval":"approved"`) {
					t.Fatal(got)
				}
			}
			start := make(chan struct{})
			first, second := make(chan string, 1), make(chan string, 1)
			go func() { <-start; first <- sendStep(handler, tc.first, tc.params).Body.String() }()
			go func() { <-start; second <- sendStep(handler, tc.second, tc.other).Body.String() }()
			close(start)
			a, b := <-first, <-second
			success := strings.Contains(a, tc.success)
			if !strings.Contains(b, `"result":`) || !success && !hasErrorCode(a, tc.failure) {
				t.Fatal(a, b)
			}
			var last string
			if err := db.QueryRow("SELECT kind FROM events ORDER BY event_id DESC LIMIT 1").Scan(&last); err != nil || tc.second == "plan.import" && last != "plan-imported" && !(tc.first == "task.start" && last == "step-started") || tc.second == "plan.reject" && last != "plan-rejected" {
				t.Fatal(last, err)
			}
			if tc.first == "task.start" && tc.second == "plan.import" && !success {
				t.Fatal("draft prevented an active claim", a, b)
			}
			var count int
			query := "SELECT count(*) FROM steps"
			if tc.first == "plan.approve" {
				query = "SELECT count(*) FROM events WHERE kind='plan-approved' AND revision=1"
			}
			if err := db.QueryRow(query).Scan(&count); err != nil || (count == 1) != success {
				t.Fatal(count, err)
			}
		})
	}
}
