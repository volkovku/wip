package rpc_test

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

const testingStart = `{"session_id":"` + stepSession + `","name":"Final testing #2","testing_task":5,"actor":"tdd"}`

func testingRPC(t *testing.T, now func() time.Time, home string) (http.Handler, *sql.DB) {
	t.Helper()
	server, db := stepServerIn(t, now, nil, home)
	reports := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{
		RecordReview: store.RecordReview(db, now), AddCorrections: store.AddCorrections(db, now),
		CheckCorrection: store.CheckCorrection(db, now), RecordCheck: store.RecordCheck(db, now),
		TrackQuery: store.TrackQuery(db, now), Next: store.SessionNext(db),
	})
	const add = `{"session_id":"` + stepSession + `","testing_task":true,"review_id":%d`
	for _, bad := range []string{`,"summary":"Injected"`, `,"review_task":true`, `,"finding":1`, `,"requires":3`, `,"task_id":3`} {
		if got := sendStep(server, "task.add", fmt.Sprintf(add, 1)+bad+"}").Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Fatal(got)
		}
	}
	plan := strings.Replace(planThree, `\n## Task 3`, `\n## Checks\n- Build\n- Browser\n## Task 3`, 1)
	expectDoneCall(t, server, "plan.import", plan, `"revision":1`)
	expectDoneCall(t, server, "plan.approve", decisionOne, `"approval":"approved"`)
	expectDoneCall(t, server, "task.done", claimThree, `"task_id":3`)
	expectDoneCall(t, server, "task.done", `{"session_id":"`+stepSession+`","task_id":4}`, `"task_id":4`)
	const prefix = `{"session_id":"` + stepSession + `","report":{"revision":1,"reporter":"tdd","source_revision":"base",`
	const times = `"outcome":"passed","started_at":"2026-01-01T10:00:00Z","finished_at":"2026-01-01T10:00:01Z"`
	for _, name := range []string{"Build", "Browser"} {
		expectDoneCall(t, reports, "session.verify", prefix+fmt.Sprintf(`"source_digest":"A","name":%q,`, name)+times+"}}", `"event_id":`)
	}
	got := expectDoneCall(t, reports, "session.review", prefix+`"source_digest":"A","decision":"changes_requested","findings":["Fix"]}}`, `"event_id":`)
	var decision struct{ Result rpc.ReviewResult }
	if err := json.Unmarshal([]byte(got), &decision); err != nil {
		t.Fatal(err)
	}
	id := decision.Result.EventID
	expectDoneCall(t, reports, "correction.add", prefix[:strings.Index(prefix, `"source_revision"`)]+fmt.Sprintf(`"review_id":%d,"corrections":[{"finding":1,"location":"ui","trigger":"resize","check":"smoke"}]}}`, id), `"event_id":`)
	register := fmt.Sprintf(add, id) + "}"
	if got := sendStep(server, "task.add", register).Body.String(); !hasErrorCode(got, rpc.CodeSessionPending) {
		t.Fatal(got)
	}
	check := prefix + fmt.Sprintf(`"source_digest":"B","review_id":%d,"finding":1,"name":"smoke",`, id) + times + "}}"
	bad := strings.Replace(check, `"finding":1`, `"finding":1,"testing_step_id":9999`, 1)
	if got := sendStep(reports, "correction.check", bad).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
		t.Fatal(got)
	}
	expectDoneCall(t, reports, "correction.check", check, `"event_id":`)
	expectDoneCall(t, server, "task.add", register, `"task_id":5`, `"round":2`, `"source_digest":"B"`)
	return server, db
}

func TestTestingRoundRPC(t *testing.T) {
	server, db := testingRPC(t, time.Now, t.TempDir())
	const start = testingStart
	for _, bad := range []string{`"testing_task":0`, `"testing_task":5,"task_id":3`, `"testing_task":5,"review_task":5`, `"testing_task":5,"delivery_task":5`} {
		if got := sendStep(server, "step.start", strings.Replace(start, `"testing_task":5`, bad, 1)).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Fatal(got)
		}
	}
	begin := make(chan struct{})
	replies := make(chan string, 2)
	for range 2 {
		go func() { <-begin; replies <- sendStep(server, "step.start", start).Body.String() }()
	}
	close(begin)
	first, second := <-replies, <-replies
	if hasErrorCode(first, rpc.CodeSessionPending) {
		first, second = second, first
	}
	if !strings.Contains(first, `"step_id":`) || !hasErrorCode(second, rpc.CodeSessionPending) {
		t.Fatal(first, second)
	}
	expectDoneCall(t, queryServer(db), "session.next", querySession, `"action":"verify"`, `"testing_task":`, `"actor":"tdd"`)
}

