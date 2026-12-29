package dashboard_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

func TestReviewTimingWorkTotals(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, db, id, _ := translationFixture(t, "# Goal\n## Task 1 First\n## Task 2 Other\n", nil)
		ctx := t.Context()
		req := json.RawMessage("1")
		check := func(data json.RawMessage, err error) json.RawMessage {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
			return data
		}
		expect := func(task, seconds int64, anchor string) {
			t.Helper()
			want := rpc.WorkTime{ElapsedUS: seconds * 1e6, RunningSince: anchor}
			show, err := store.TaskShow(db)(ctx, id, task)
			if err != nil || show.Work == nil || *show.Work != want {
				t.Fatalf("task %d: got %+v, want %+v (%v)", task, show.Work, want, err)
			}
			list, err := store.TaskList(db)(ctx, id)
			if err != nil || list.Tasks[task-1].Work == nil || *list.Tasks[task-1].Work != want {
				t.Fatal(list, err)
			}
			report, err := store.ExportSession(db)(ctx, id)
			if err != nil || report.Tasks[task-1].Work == nil || *report.Tasks[task-1].Work != want {
				t.Fatal(report, err)
			}
		}
		session := func(seconds int64, anchor string) {
			t.Helper()
			want := rpc.WorkTime{ElapsedUS: seconds * 1e6, RunningSince: anchor}
			status, err := store.SessionStatus(db)(ctx, id)
			if err != nil || status.Work == nil || *status.Work != want {
				t.Fatalf("session: got %+v, want %+v (%v)", status.Work, want, err)
			}
			report, err := store.ExportSession(db)(ctx, id)
			if err != nil || report.Work == nil || *report.Work != want {
				t.Fatal(report, err)
			}
			compact, err := store.SessionContext(db)(ctx, id, nil)
			if err != nil || compact.Work == nil || *compact.Work != want {
				t.Fatal(compact, err)
			}
		}
		first := rpc.TaskStartParams{SessionID: id, TaskID: 1, Actor: "agent"}
		other := rpc.TaskStartParams{SessionID: id, TaskID: 2, Actor: "agent"}
		check(store.StartStep(db, time.Now)(ctx, rpc.StepStartParams{SessionID: id, Name: "Setup", TaskID: &first.TaskID}, time.Now(), req))
		time.Sleep(10 * time.Second)
		check(store.FinishStep(db, time.Now)(ctx, rpc.StepFinishParams{SessionID: id, StepID: 1, Outcome: "succeeded"}, time.Now(), req))
		check(store.ApprovePlan(db, time.Now)(ctx, rpc.PlanDecisionParams{SessionID: id, Revision: 1}, time.Now(), req))
		expect(1, 10, "")
		check(store.StartTask(db, time.Now)(ctx, first, time.Now(), req))
		anchor := time.Now().UTC().Add(-10 * time.Second).Format(time.RFC3339Nano)
		time.Sleep(7 * time.Second)
		check(store.StartTask(db, time.Now)(ctx, other, time.Now(), req))
		session(0, anchor)
		time.Sleep(3 * time.Second)
		check(store.CompleteTask(db, time.Now)(ctx, rpc.TaskChange{TaskStartParams: first}, time.Now(), req))
		time.Sleep(2 * time.Second)
		check(store.CompleteTask(db, time.Now)(ctx, rpc.TaskChange{TaskStartParams: other}, time.Now(), req))
		expect(1, 20, "")
		expect(2, 5, "")
		session(22, "")
		base, digest := "base", "A"
		review := &rpc.ReviewReport{SourceRevision: &base, SourceDigest: &digest, Decision: "changes_requested", Findings: []string{"Fix"}, Revision: 1, Reporter: "reviewer"}
		var decision rpc.ReviewResult
		if err := json.Unmarshal(check(store.RecordReview(db, time.Now)(ctx, rpc.ReviewParams{SessionID: id, Report: review}, time.Now(), req)), &decision); err != nil {
			t.Fatal(err)
		}
		batch := json.RawMessage(fmt.Sprintf(`{"reporter":"lead","revision":1,"review_id":%d,"corrections":[{"finding":1,"location":"reader.go","trigger":"Resize","check":"Smoke"}]}`, decision.EventID))
		check(store.AddCorrections(db, time.Now)(ctx, rpc.ReviewActivityParams{SessionID: id, Report: batch}, time.Now(), req))
		name := "Fix"
		check(store.EditPlan(db, time.Now)(ctx, "task.add", rpc.PlanEdit{SessionID: id, Summary: &name, ReviewTask: true, ReviewID: decision.EventID, Finding: 1}, time.Now(), req, 0))
		task, err := store.TaskShow(db)(ctx, id, 3)
		if err != nil || task.Work != nil {
			t.Fatal(task, err)
		}
		time.Sleep(time.Minute)
		marker := int64(3)
		step := rpc.StepStartParams{SessionID: id, Name: name, ReviewTask: &marker, Actor: "tdd"}
		check(store.StartStep(db, time.Now)(ctx, step, time.Now(), req))
		start := time.Now()
		time.Sleep(5 * time.Second)
		hold := rpc.SessionChange{SessionID: id, Actor: "lead", Reason: "Hold"}
		check(store.PauseSession(db, time.Now)(ctx, hold, time.Now(), req))
		time.Sleep(30 * time.Second)
		expect(3, 5, "")
		session(27, "")
		check(store.ResumeSession(db, time.Now)(ctx, hold, time.Now(), req))
		time.Sleep(5 * time.Second)
		check(store.DraftPlan(db, time.Now)(ctx, id, time.Now(), req))
		time.Sleep(30 * time.Second)
		expect(3, 10, "")
		check(store.DiscardPlan(db, time.Now)(ctx, rpc.PlanDecisionParams{SessionID: id, Revision: 2}, time.Now(), req))
		anchor = time.Now().UTC().Format(time.RFC3339Nano)
		time.Sleep(1 * time.Second)
		expect(3, 10, anchor)
		report := json.RawMessage(fmt.Sprintf(`{"reporter":"tester","revision":1,"review_id":%d,"finding":1,"name":"Smoke","outcome":"failed","started_at":"%s","finished_at":"%s","source_revision":"base","source_digest":"A"}`, decision.EventID, start.Add(-2*time.Second).Format(time.RFC3339Nano), time.Now().UTC().Format(time.RFC3339Nano)))
		check(store.CheckCorrection(db, time.Now)(ctx, rpc.ReviewActivityParams{SessionID: id, Report: report}, time.Now(), req))
		expect(3, 13, "")
		session(35, "")
		time.Sleep(time.Minute)
		check(store.StartStep(db, time.Now)(ctx, step, time.Now(), req))
		time.Sleep(3 * time.Second)
		check(store.FinishStep(db, time.Now)(ctx, rpc.StepFinishParams{SessionID: id, StepID: 5, Outcome: "interrupted"}, time.Now(), req))
		expect(3, 16, "")
		session(38, "")
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		db, err = store.Open(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		time.Sleep(time.Hour)
		expect(3, 16, "")
		session(38, "")
	})
}

