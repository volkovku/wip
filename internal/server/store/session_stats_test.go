package store_test

import (
	"database/sql"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

func TestSessionStatsClock(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	open := func() *sql.DB {
		db, err := store.OpenIn(ctx, dir)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		return db
	}
	db := open()
	epoch := time.UnixMicro(start).UTC()
	at := epoch
	now := func() time.Time { return at }
	set := func(second int) { at = epoch.Add(time.Duration(second) * time.Second) }
	call := func(raw json.RawMessage, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	req := json.RawMessage("1")
	addSession(t, db, session)
	read := func(wall, active, nonwork int64, coverage string, running bool) rpc.SessionStats {
		t.Helper()
		got, err := store.SessionStats(db, now)(ctx, rpc.StatsParams{SessionID: session})
		if err != nil || got.ObservedAt != at.Format(time.RFC3339Nano) || got.WallUS != wall || got.NonWorkUS != nonwork || got.Coverage != coverage || got.OutsideUS != 0 {
			t.Fatalf("stats %+v, %v", got, err)
		}
		status, err := store.SessionStatus(db)(ctx, session)
		if err != nil {
			t.Fatal(err)
		}
		if active < 0 {
			if got.Work != nil || got.ActiveUS != nil || status.Work != nil {
				t.Fatal(got, status.Work)
			}
		} else if got.Work == nil || status.Work == nil || got.ActiveUS == nil || *got.ActiveUS != active || status.Work.Elapsed(at) != active || got.Work.Elapsed(at) != active || (got.Work.RunningSince != "") != running {
			t.Fatal(got, status.Work)
		}
		return got
	}
	read(0, -1, 0, "missing", false)
	call(store.ImportPlan(db, now)(ctx, rpc.PlanImportParams{SessionID: session, Markdown: "# Goal\n## Task 1 First\n## Task 2 Other\n"}, at, req))
	call(store.ApprovePlan(db, now)(ctx, rpc.PlanDecisionParams{SessionID: session, Revision: 1}, at, req))
	first := rpc.TaskChange{TaskStartParams: rpc.TaskStartParams{SessionID: session, TaskID: 1, Actor: "Ada"}}
	second := rpc.TaskChange{TaskStartParams: rpc.TaskStartParams{SessionID: session, TaskID: 2, Actor: "Bea"}}
	call(store.StartTask(db, now)(ctx, first.TaskStartParams, at, req))
	read(0, 0, 0, "measured", true)
	set(4)
	call(store.RecordCheck(db, now)(ctx, rpc.CheckParams{SessionID: session, TaskID: &first.TaskID, Report: rpc.CheckReport{CheckSummary: rpc.CheckSummary{Name: "Smoke", Outcome: "failed", Reporter: "tester", FinishedAt: at.Format(time.RFC3339Nano)}, Revision: 1, StartedAt: epoch.Add(2 * time.Second).Format(time.RFC3339Nano)}}, at, req))
	set(7)
	call(store.StartTask(db, now)(ctx, second.TaskStartParams, at, req))
	set(10)
	call(store.CompleteTask(db, now)(ctx, first, at, req))
	set(12)
	read(12000000, 12000000, 0, "measured", true)
	call(store.FinishStep(db, now)(ctx, rpc.StepFinishParams{SessionID: session, StepID: 3, Outcome: "interrupted"}, at, req))
	hold := rpc.SessionChange{SessionID: session, Actor: "Ada", Reason: "Hold"}
	call(store.PauseSession(db, now)(ctx, hold, at, req))
	set(22)
	read(22000000, 12000000, 10000000, "measured", false)
	call(store.ResumeSession(db, now)(ctx, hold, at, req))
	call(store.StartTask(db, now)(ctx, second.TaskStartParams, at, req))
	set(30)
	call(store.CompleteTask(db, now)(ctx, second, at, req))
	stats := read(30000000, 20000000, 10000000, "measured", false)
	if stats.OverlapUS != 2000000 || stats.Stages[0].ElapsedUS != 20000000 || stats.Stages[1].ElapsedUS != 2000000 || stats.Waits[0].ElapsedUS != 10000000 || stats.Counts.Attempts != 4 || stats.Counts.Interrupted != 1 || stats.Counts.Failures != 1 || stats.Counts.Retries != 1 {
		t.Fatal(stats)
	}
	if len(stats.Actors) != 3 || stats.Actors[0].Key != "Ada" || stats.Actors[0].ElapsedUS != 10000000 || stats.Actors[1].Key != "Bea" || stats.Actors[1].ElapsedUS != 13000000 || stats.Actors[2].ElapsedUS != 2000000 || len(stats.Sources) != 1 || stats.Sources[0].Source != nil || stats.Sources[0].ElapsedUS != 20000000 {
		t.Fatal(stats.Actors, stats.Sources)
	}
	if again := read(30000000, 20000000, 10000000, "measured", false); !reflect.DeepEqual(stats, again) {
		t.Fatal(again)
	}
	call(store.RecordReview(db, now)(ctx, rpc.ReviewParams{SessionID: session, Report: &rpc.ReviewReport{Reporter: "Lin", Revision: 1, Decision: "approved", Findings: []string{}}}, at, req))
	call(store.FinishSession(db, now)(ctx, hold, at, req))
	if got := read(30000000, 20000000, 10000000, "partial", false); got.FinishedAt == nil {
		t.Fatal(got)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db = open()
	set(45)
	read(30000000, 20000000, 10000000, "partial", false)
}

func TestSessionStatsHistoricalRounds(t *testing.T) {
	isolate(t, t.TempDir())
	db := openStore(t)
	addSession(t, db, session)
	exec(t, db, `INSERT INTO plans VALUES (?,1,'{"Questions":[{"ID":1}],"Tasks":[]}'),(?,2,'{"Tasks":[{"ID":1,"Summary":"First"},{"ID":2,"Summary":"Final testing #1"},{"ID":3,"Summary":"Full review #1"}]}')`, session, session)
	exec(t, db, `INSERT INTO tasks VALUES (?,1,'closed'),(?,2,'closed'),(?,3,'closed'),(?,4,'closed'),(?,5,'closed'),(?,6,'closed')`, session, session, session, session, session, session)
	at := func(s int64) int64 { return start + s*1000000 }
	event := func(id, second int64, kind string, task, step int64, actor string) {
		t.Helper()
		revision := 2
		if id <= 2 {
			revision = 1
		}
		exec(t, db, `INSERT INTO command_invocations(invocation_id,session_id,command,started_at,finished_at,origin,outcome) VALUES(?,?,?,?,?,'server','succeeded')`, id, session, kind, at(second), at(second))
		exec(t, db, `INSERT INTO events(event_id,session_id,invocation_id,recorded_at,kind,revision,task_id,step_id,actor_id) VALUES(?,?,?,?,?,?,nullif(?,0),nullif(?,0),nullif(?,''))`, id, session, id, at(second), kind, revision, task, step, actor)
	}
	activity := func(id, task int64, report string) {
		t.Helper()
		exec(t, db, `INSERT INTO review_activity VALUES(?,?,2,?,?)`, id, session, task, report)
	}
	event(1, 0, "plan-imported", 0, 0, "")
	event(2, 2, "plan-answered", 0, 0, "dashboard")
	event(3, 3, "plan-imported", 0, 0, "")
	event(4, 6, "plan-approved", 0, 0, "owner")
	event(5, 6, "task-review", 1, 0, "Ada")
	activity(5, 1, `{"risk":"PRIVATE" }`)
	event(6, 6, "task-review", 1, 0, "Ada")
	activity(6, 1, `{"risk":"PRIVATE" }`)
	event(7, 6, "task-review", 1, 0, "Lin")
	activity(7, 1, `{"request_id":6,"decision":"changes_requested","findings":["PRIVATE"]}`)
	event(8, 6, "correction-check", 1, 0, "Tdd")
	activity(8, 1, `{"review_id":7,"finding":1,"outcome":"passed","started_at":"2026-01-01T00:00:06Z","finished_at":"2026-01-01T00:00:08Z","source_revision":"base","source_digest":"B","notes":"PRIVATE"}`)
	event(9, 8, "testing-task-added", 4, 0, "")
	activity(9, 4, `{"round":2,"review_id":7,"source_revision":"base","source_digest":"B"}`)
	exec(t, db, insertStep, session, 4, "Full review #99", at(8), at(12), "succeeded", false)
	event(10, 8, "step-started", 4, 1, "tester")
	exec(t, db, insertStep, session, nil, "PRIVATE", at(10), at(14), "interrupted", true)
	event(11, 10, "step-started", 0, 2, "")
	exec(t, db, insertStep, session, nil, "suite", at(9), at(10), "failed", false)
	event(12, 10, "session-verify", 0, 3, "tester")
	exec(t, db, `INSERT INTO check_reports VALUES(?,?,2,NULL,'suite','{"testing_step_id":1,"outcome":"failed","source_revision":"base","source_digest":"B","notes":"PRIVATE"}')`, 12, session)
	exec(t, db, insertStep, session, nil, "suite", at(11), at(12), "succeeded", false)
	event(13, 12, "session-verify", 0, 4, "tester")
	exec(t, db, `INSERT INTO check_reports VALUES(?,?,2,NULL,'suite','{"testing_step_id":1,"outcome":"passed","source_revision":"base","source_digest":"B"}')`, 13, session)
	event(14, 12, "step-finished", 4, 1, "tester")
	event(15, 14, "step-finished", 0, 2, "")
	event(16, 14, "session-review", 0, 0, "Lin")
	exec(t, db, `INSERT INTO session_reviews VALUES(?,?,2,'{"decision":"approved","findings":[],"source_revision":"base","source_digest":"B"}')`, 16, session)
	event(17, 14, "delivery-task-added", 5, 0, "")
	activity(17, 5, `{"review_id":16,"summary":"Apply changes"}`)
	event(18, 14, "delivery-task-added", 6, 0, "")
	activity(18, 6, `{"review_id":16,"summary":"Destination testing"}`)
	exec(t, db, insertStep, session, 5, "Apply changes", at(14), at(16), "succeeded", false)
	event(19, 14, "step-started", 5, 5, "lead")
	event(20, 16, "step-finished", 5, 5, "lead")
	exec(t, db, insertStep, session, 6, "Destination testing", at(16), at(19), "succeeded", false)
	event(21, 16, "step-started", 6, 6, "tester")
	event(22, 19, "step-finished", 6, 6, "tester")
	event(23, 19, "session-verify", 0, 0, "tester")
	exec(t, db, `INSERT INTO check_reports VALUES(?,?,2,NULL,'suite','{"outcome":"invalidated"}')`, 23, session)
	event(24, 19, "testing-task-superseded", 4, 0, "system")
	read := store.SessionStats(db, func() time.Time { return time.UnixMicro(at(20)) })
	stats, err := read(t.Context(), rpc.StatsParams{SessionID: session})
	if err != nil || stats.ActiveUS == nil || *stats.ActiveUS != 13000000 || stats.NonWorkUS != 7000000 || stats.OverlapUS != 2000000 || stats.Coverage != "partial" || stats.Counts != (rpc.StatsCounts{Attempts: 7, Failures: 1, Interrupted: 1, Retries: 1, Requests: 2, Reviews: 2, Findings: 1, Untimed: 2}) {
		t.Fatal(stats, err)
	}
	for i, want := range []int64{0, 0, 4000000, 0, 2000000, 2000000, 3000000, 4000000} {
		if stats.Stages[i].ElapsedUS != want {
			t.Fatal(stats.Stages)
		}
	}
	for i, want := range []int64{0, 1000000, 2000000, 3000000, 0, 1000000} {
		if stats.Waits[i].ElapsedUS != want {
			t.Fatal(stats.Waits)
		}
	}
	details := map[int64]rpc.StatsDetail{}
	for _, d := range stats.Details {
		details[d.EventID] = d
	}
	if details[5].SupersededBy != 6 || details[7].Outcome != "changes_requested" || details[8].ReviewID != 7 || details[8].StepID != 0 || details[10].Stage != "full_verification" || details[10].Round != 2 || details[10].RegistrationID != 9 || details[10].SupersededBy != 24 || details[10].FinishEventID != 14 || details[11].Stage != "unclassified" || !details[11].ObservedEnd || details[12].TestingStepID != 1 || details[13].RetryOf != 12 || details[13].InvalidatedBy != 23 || details[19].ReviewID != 16 || details[21].Stage != "destination_testing" {
		t.Fatal(details)
	}
	if raw, err := json.Marshal(stats); err != nil || strings.Contains(string(raw), "PRIVATE") {
		t.Fatal(string(raw), err)
	}
}

func TestSessionStatsUntimed(t *testing.T) {
	isolate(t, t.TempDir())
	db := openStore(t)
	addSession(t, db, session)
	exec(t, db, `INSERT INTO plans VALUES (?,1,'{"Tasks":[]}')`, session)
	exec(t, db, insertInvocation, session, "session-review", "Lin", nil, nil, start, start, 0, "server", "succeeded", nil, 50, false, false)
	exec(t, db, `INSERT INTO events(session_id,invocation_id,actor_id,recorded_at,kind,revision) VALUES (?,1,'Lin',?,'session-review',1)`, session, start)
	exec(t, db, `INSERT INTO session_reviews VALUES(1,?,1,'{"decision":"approved","findings":[]}')`, session)
	stats, err := store.SessionStats(db, time.Now)(t.Context(), rpc.StatsParams{SessionID: session})
	if err != nil || stats.Coverage != "missing" || stats.ActiveUS != nil || stats.Counts.Untimed != 1 || stats.Counts.Reviews != 1 || stats.Counts.Attempts != 0 {
		t.Fatal(stats, err)
	}
}

func TestSessionStatsWaitsAndRetryScope(t *testing.T) {
	for _, tc := range []struct {
		name        string
		first, last int64
		outcome     string
	}{{"same order", 1, 2, "failed"}, {"reverse order", 2, 1, "failed"}, {"last succeeded", 2, 1, "succeeded"}, {"last cancelled", 1, 2, "cancelled"}, {"last interrupted", 2, 1, "interrupted"}} {
		t.Run(tc.name, func(t *testing.T) {
			isolate(t, t.TempDir())
			db := openStore(t)
			addSession(t, db, session)
			ctx := t.Context()
			var second int64
			now := func() time.Time { return time.UnixMicro(start + second*1000000) }
			req := json.RawMessage("1")
			call := func(raw json.RawMessage, err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			read := func() rpc.SessionStats {
				t.Helper()
				stats, err := store.SessionStats(db, now)(ctx, rpc.StatsParams{SessionID: session})
				if err != nil {
					t.Fatal(err)
				}
				return stats
			}
			call(store.ImportPlan(db, now)(ctx, rpc.PlanImportParams{SessionID: session, Markdown: "# Goal\n## Task 1 First\n## Task 2 Next\n### Requires\n- 1\n"}, now(), req))
			second = 4
			call(store.ApprovePlan(db, now)(ctx, rpc.PlanDecisionParams{SessionID: session, Revision: 1}, now(), req))
			second = 7
			got := read()
			if got.Waits[1].ElapsedUS != 0 || got.Waits[3].ElapsedUS != 4000000 || got.Waits[5].ElapsedUS != 3000000 {
				t.Errorf("unstarted dependency: %v", got.Waits)
			}
			begin := func() {
				call(store.StartStep(db, now)(ctx, rpc.StepStartParams{SessionID: session, Name: "Inspect"}, now(), req))
			}
			finish := func(id int64, outcome string) {
				call(store.FinishStep(db, now)(ctx, rpc.StepFinishParams{SessionID: session, StepID: id, Outcome: outcome}, now(), req))
			}
			begin()
			second = 8
			begin()
			second = 9
			finish(tc.first, "failed")
			second = 10
			finish(tc.last, tc.outcome)
			begin()
			finish(3, "succeeded")
			goal := "Other"
			call(store.EditPlan(db, now)(ctx, "plan.edit", rpc.PlanEdit{SessionID: session, Goal: &goal}, now(), req, 0))
			second = 11
			call(store.ApprovePlan(db, now)(ctx, rpc.PlanDecisionParams{SessionID: session, Revision: 2}, now(), req))
			begin()
			second = 12
			finish(4, "failed")
			begin()
			second = 13
			finish(5, "succeeded")
			got = read()
			expectedRetries := 2
			if tc.outcome == "succeeded" {
				expectedRetries = 1
			}
			if got.Counts.Retries != expectedRetries || got.Counts.Attempts != 5 || got.Waits[3].ElapsedUS != 5000000 || got.Waits[5].ElapsedUS != 3000000 {
				t.Fatal(got)
			}
			var starts []rpc.StatsDetail
			for _, e := range got.Details {
				if e.Kind == "step-started" {
					starts = append(starts, e)
				}
			}
			var previous int64
			if tc.outcome != "succeeded" {
				previous = starts[tc.last-1].EventID
			}
			if starts[1].RetryOf != 0 || starts[2].RetryOf != previous || starts[3].RetryOf != 0 || starts[4].RetryOf != starts[3].EventID {
				t.Fatal(starts)
			}
		})
	}
}