func TestTestingRoundRetryClock(t *testing.T) {
	origin := time.UnixMicro(stepEpoch).Add(11 * time.Hour)
	at := origin
	home := t.TempDir()
	server, db := testingRPC(t, func() time.Time { return at }, home)
	const task = `{"session_id":"` + stepSession + `","task_id":5}`
	read := func() rpc.TaskDetail {
		t.Helper()
		raw := timedRead(server, "task.show", task)
		var reply struct{ Result rpc.TaskDetail }
		if err := json.Unmarshal([]byte(raw), &reply); err != nil || reply.Result.Testing == nil {
			t.Fatal(raw, err)
		}
		return reply.Result
	}
	if got := read(); got.Work != nil || got.Status != "open" {
		t.Fatal(got)
	}
	start := func() int64 {
		t.Helper()
		var reply struct{ Result rpc.StepStartResult }
		raw := expectDoneCall(t, server, "step.start", testingStart, `"task_id":5`)
		if err := json.Unmarshal([]byte(raw), &reply); err != nil {
			t.Fatal(err)
		}
		return reply.Result.StepID
	}
	finish := func(id int64, outcome string) {
		t.Helper()
		expectDoneCall(t, server, "step.finish", fmt.Sprintf(`{"session_id":"%s","step_id":%d,"outcome":%q}`, stepSession, id, outcome), `"task_id":5`)
	}
	first := start()
	at = origin.Add(40 * time.Second)
	finish(first, "failed")
	at = origin.Add(60 * time.Second)
	if got := read(); got.Work == nil || got.Work.ElapsedUS != 40000000 || got.Work.RunningSince != "" || got.Status != "open" {
		t.Fatal(got)
	}
	retry := start()
	at = origin.Add(80 * time.Second)
	for _, name := range []string{"Build", "Browser"} {
		expectDoneCall(t, server, "session.verify", fmt.Sprintf(`{"session_id":"%s","report":{"name":%q,"reporter":"tdd","revision":1,"outcome":"passed","source_revision":"base","source_digest":"B","testing_step_id":%d,"started_at":"2026-01-01T11:01:10Z","finished_at":"2026-01-01T11:01:20Z"}}`, stepSession, name, retry), `"event_id":`)
	}
	at = origin.Add(110 * time.Second)
	finish(retry, "succeeded")
	assertTotal := func() {
		t.Helper()
		got := read()
		if got.Status != "closed" || got.Work == nil || got.Work.ElapsedUS != 90000000 || got.Work.RunningSince != "" || got.Testing.Attempt.StepID != retry {
			t.Fatal(got)
		}
	}
	assertTotal()
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	restored, err := store.OpenIn(t.Context(), home)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	server = queryServer(restored)
	assertTotal()
}

func TestTestingRoundRollbackAndHolds(t *testing.T) {
	origin := time.UnixMicro(stepEpoch).Add(11 * time.Hour)
	at := origin
	now := func() time.Time { return at }
	server, db := testingRPC(t, now, t.TempDir())
	controls := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{PauseSession: store.PauseSession(db, now), ResumeSession: store.ResumeSession(db, now), TrackQuery: store.TrackQuery(db, now)})
	const show = `{"session_id":"` + stepSession + `","task_id":5}`
	const checkpoint = `{"session_id":"` + stepSession + `","report":{"reporter":"tdd","revision":1,"if_event_id":0,"base_commit":"base","initial_snapshot":"/missing/start","verified_snapshot":"/missing/C","verified_digest":"C","check_refs":[],"environment":{},"next_action":"Review"}}`
	expectDoneCall(t, server, "step.start", testingStart, `"task_id":5`)
	at = origin.Add(10 * time.Second)
	expectDoneCall(t, controls, "session.pause", querySession, `"state":"paused"`)
	at = origin.Add(30 * time.Second)
	expectDoneCall(t, controls, "session.resume", querySession, `"state":"open"`)
	at = origin.Add(40 * time.Second)
	if _, err := db.Exec(`CREATE TRIGGER reject_supersession BEFORE INSERT ON events WHEN NEW.kind='testing-task-superseded' BEGIN SELECT RAISE(ABORT,'write failure'); END`); err != nil {
		t.Fatal(err)
	}
	if got := sendStep(server, "checkpoint.set", checkpoint).Body.String(); !hasErrorCode(got, rpc.CodeInternalError) {
		t.Fatal(got)
	}
	if got := timedRead(server, "task.show", show); !strings.Contains(got, `"status":"active"`) || !strings.Contains(got, `"elapsed_us":10000000`) || !strings.Contains(got, `"running_since":"2026-01-01T11:00:30Z"`) {
		t.Fatal(got)
	}
	if _, err := db.Exec("DROP TRIGGER reject_supersession"); err != nil {
		t.Fatal(err)
	}
	expectDoneCall(t, server, "checkpoint.set", checkpoint, `"event_id":`)
	if got := timedRead(server, "task.show", show); !strings.Contains(got, `"status":"closed"`) || !strings.Contains(got, `"elapsed_us":20000000`) || !strings.Contains(got, `"outcome":"interrupted"`) || !strings.Contains(got, `"superseded":true`) {
		t.Fatal(got)
	}
	if got := expectDoneCall(t, server, "session.history", show, `"testing-task-superseded"`); strings.Count(got, `"step-finished"`) != 1 {
		t.Fatal(got)
	}
}

