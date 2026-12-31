package rpc_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

func TestSessionStatsRPC(t *testing.T) {
	_, db := stepServer(t, time.Now)
	handler := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{Stats: store.SessionStats(db, time.Now), TrackQuery: store.TrackQuery(db, time.Now)})
	for _, params := range []string{`{}`, `{"session_id":"bad"}`, `{"session_id":"` + stepSession + `","task_id":3}`} {
		if got := sendStep(handler, "session.stats", params).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Fatal(got)
		}
	}
	if got := sendStep(handler, "session.stats", `{"session_id":"51a935b3-1f24-4832-92e4-712ce2504918"}`).Body.String(); !hasErrorCode(got, rpc.CodeSessionNotFound) {
		t.Fatal(got)
	}
	req := stepRequest("session.stats", querySession)
	req.Header.Del("Authorization")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatal(rec.Code)
	}
	if got := sendStep(handler, "session.stats", querySession).Body.String(); !strings.Contains(got, `"coverage":"missing"`) {
		t.Fatal(got)
	}
}

func TestSessionStatsClient(t *testing.T) {
	const base = `{"session_id":"` + stepSession + `","project_id":"ader","started_at":"2026-01-01T00:00:00Z","finished_at":null,"observed_at":"2026-01-01T00:00:10Z","wall_us":10000000,"active_us":null,"outside_us":0,"non_work_us":10000000,"coverage":"missing"}`
	var fixture rpc.SessionStats
	if err := json.Unmarshal([]byte(base), &fixture); err != nil {
		t.Fatal(err)
	}
	fixture.Page.Number = 1
	fixture.Details = []rpc.StatsDetail{}
	fixture.Actors = []rpc.StatsGroup{}
	fixture.Sources = []rpc.StatsGroup{}
	fixture.Commands.Groups = []rpc.StatsCommand{}
	for _, key := range rpc.StatsStages {
		fixture.Stages = append(fixture.Stages, rpc.StatsGroup{Key: key})
	}
	for _, key := range rpc.StatsWaits {
		fixture.Waits = append(fixture.Waits, rpc.StatsGroup{Key: key})
	}
	fixture.Waits[5].ElapsedUS = 10000000
	for _, scope := range rpc.StatsScopes {
		fixture.Commands.Scopes = append(fixture.Commands.Scopes, rpc.StatsCommand{Scope: scope})
	}
	data, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	valid := string(data)
	query := func(result string) error {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var request struct{ ID json.RawMessage }
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Error(err)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"jsonrpc":"2.0","id":` + string(request.ID) + `,"result":` + result + `}`))
		}))
		defer s.Close()
		_, err := rpc.GetSessionStats(t.Context(), s.URL+"/rpc", credential, rpc.StatsParams{SessionID: stepSession})
		return err
	}
	for _, raw := range []string{"null", "{}", `{"totals":{"requests":-1}}`, `{"totals":{"requests":1,"input_tokens":10,"cached_input_tokens":11}}`} {
		bad := strings.TrimSuffix(valid, "}") + `,"usage":` + raw + "}"
		if err := query(bad); !errors.Is(err, rpc.ErrProtocol) {
			t.Fatal("invalid usage accepted", raw, err)
		}
	}
	for _, bad := range []string{strings.Replace(valid, `"omitted":0`, `"omitted":-1`, 1), strings.Replace(valid, `"attempts":0`, `"attempts":null`, 1), strings.Replace(valid, `"scope":"workflow"`, `"scope":"unknown"`, 1), strings.Replace(valid, `"details":[]`, `"details":null`, 1)} {
		if err := query(bad); !errors.Is(err, rpc.ErrProtocol) {
			t.Fatal(bad, err)
		}
	}
	if err := query(valid); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{strings.Replace(valid, stepSession, "51a935b3-1f24-4832-92e4-712ce2504918", 1), strings.Replace(valid, "10000000", "0", 1), strings.Replace(valid, `"active_us":null,`, "", 1), strings.Replace(valid, `"outside_us":0`, `"outside_us":null`, 1), strings.Replace(valid, "missing", "measured", 1), strings.Replace(valid, `"finished_at":null`, `"finished_at":null,"private":true`, 1)} {
		if err := query(bad); !errors.Is(err, rpc.ErrProtocol) {
			t.Fatal(bad, err)
		}
	}
	active := int64(1000000)
	fixture.Coverage = "measured"
	fixture.Work = &rpc.WorkTime{ElapsedUS: active}
	fixture.ActiveUS = &active
	fixture.NonWorkUS = 9000000
	fixture.Waits[5].ElapsedUS = 9000000
	fixture.Counts.Attempts = 1
	fixture.Stages[7].Attempts = 1
	fixture.Stages[7].ElapsedUS = active
	fixture.ActorTotal, fixture.SourceTotal = 1, 1
	fixture.Actors = []rpc.StatsGroup{{ElapsedUS: active, Attempts: 1}}
	fixture.Sources = []rpc.StatsGroup{{ElapsedUS: active, Attempts: 1}}
	fixture.Page.Total = 2
	const start = "2026-01-01T00:00:01Z"
	const end = "2026-01-01T00:00:02Z"
	fixture.Details = []rpc.StatsDetail{
		{EventID: 1, Kind: "step-started", RecordedAt: start, StepID: 1, Stage: "unclassified", StartedAt: start, FinishedAt: end, Outcome: "succeeded", ElapsedUS: &active, FinishEventID: 2},
		{EventID: 2, Kind: "step-finished", RecordedAt: end, StepID: 1, StartedAt: start, FinishedAt: end, Outcome: "succeeded"},
	}
	data, err = json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	history := string(data)
	if err := query(history); err != nil {
		t.Fatal("historical step", err)
	}
	const finish = `"kind":"step-finished"`
	for _, tc := range []struct{ name, field, value string }{
		{"outcome", `"outcome":"succeeded"`, `"outcome":"bogus"`},
		{"finished_at", `"finished_at":"` + end + `"`, `"finished_at":"invalid"`},
		{"started_at", `"started_at":"` + start + `"`, `"started_at":"invalid"`},
		{"reversed", `"started_at":"` + start + `"`, `"started_at":"2026-01-01T00:00:03Z"`},
		{"report_event_id", finish, finish + `,"report_event_id":-1`},
		{"step_id", `"step_id":1`, `"step_id":0`},
		{"observed_end", finish, finish + `,"observed_end":true`},
		{"invalidated_by", finish, finish + `,"invalidated_by":-1`},
		{"review_id", finish, finish + `,"review_id":-1`},
		{"registration_id", finish, finish + `,"registration_id":-1`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prefix, detail, ok := strings.Cut(history, finish)
			if !ok {
				t.Fatal("missing finish record")
			}
			bad := prefix + strings.Replace(finish+detail, tc.field, tc.value, 1)
			if bad == history {
				t.Fatal("fixture was not modified")
			}
			if err := query(bad); !errors.Is(err, rpc.ErrProtocol) {
				t.Fatal(err)
			}
		})
	}
}

func TestSessionStatsSelectors(t *testing.T) {
	_, db := stepServer(t, time.Now)
	handler := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{Stats: store.SessionStats(db, time.Now), TrackQuery: store.TrackQuery(db, time.Now)})
	for _, input := range []string{`"page":0`, `"page":null`, `"page":-1`, `"page":"1"`, `"page":1,"page":2`, `"stage":""`, `"stage":"other"`, `"stage":null`, `"before":1`} {
		params := strings.TrimSuffix(querySession, "}") + "," + input + "}"
		if got := sendStep(handler, "session.stats", params).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Fatal(got)
		}
	}
	got := sendStep(handler, "session.stats", strings.TrimSuffix(querySession, "}")+`,"page":9223372036854775807,"stage":"corrections"}`).Body.String()
	if !strings.Contains(got, `"number":9223372036854775807`) || !strings.Contains(got, `"details":[]`) {
		t.Fatal(got)
	}
}

const statsChecks = 600
const statsRounds = 12

func statsFixture(t *testing.T) func(string, string) json.RawMessage {
	t.Helper()
	const n = statsChecks
	now := func() time.Time { return time.UnixMicro(stepEpoch + 20000000) }
	_, db := stepServer(t, now)
	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO plans VALUES(?,1,'{"Tasks":[{"ID":3,"Summary":"First"}]}')`, stepSession)
	for i := 1; i <= n; i++ {
		actor := fmt.Sprintf("tester%04d", i)
		digest := fmt.Sprintf("digest%04d", i)
		if i == 1 {
			actor = strings.Repeat("x", 300)
			digest = strings.Repeat("y", 300)
		}
		outcome, stepOutcome := "failed", "failed"
		if i%2 == 0 {
			outcome, stepOutcome = "passed", "succeeded"
		}
		exec(`INSERT INTO command_invocations(invocation_id,session_id,command,started_at,finished_at,duration_ms,origin,outcome,response_bytes) VALUES(?,?,'session-verify',?,?,3,'server','succeeded',123)`, i, stepSession, stepEpoch, stepEpoch)
		exec(`INSERT INTO steps(step_id,session_id,name,started_at,finished_at,outcome) VALUES(?,?,'suite',?,?,?)`, i, stepSession, stepEpoch, stepEpoch+1000000, stepOutcome)
		exec(`INSERT INTO events(event_id,session_id,invocation_id,actor_id,step_id,recorded_at,kind,revision) VALUES(?,?,?,?,?,?,'session-verify',1)`, i, stepSession, i, actor, i, stepEpoch+1000000)
		report := fmt.Sprintf(`{"revision":1,"name":"suite","reporter":%q,"outcome":%q,"started_at":"2026-01-01T00:00:00Z","finished_at":"2026-01-01T00:00:01Z","source_revision":"base","source_digest":%q,"notes":"PRIVATE %s"}`, actor, outcome, digest, strings.Repeat("a", 2048))
		exec(`INSERT INTO check_reports VALUES(?,?,1,NULL,'suite',?)`, i, stepSession, report)
	}
	for i := 1; i <= statsRounds; i++ {
		step := n + i
		first := n + i*2 - 1
		exec(`INSERT INTO steps(step_id,session_id,name,started_at,finished_at,outcome) VALUES(?,?,?,?,?,'succeeded')`, step, stepSession, fmt.Sprintf("Final testing #%d", i), stepEpoch, stepEpoch+1000000)
		for j, kind := range []string{"step-started", "step-finished"} {
			id := first + j
			exec(`INSERT INTO command_invocations(invocation_id,session_id,command,started_at,finished_at,duration_ms,origin,outcome,response_bytes) VALUES(?,?,?,?,?,0,'server','succeeded',0)`, id, stepSession, kind, stepEpoch, stepEpoch)
			exec(`INSERT INTO events(event_id,session_id,invocation_id,step_id,recorded_at,kind,revision) VALUES(?,?,?,?,?,?,1)`, id, stepSession, id, step, stepEpoch+1000000, kind)
		}
	}
	exec(`UPDATE sessions SET finished_at=?,last_activity_at=? WHERE session_id=?`, stepEpoch+20000000, stepEpoch+20000000, stepSession)
	exec(`INSERT INTO command_invocations(session_id,command,started_at,finished_at,origin,outcome,duration_ms,retrospective,after_finish) VALUES(?,'session-stats',?,?,'client','rejected',11,1,1),(?,'task-start',?,?,'server','interrupted',NULL,0,0)`, stepSession, stepEpoch, stepEpoch, stepSession, stepEpoch, stepEpoch)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	handler := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{Now: now, Stats: store.SessionStats(db, now), History: store.History(db), TrackQuery: store.TrackQuery(db, now)})
	call := func(method, params string) json.RawMessage {
		t.Helper()
		var result struct{ Result json.RawMessage }
		body := sendStep(handler, method, params).Body.Bytes()
		if err := json.Unmarshal(body, &result); err != nil || len(result.Result) == 0 {
			t.Fatalf("%s: %v, %s", method, err, body[:min(len(body), 200)])
		}
		return result.Result
	}
	return call
}