func TestReviewTimingDashboard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		view, db, id, path := translationFixture(t, "# Goal\n## Task 1 First\n", nil)
		ctx := t.Context()
		req := json.RawMessage("1")
		check := func(data json.RawMessage, err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		overview := strings.TrimSuffix(path, "/plan?revision=1")
		expect := func(task, session string, live bool) {
			t.Helper()
			body := previewPage(t, view, overview)
			if !strings.Contains(body, ">"+task+"</span>") || (liveTasks(body) == 1) != live {
				t.Fatalf("expected %q and live=%t", task, live)
			}
			if task != "Open" && !strings.Contains(body, "Review · review · step 1") {
				t.Fatal("missing reviewer and step on review marker")
			}
			if strings.Contains(body, "Claimed by review") {
				t.Fatal("review appeared as a claim")
			}
			if session != "" {
				for _, page := range []string{overview, "http://127.0.0.1:1234/dashboard/"} {
					body := previewPage(t, view, page)
					if !strings.Contains(body, ">"+session+"</span>") || strings.Contains(body, "data-work-time data-since=") != live {
						t.Fatalf("%s expected %q live=%t", page, session, live)
					}
				}
			}
		}
		check(store.ApprovePlan(db, time.Now)(ctx, rpc.PlanDecisionParams{SessionID: id, Revision: 1}, time.Now(), req))
		check(store.CompleteTask(db, time.Now)(ctx, rpc.TaskChange{TaskStartParams: rpc.TaskStartParams{SessionID: id, TaskID: 1, Actor: "lead"}}, time.Now(), req))
		name := "Full review #2"
		check(store.EditPlan(db, time.Now)(ctx, "task.add", rpc.PlanEdit{SessionID: id, ReviewTask: true, Summary: &name}, time.Now(), req, 0))
		expect("Open", "0s", false)
		marker := int64(2)
		check(store.StartStep(db, time.Now)(ctx, rpc.StepStartParams{SessionID: id, ReviewTask: &marker, Name: name, Actor: "review"}, time.Now(), req))
		time.Sleep(90 * time.Second)
		expect("Active · 1m 30s", "1m 30s", true)
		hold := rpc.SessionChange{SessionID: id, Actor: "lead", Reason: "Hold"}
		check(store.PauseSession(db, time.Now)(ctx, hold, time.Now(), req))
		time.Sleep(5 * time.Minute)
		expect("Active · 1m 30s", "", false)
		check(store.ResumeSession(db, time.Now)(ctx, hold, time.Now(), req))
		time.Sleep(30 * time.Second)
		expect("Active · 2m 00s", "2m 00s", true)
		base, digest := "base", "A"
		report := &rpc.ReviewReport{SourceRevision: &base, SourceDigest: &digest, Decision: "approved", Findings: []string{}, Revision: 1, Reporter: "Lin"}
		check(store.RecordReview(db, time.Now)(ctx, rpc.ReviewParams{SessionID: id, Report: report}, time.Now(), req))
		check(store.FinishSession(db, time.Now)(ctx, hold, time.Now(), req))
		time.Sleep(time.Hour)
		expect("Closed · 2m 00s", "2m 00s", false)
		if strings.Contains(previewPage(t, view, path), name) {
			t.Fatal("review task appeared in approved plan")
		}
	})
}