func TestTestingRoundEarlyReviewClock(t *testing.T) {
	for _, unrelated := range []bool{false, true} {
		t.Run(fmt.Sprintf("unrelated=%t", unrelated), func(t *testing.T) {
			origin := time.UnixMicro(stepEpoch).Add(11 * time.Hour)
			at := origin
			now := func() time.Time { return at }
			server, db := testingRPC(t, now, t.TempDir())
			reviews := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{RecordTaskReview: store.RecordTaskReview(db, now), TrackQuery: store.TrackQuery(db, now)})
			const task = `{"session_id":"` + stepSession + `","task_id":5}`
			const review = `{"session_id":"` + stepSession + `","task_id":3,"report":{"revision":1,"reporter":"Lin","source_revision":"base","source_digest":"B",`
			var start struct{ Result rpc.StepStartResult }
			raw := expectDoneCall(t, server, "step.start", testingStart, `"task_id":5`)
			if err := json.Unmarshal([]byte(raw), &start); err != nil {
				t.Fatal(err)
			}
			step := start.Result.StepID
			at = origin.Add(10 * time.Second)
			var request struct{ Result rpc.ReviewActivityResult }
			raw = expectDoneCall(t, reviews, "task.review", review+`"risk":"Check focus"}}`, `"event_id":`)
			if err := json.Unmarshal([]byte(raw), &request); err != nil {
				t.Fatal(err)
			}
			at = origin.Add(25 * time.Second)
			for _, name := range []string{"Build", "Browser"} {
				expectDoneCall(t, server, "session.verify", fmt.Sprintf(`{"session_id":"%s","report":{"name":%q,"reporter":"tdd","revision":1,"outcome":"passed","source_revision":"base","source_digest":"B","testing_step_id":%d,"started_at":"2026-01-01T11:00:15Z","finished_at":"2026-01-01T11:00:25Z"}}`, stepSession, name, step), `"event_id":`)
			}
			if unrelated {
				expectDoneCall(t, server, "step.start", `{"session_id":"`+stepSession+`","name":"Read notes"}`, `"step_id":`)
				at = origin.Add(28 * time.Second)
				expectDoneCall(t, server, "step.finish", fmt.Sprintf(`{"session_id":"%s","step_id":%d,"outcome":"succeeded"}`, stepSession, step+3), `"outcome":"succeeded"`)
			}
			check := func(method, params string, elapsed int64, running string) {
				t.Helper()
				var reply struct{ Result struct{ Work *rpc.WorkTime } }
				raw := timedRead(server, method, params)
				if err := json.Unmarshal([]byte(raw), &reply); err != nil || reply.Result.Work == nil || reply.Result.Work.ElapsedUS != elapsed || reply.Result.Work.RunningSince != running {
					t.Fatal(raw, err)
				}
			}
			check("task.show", task, 10000000, "")
			stats := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{Stats: store.SessionStats(db, now), TrackQuery: store.TrackQuery(db, now)})
			readStats := func(want int64) {
				t.Helper()
				var reply struct{ Result rpc.SessionStats }
				raw := expectDoneCall(t, stats, "session.stats", querySession, `"active_us":`)
				if err := json.Unmarshal([]byte(raw), &reply); err != nil || reply.Result.ActiveUS == nil || *reply.Result.ActiveUS != want {
					t.Fatal(raw, err)
				}
				for _, d := range reply.Result.Details {
					if d.TestingStepID == step && (d.ElapsedUS == nil || *d.ElapsedUS != 0) {
						t.Fatal("check inside review hold counted as work", d)
					}
				}
			}
			readStats(11000000 + at.Sub(origin.Add(25*time.Second)).Microseconds())
			at = origin.Add(30 * time.Second)
			expectDoneCall(t, reviews, "task.review", review+fmt.Sprintf(`"request_id":%d,"decision":"approved","findings":[]}}`, request.Result.EventID), `"event_id":`)
			check("task.show", task, 10000000, "2026-01-01T11:00:30Z")
			at = origin.Add(40 * time.Second)
			expectDoneCall(t, server, "step.finish", fmt.Sprintf(`{"session_id":"%s","step_id":%d,"outcome":"succeeded"}`, stepSession, step), `"task_id":5`)
			check("task.show", task, 20000000, "")
			// The initial checks and correction share one second before this round.
			total := int64(21000000)
			if unrelated {
				total += 3000000
			}
			check("session.status", querySession, total, "")
			readStats(total)
		})
	}
}