func TestSessionStatsLarge(t *testing.T) {
	const n = statsChecks + 2*statsRounds
	call := statsFixture(t)
	history := statsFixture(t)
	initial := call("session.stats", querySession)
	events := history("session.history", querySession)
	commands := history("session.history", strings.TrimSuffix(querySession, "}")+`,"commands":true}`)
	t.Logf("matched initial history: 2 calls, %d event bytes + %d command bytes = %d bytes; statistics: 1 call, %d bytes", len(events), len(commands), len(events)+len(commands), len(initial))
	if len(initial) >= len(events)+len(commands) || strings.Contains(string(initial), "PRIVATE") || !strings.Contains(string(events), "PRIVATE") {
		t.Fatal("unexpected report contents")
	}
	var first rpc.SessionStats
	if err := json.Unmarshal(initial, &first); err != nil || first.Page.Total != n || first.Page.Omitted != n-50 || first.Page.Next != 2 || len(first.Details) != 50 || first.Counts.Failures != 300 || first.Counts.Retries != 300 || first.ActorTotal != statsChecks+1 || first.SourceTotal != statsChecks+1 || len(first.Actors) != 24 || len(first.Sources) != 24 || !first.Details[0].Truncated || len(first.Details[0].Actor) > 128 || len(first.Details[0].Source.Digest) > 128 {
		t.Fatal("initial report", err, first.Page, first.Counts)
	}
	if len(first.Commands.Scopes) != 4 || first.Commands.Scopes[0].Count != n+1 || first.Commands.Scopes[0].ServerMS != 1800 || first.Commands.Scopes[0].UnknownDuration != 1 || first.Commands.Scopes[0].UnknownBytes != 1 || first.Commands.Scopes[0].ResponseBytes != 73800 || first.Commands.Scopes[3].Count != 1 || first.Commands.Scopes[3].ClientMS != 11 || first.Commands.Scopes[3].UnknownBytes != 1 {
		t.Fatal(first.Commands)
	}
	var log rpc.History
	if err := json.Unmarshal(commands, &log); err != nil || log.Commands == nil || log.Commands.Other.ByCommand["session-stats"] != 1 {
		t.Fatal("unexpected log", err)
	}
	if first.Counts.Attempts != statsChecks+statsRounds || len(initial) > 40*1024 {
		t.Fatal(first.Counts, len(initial))
	}
	var seen int64
	for p := int64(1); ; p++ {
		var report rpc.SessionStats
		raw := call("session.stats", strings.TrimSuffix(querySession, "}")+`,"stage":"full_verification","page":`+strconv.FormatInt(p, 10)+"}")
		if err := json.Unmarshal(raw, &report); err != nil || report.Page.Number != p || report.Page.Total != statsChecks+statsRounds || report.Counts != first.Counts || !reflect.DeepEqual(report.Stages, first.Stages) || report.Commands.Scopes[0] != first.Commands.Scopes[0] {
			t.Fatal(err, report.Page)
		}
		for _, d := range report.Details {
			seen++
			wantID := seen
			if seen > statsChecks {
				wantID = statsChecks + 2*(seen-statsChecks) - 1
			}
			if d.EventID != wantID || d.StepID != seen {
				t.Fatal(seen, d)
			}
		}
		if report.Page.Next == 0 {
			break
		}
	}
	if seen != statsChecks+statsRounds {
		t.Fatal(seen)
	}
}