func TestTestingRoundCheckOutsideAttempt(t *testing.T) {
	origin := time.UnixMicro(stepEpoch).Add(11 * time.Hour)
	at := origin
	server, _ := testingRPC(t, func() time.Time { return at }, t.TempDir())
	start := func() int64 {
		t.Helper()
		var reply struct{ Result rpc.StepStartResult }
		raw := expectDoneCall(t, server, "step.start", testingStart, `"task_id":5`)
		if err := json.Unmarshal([]byte(raw), &reply); err != nil {
			t.Fatal(err)
		}
		return reply.Result.StepID
	}
	finish := func(id int64, outcome string) {
		t.Helper()
		expectDoneCall(t, server, "step.finish", fmt.Sprintf(`{"session_id":"%s","step_id":%d,"outcome":%q}`, stepSession, id, outcome), `"task_id":5`)
	}
	first := start()
	at = origin.Add(40 * time.Second)
	finish(first, "failed")
	at = origin.Add(60 * time.Second)
	retry := start()
	at = origin.Add(80 * time.Second)
	for _, name := range []string{"Build", "Browser"} {
		expectDoneCall(t, server, "session.verify", fmt.Sprintf(`{"session_id":"%s","report":{"name":%q,"reporter":"tdd","revision":1,"outcome":"passed","source_revision":"base","source_digest":"B","testing_step_id":%d,"started_at":"2026-01-01T11:00:50Z","finished_at":"2026-01-01T11:01:10Z"}}`, stepSession, name, retry), `"event_id":`)
	}
	at = origin.Add(110 * time.Second)
	finish(retry, "succeeded")
	const task = `{"session_id":"` + stepSession + `","task_id":5}`
	for _, query := range []struct{ method, params, elapsed string }{
		{"task.show", task, `"elapsed_us":90000000`},
		{"session.status", querySession, `"elapsed_us":91000000`},
	} {
		if got := timedRead(server, query.method, query.params); !strings.Contains(got, query.elapsed) {
			t.Error(got)
		}
	}
	expectDoneCall(t, server, "session.history", querySession, `"started_at":"2026-01-01T11:00:50Z"`, `"finished_at":"2026-01-01T11:01:10Z"`)
}

func TestTestingRoundOptionalWork(t *testing.T) {
	server, db := testingRPC(t, time.Now, t.TempDir())
	expectDoneCall(t, server, "step.start", testingStart, `"task_id":5`)
	queries := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{
		Next: store.SessionNext(db), Status: store.SessionStatus(db),
		ContextView: store.SessionContextView(db), Export: store.ExportSession(db),
		TrackQuery: store.TrackQuery(db, time.Now),
	})
	for _, query := range []struct {
		method, params string
		work           int
	}{
		{"session.next", querySession, 1},
		{"session.status", querySession, 2},
		{"session.context", strings.TrimSuffix(querySession, "}") + `,"view":"verify"}`, 3},
		{"session.export", querySession, 3},
	} {
		t.Run(query.method, func(t *testing.T) {
			legacy := sendStep(queries, query.method, query.params).Body.String()
			current := timedRead(queries, query.method, query.params)
			for _, raw := range []string{legacy, current} {
				for _, field := range []string{`"testing_task":`, `"task_id":5`, `"round":2`, `"status":"active"`, `"attempt":`, `"actor":"tdd"`} {
					if !strings.Contains(raw, field) {
						t.Fatalf("missing %s: %s", field, raw)
					}
				}
			}
			if strings.Contains(legacy, `"work":`) || strings.Count(current, `"work":`) != query.work || strings.Count(current, `"running_since":`) != query.work {
				t.Fatalf("Unexpected timing fields: legacy=%s current=%s", legacy, current)
			}
		})
	}
}
