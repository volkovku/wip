package dashboard_test

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/dashboard"
	"github.com/volkovku/wip/internal/server/store"
)

func liveTasks(body string) int {
	return len(regexp.MustCompile(`<span [^>]*data-progress="[^"]+"[^>]*data-since=`).FindAllString(body, -1))
}

func TestDashboardDuration(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		view, db, id, path := translationFixture(t, "# Goal\n## Task 1 First\n## Task 2 Other\n", nil)
		ctx := t.Context()
		request := json.RawMessage("1")
		check := func(_ json.RawMessage, err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		task := rpc.TaskStartParams{SessionID: id, TaskID: 1, Actor: "agent"}
		change := rpc.TaskChange{TaskStartParams: task, Reason: "Hold"}
		session := rpc.SessionChange{SessionID: id, Actor: "agent", Reason: "Hold"}
		check(store.ApprovePlan(db, time.Now)(ctx, rpc.PlanDecisionParams{SessionID: id, Revision: 1}, time.Now(), request))
		expect := func(first, second string, live int) {
			t.Helper()
			for _, page := range []string{strings.TrimSuffix(path, "/plan?revision=1"), path} {
				body := previewPage(t, view, page)
				if !strings.Contains(body, ">"+first+"</span>") || !strings.Contains(body, ">"+second+"</span>") || liveTasks(body) != live {
					t.Fatalf("%s at %s: expected %q, %q and %d timers", page, time.Now(), first, second, live)
				}
			}
		}
		expect("Open", "Open", 0)
		check(store.StartTask(db, time.Now)(ctx, task, time.Now(), request))
		start := time.Now()
		time.Sleep(90 * time.Second)
		check(store.RecordCheck(db, time.Now)(ctx, rpc.CheckParams{SessionID: id, TaskID: &task.TaskID, Report: rpc.CheckReport{CheckSummary: rpc.CheckSummary{Name: "Smoke", Outcome: "passed", Reporter: "tester", FinishedAt: time.Now().Format(time.RFC3339)}, Revision: 1, StartedAt: start.Add(time.Second).Format(time.RFC3339)}}, time.Now(), request))
		expect("Active · 1m 30s", "Open", 1)
		check(store.PauseSession(db, time.Now)(ctx, session, time.Now(), request))
		time.Sleep(5 * time.Minute)
		expect("Active · 1m 30s", "Open", 0)
		check(store.ResumeSession(db, time.Now)(ctx, session, time.Now(), request))
		check(store.StartStep(db, time.Now)(ctx, rpc.StepStartParams{SessionID: id, TaskID: &task.TaskID, Name: "Follow-up"}, time.Now(), request))
		time.Sleep(30 * time.Second)
		check(store.CompleteTask(db, time.Now)(ctx, change, time.Now(), request))
		expect("Closed · 2m 00s", "Open", 0)
		time.Sleep(time.Hour)
		check(store.ReopenTask(db, time.Now)(ctx, change, time.Now(), request))
		time.Sleep(time.Hour)
		expect("Open · 2m 00s", "Open", 0)
		check(store.StartTask(db, time.Now)(ctx, task, time.Now(), request))
		time.Sleep(10 * time.Second)
		check(store.BlockTask(db, time.Now)(ctx, change, time.Now(), request))
		time.Sleep(30 * time.Minute)
		expect("Blocked · 2m 10s", "Open", 0)
		check(store.UnblockTask(db, time.Now)(ctx, change, time.Now(), request))
		time.Sleep(5 * time.Second)
		check(store.CompleteTask(db, time.Now)(ctx, change, time.Now(), request))
		task.TaskID = 2
		check(store.StartTask(db, time.Now)(ctx, task, time.Now(), request))
		time.Sleep(10 * time.Second)
		check(store.FinishStep(db, time.Now)(ctx, rpc.StepFinishParams{SessionID: id, StepID: 5, Outcome: "interrupted"}, time.Now(), request))
		time.Sleep(time.Minute)
		check(store.StartTask(db, time.Now)(ctx, task, time.Now(), request))
		time.Sleep(120*time.Hour + 2*time.Second)
		expect("Closed · 2m 15s", "Active · 120h 00m 12s", 1)
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		reopened, err := store.Open(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer reopened.Close()
		view, err = dashboard.New("127.0.0.1:1234", reopened, make(chan struct{}))
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		expect("Closed · 2m 15s", "Active · 120h 00m 13s", 1)
	})
}

func TestDashboardDeliveryDuration(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		view, db, id, path := translationFixture(t, "# Goal\n## Task 1 First\n", nil)
		ctx := t.Context()
		req := json.RawMessage("1")
		check := func(data json.RawMessage, err error) json.RawMessage {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
			return data
		}
		check(store.ApprovePlan(db, time.Now)(ctx, rpc.PlanDecisionParams{SessionID: id, Revision: 1}, time.Now(), req))
		check(store.CompleteTask(db, time.Now)(ctx, rpc.TaskChange{TaskStartParams: rpc.TaskStartParams{SessionID: id, TaskID: 1, Actor: "agent"}}, time.Now(), req))
		base, digest := "base", "A"
		review := &rpc.ReviewReport{SourceRevision: &base, SourceDigest: &digest, Decision: "approved", Findings: []string{}, Revision: 1, Reporter: "reviewer", Delivery: "/missing"}
		check(store.RecordReview(db, time.Now)(ctx, rpc.ReviewParams{SessionID: id, Report: review}, time.Now(), req))
		task := int64(2)
		start := func() {
			check(store.StartStep(db, time.Now)(ctx, rpc.StepStartParams{SessionID: id, DeliveryTask: &task, Name: "Apply changes", Actor: "lead"}, time.Now(), req))
		}
		finish := func(step int64, outcome string) {
			check(store.FinishStep(db, time.Now)(ctx, rpc.StepFinishParams{SessionID: id, StepID: step, Outcome: outcome}, time.Now(), req))
		}
		expect := func(badge string, elapsed int64) {
			t.Helper()
			body := previewPage(t, view, strings.TrimSuffix(path, "/plan?revision=1"))
			if !strings.Contains(body, ">"+badge+"</span>") {
				t.Errorf("expected dashboard badge %q", badge)
			}
			list, err := store.TaskList(db)(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			export, err := store.ExportSession(db)(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if got, saved := list.Tasks[1].Delivery.ElapsedUS, export.Tasks[1].Delivery.ElapsedUS; got != elapsed || saved != elapsed {
				t.Errorf("task list %d and export %d, want %d microseconds", got, saved, elapsed)
			}
		}
		start()
		time.Sleep(2 * time.Second)
		pause := rpc.SessionChange{SessionID: id, Actor: "agent", Reason: "Hold"}
		check(store.PauseSession(db, time.Now)(ctx, pause, time.Now(), req))
		time.Sleep(10 * time.Second)
		check(store.ResumeSession(db, time.Now)(ctx, pause, time.Now(), req))
		time.Sleep(time.Second)
		finish(1, "failed")
		expect("Open · 3s", 3000000)

		start()
		time.Sleep(2 * time.Second)
		report := &rpc.CheckpointReport{Reporter: "lead", Revision: 1, BaseCommit: base, InitialSnapshot: "/missing", CheckRefs: []string{}, Environment: map[string]string{}, Blocker: "Wait for input"}
		params := rpc.CheckpointParams{SessionID: id, Report: report}
		data := check(store.SetCheckpoint(db, time.Now)(ctx, params, time.Now(), req))
		var checkpoint rpc.CheckpointResult
		if err := json.Unmarshal(data, &checkpoint); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Second)
		expect("Active · 5s", 3000000)
		report.IfEventID = checkpoint.EventID
		report.Blocker, report.NextAction = "", "Resume"
		check(store.SetCheckpoint(db, time.Now)(ctx, params, time.Now(), req))
		time.Sleep(2 * time.Second)
		finish(2, "succeeded")
		expect("Closed · 7s", 7000000)
	})
}

func TestDashboardDurationWhilePrerequisiteReopens(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		view, db, id, path := translationFixture(t, "# Goal\n## Task 1 First\n## Task 2 Second\n### Requires\n- 1\n", nil)
		ctx := t.Context()
		request := json.RawMessage("1")
		check := func(_ json.RawMessage, err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		first := rpc.TaskChange{TaskStartParams: rpc.TaskStartParams{SessionID: id, TaskID: 1, Actor: "agent"}, Reason: "Redo"}
		second := rpc.TaskStartParams{SessionID: id, TaskID: 2, Actor: "agent"}
		check(store.ApprovePlan(db, time.Now)(ctx, rpc.PlanDecisionParams{SessionID: id, Revision: 1}, time.Now(), request))
		check(store.CompleteTask(db, time.Now)(ctx, first, time.Now(), request))
		check(store.StartTask(db, time.Now)(ctx, second, time.Now(), request))
		time.Sleep(7 * time.Second)
		check(store.ReopenTask(db, time.Now)(ctx, first, time.Now(), request))
		time.Sleep(time.Minute)
		if body := previewPage(t, view, path); !strings.Contains(body, "Blocked · 7s") || liveTasks(body) != 0 {
			t.Error("dependent task keeps running")
		}
		check(store.CompleteTask(db, time.Now)(ctx, first, time.Now(), request))
		time.Sleep(8 * time.Second)
		if body := previewPage(t, view, path); !strings.Contains(body, "Active · 15s") {
			t.Error("prerequisite downtime was counted")
		}
	})
}

func TestDashboardDurationAfterChecklistImport(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		view, db, id, path := translationFixture(t, "# Goal\n## Implementation\n- [x] First\n- [ ] Second\n", nil)
		ctx := t.Context()
		request := json.RawMessage("1")
		check := func(_ json.RawMessage, err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		check(store.EditPlan(db, time.Now)(ctx, "dependency.add", rpc.PlanEdit{SessionID: id, TaskID: 2, Requires: 1}, time.Now(), request, 0))
		check(store.ApprovePlan(db, time.Now)(ctx, rpc.PlanDecisionParams{SessionID: id, Revision: 2}, time.Now(), request))
		check(store.StartTask(db, time.Now)(ctx, rpc.TaskStartParams{SessionID: id, TaskID: 2, Actor: "agent"}, time.Now(), request))
		time.Sleep(8 * time.Second)
		if body := previewPage(t, view, path); !strings.Contains(body, "Active · 8s") {
			t.Error("counted an imported closed prerequisite as a block")
		}
	})
}

func TestDashboardDurationDraftTask(t *testing.T) {
	view, db, id, path := translationFixture(t, "# Goal\n## Task 1 First\n", nil)
	ctx := t.Context()
	request := json.RawMessage("1")
	approve := func(revision int64) {
		t.Helper()
		if _, err := store.ApprovePlan(db, time.Now)(ctx, rpc.PlanDecisionParams{SessionID: id, Revision: revision}, time.Now(), request); err != nil {
			t.Fatal(err)
		}
	}
	approve(1)
	summary := "Added"
	if _, err := store.EditPlan(db, time.Now)(ctx, "task.add", rpc.PlanEdit{SessionID: id, Summary: &summary}, time.Now(), request, 0); err != nil {
		t.Fatal(err)
	}
	draft := strings.Replace(path, "revision=1", "revision=2", 1)
	if body := previewPage(t, view, draft); !strings.Contains(body, "Task 2 Added") || !strings.Contains(body, `data-progress="2" hidden`) {
		t.Error("new task needs an empty target for live updates before draft approval")
	}
	approve(2)
	if body := previewPage(t, view, draft); !strings.Contains(body, `data-progress="2">Open</span>`) {
		t.Error("approved task should show its status at the same target")
	}
}

func TestDashboardDurationBeforeFirstApproval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		view, db, id, path := translationFixture(t, "# Goal\n## Task 1 First\n## Task 2 Second\n### Requires\n- 1\n", nil)
		ctx := t.Context()
		request := json.RawMessage("1")
		check := func(_ json.RawMessage, err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		for _, task := range []int64{1, 2} {
			check(store.StartStep(db, time.Now)(ctx, rpc.StepStartParams{SessionID: id, TaskID: &task, Name: "Research"}, time.Now(), request))
		}
		time.Sleep(5 * time.Second)
		check(store.FinishStep(db, time.Now)(ctx, rpc.StepFinishParams{SessionID: id, StepID: 2, Outcome: "succeeded"}, time.Now(), request))
		report := &rpc.CheckpointReport{Reporter: "tester", Revision: 1, BaseCommit: "base", InitialSnapshot: "start", CheckRefs: []string{}, Environment: map[string]string{}, Blocker: "Wait for input"}
		save := func() int64 {
			t.Helper()
			data, err := store.SetCheckpoint(db, time.Now)(ctx, rpc.CheckpointParams{SessionID: id, Report: report}, time.Now(), request)
			check(data, err)
			var checkpoint rpc.CheckpointResult
			if err := json.Unmarshal(data, &checkpoint); err != nil {
				t.Fatal(err)
			}
			return checkpoint.EventID
		}
		report.IfEventID = save()
		time.Sleep(7 * time.Second)
		check(store.ApprovePlan(db, time.Now)(ctx, rpc.PlanDecisionParams{SessionID: id, Revision: 1}, time.Now(), request))
		time.Sleep(11 * time.Second)
		for _, page := range []string{strings.TrimSuffix(path, "/plan?revision=1"), path} {
			body := previewPage(t, view, page)
			if !strings.Contains(body, ">Blocked · 0s</span>") {
				t.Errorf("%s counted a step blocked by a prerequisite before approval", page)
			}
			if !strings.Contains(body, ">Open · 5s</span>") || liveTasks(body) != 0 {
				t.Errorf("%s resumed a checkpoint-blocked step on approval", page)
			}
		}
		report.Blocker, report.NextAction = "", "Resume"
		save()
		time.Sleep(3 * time.Second)
		if body := previewPage(t, view, path); !strings.Contains(body, ">Open · 8s</span>") || liveTasks(body) != 1 {
			t.Error("expected the clock to resume only after the checkpoint cleared")
		}
	})
}

func TestDashboardDurationRetiredTask(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		view, db, id, path := translationFixture(t, "# Goal\n## Task 1 First\n## Task 5 Other\n", nil)
		ctx := t.Context()
		request := json.RawMessage("1")
		check := func(_ json.RawMessage, err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		task := rpc.TaskStartParams{SessionID: id, TaskID: 5, Actor: "agent"}
		check(store.ApprovePlan(db, time.Now)(ctx, rpc.PlanDecisionParams{SessionID: id, Revision: 1}, time.Now(), request))
		check(store.StartTask(db, time.Now)(ctx, task, time.Now(), request))
		time.Sleep(13 * time.Second)
		check(store.CompleteTask(db, time.Now)(ctx, rpc.TaskChange{TaskStartParams: task}, time.Now(), request))
		const badge = `data-progress="5">Closed · 13s</span>`
		if !strings.Contains(previewPage(t, view, path), badge) {
			t.Fatal("expected a closed task on the first revision")
		}
		check(store.EditPlan(db, time.Now)(ctx, "task.delete", rpc.PlanEdit{SessionID: id, TaskID: 5}, time.Now(), request, 0))
		check(store.ApprovePlan(db, time.Now)(ctx, rpc.PlanDecisionParams{SessionID: id, Revision: 2}, time.Now(), request))
		time.Sleep(time.Hour)
		if !strings.Contains(previewPage(t, view, path), badge) {
			t.Error("retiring task 5 lost its closed time in revision 1")
		}
		for _, page := range []string{strings.TrimSuffix(path, "/plan?revision=1"), strings.Replace(path, "revision=1", "revision=2", 1)} {
			if strings.Contains(previewPage(t, view, page), `data-progress="5"`) {
				t.Errorf("retired task appears in %s", page)
			}
		}
	})
}

func TestDashboardDurationTranslatedPlan(t *testing.T) {
	body := translateDescription(t, "", "Hello world\n\nRead the document", "Привет, мир\n\nЧитайте документ")
	if !strings.Contains(body, `data-progress="1">Open</span>`) {
		t.Error("language switch removed the live progress target")
	}
}

func TestDashboardDurationEarlyReview(t *testing.T) {
	for _, release := range []string{"approval", "reopen", "revision"} {
		t.Run(release, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				view, db, id, path := translationFixture(t, "# Goal\n## Task 9 First\n## Task 2 Later\n", nil)
				ctx := t.Context()
				req := json.RawMessage("1")
				check := func(data json.RawMessage, err error) json.RawMessage {
					t.Helper()
					if err != nil {
						t.Fatal(err)
					}
					return data
				}
				first := rpc.TaskChange{TaskStartParams: rpc.TaskStartParams{SessionID: id, TaskID: 9, Actor: "agent"}, Reason: "Retry"}
				later := rpc.TaskStartParams{SessionID: id, TaskID: 2, Actor: "agent"}
				approve := func(revision int64) {
					check(store.ApprovePlan(db, time.Now)(ctx, rpc.PlanDecisionParams{SessionID: id, Revision: revision}, time.Now(), req))
				}
				review := func(details string) int64 {
					t.Helper()
					params := rpc.ReviewActivityParams{SessionID: id, TaskID: &first.TaskID, Report: json.RawMessage(`{"reporter":"Lin","revision":1,"source_revision":"base","source_digest":"A",` + details + `}`)}
					data := check(store.RecordTaskReview(db, time.Now)(ctx, params, time.Now(), req))
					var result rpc.ReviewActivityResult
					if err := json.Unmarshal(data, &result); err != nil {
						t.Fatal(err)
					}
					return result.EventID
				}
				expect := func(text string, running bool) {
					t.Helper()
					for _, page := range []string{strings.TrimSuffix(path, "/plan?revision=1"), path} {
						body := previewPage(t, view, page)
						if !strings.Contains(body, ">"+text+"</span>") || (liveTasks(body) != 0) != running {
							t.Errorf("%s at %s: expected %q, running=%t", page, time.Now(), text, running)
						}
					}
				}
				approve(1)
				check(store.CompleteTask(db, time.Now)(ctx, first, time.Now(), req))
				check(store.StartTask(db, time.Now)(ctx, later, time.Now(), req))
				time.Sleep(7 * time.Second)
				expect("Active · 7s", true)
				review(`"risk":"Check progress"`)
				time.Sleep(15 * time.Second)
				request := review(`"risk":"Check ordering"`)
				time.Sleep(15 * time.Second)
				expect("Active · 7s", false)
				switch release {
				case "approval":
					pause := rpc.SessionChange{SessionID: id, Actor: "agent", Reason: "Remote check"}
					check(store.PauseSession(db, time.Now)(ctx, pause, time.Now(), req))
					time.Sleep(20 * time.Second)
					check(store.ResumeSession(db, time.Now)(ctx, pause, time.Now(), req))
					time.Sleep(10 * time.Second)
					expect("Active · 7s", false)
					review(fmt.Sprintf(`"request_id":%d,"decision":"approved","findings":[]`, request))
				case "reopen":
					time.Sleep(30 * time.Second)
					check(store.ReopenTask(db, time.Now)(ctx, first, time.Now(), req))
				case "revision":
					review(fmt.Sprintf(`"request_id":%d,"decision":"changes_requested","findings":["Incorrect order"]`, request))
					goal := "Next revision"
					check(store.EditPlan(db, time.Now)(ctx, "plan.edit", rpc.PlanEdit{SessionID: id, Goal: &goal}, time.Now(), req, 0))
					time.Sleep(30 * time.Second)
					expect("Active · 7s", false)
					approve(2)
				}
				time.Sleep(8 * time.Second)
				expect("Active · 15s", true)
				check(store.CompleteTask(db, time.Now)(ctx, rpc.TaskChange{TaskStartParams: later}, time.Now(), req))
				expect("Closed · 15s", false)
			})
		})
	}
}

func TestSessionDuration(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		view, db, id, path := translationFixture(t, "# Goal\n## Task 1 First\n## Task 2 Other\n", nil)
		ctx := t.Context()
		req := json.RawMessage("1")
		check := func(_ json.RawMessage, err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		expect := func(text string, running bool) {
			t.Helper()
			for _, target := range []string{"http://127.0.0.1:1234/dashboard/", strings.TrimSuffix(path, "/plan?revision=1")} {
				body := previewPage(t, view, target)
				clock := regexp.MustCompile(`<span data-work-time[^>]*>[^<]*</span>`).FindString(body)
				if text == "" && clock != "" || text != "" && !strings.HasSuffix(clock, ">"+text+"</span>") || strings.Contains(clock, "data-since=") != running {
					t.Fatalf("%s: expected %q, running=%t, got %q", target, text, running, clock)
				}
			}
		}
		first := rpc.TaskChange{TaskStartParams: rpc.TaskStartParams{SessionID: id, TaskID: 1, Actor: "agent"}, Reason: "Hold"}
		other := rpc.TaskChange{TaskStartParams: rpc.TaskStartParams{SessionID: id, TaskID: 2, Actor: "agent"}, Reason: "Hold"}
		session := rpc.SessionChange{SessionID: id, Actor: "agent", Reason: "Hold"}
		expect("", false)
		check(store.ApprovePlan(db, time.Now)(ctx, rpc.PlanDecisionParams{SessionID: id, Revision: 1}, time.Now(), req))
		expect("0s", false)
		check(store.StartTask(db, time.Now)(ctx, first.TaskStartParams, time.Now(), req))
		time.Sleep(30 * time.Second)
		check(store.StartTask(db, time.Now)(ctx, other.TaskStartParams, time.Now(), req))
		time.Sleep(15 * time.Second)
		check(store.BlockTask(db, time.Now)(ctx, other, time.Now(), req))
		time.Sleep(15 * time.Second)
		expect("1m 00s", true)
		check(store.UnblockTask(db, time.Now)(ctx, other, time.Now(), req))
		check(store.CompleteTask(db, time.Now)(ctx, other, time.Now(), req))
		time.Sleep(30 * time.Second)
		expect("1m 30s", true)
		check(store.PauseSession(db, time.Now)(ctx, session, time.Now(), req))
		time.Sleep(5 * time.Minute)
		expect("", false)
		check(store.ResumeSession(db, time.Now)(ctx, session, time.Now(), req))
		time.Sleep(30 * time.Second)
		check(store.CompleteTask(db, time.Now)(ctx, first, time.Now(), req))
		time.Sleep(time.Hour)
		expect("2m 00s", false)
		check(store.DraftPlan(db, time.Now)(ctx, id, time.Now(), req))
		expect("", false)
		check(store.DiscardPlan(db, time.Now)(ctx, rpc.PlanDecisionParams{SessionID: id, Revision: 2}, time.Now(), req))
		expect("2m 00s", false)
		check(store.StartStep(db, time.Now)(ctx, rpc.StepStartParams{SessionID: id, Name: "Retry"}, time.Now(), req))
		time.Sleep(120*time.Hour + 2*time.Second)
		expect("120h 02m 02s", true)
		check(store.FinishStep(db, time.Now)(ctx, rpc.StepFinishParams{SessionID: id, StepID: 3, Outcome: "failed"}, time.Now(), req))
		time.Sleep(time.Minute)
		check(store.RecordCheck(db, time.Now)(ctx, rpc.CheckParams{SessionID: id, Report: rpc.CheckReport{CheckSummary: rpc.CheckSummary{Name: "Smoke", Outcome: "passed", Reporter: "tester", FinishedAt: time.Now().Format(time.RFC3339)}, Revision: 1, StartedAt: time.Now().Add(-3 * time.Second).Format(time.RFC3339)}}, time.Now(), req))
		expect("120h 02m 05s", false)
		review := &rpc.ReviewReport{Decision: "approved", Findings: []string{}, Revision: 1, Reporter: "reviewer"}
		check(store.RecordReview(db, time.Now)(ctx, rpc.ReviewParams{SessionID: id, Report: review}, time.Now(), req))
		check(store.FinishSession(db, time.Now)(ctx, session, time.Now(), req))
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		reopened, err := store.Open(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer reopened.Close()
		view, err = dashboard.New("127.0.0.1:1234", reopened, make(chan struct{}))
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Hour)
		expect("120h 02m 05s", false)
	})
}

func TestSessionDurationCorrections(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		view, db, id, path := translationFixture(t, "# Goal\n## Task 1 First\n", nil)
		ctx := t.Context()
		req := json.RawMessage("1")
		check := func(data json.RawMessage, err error) json.RawMessage {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
			return data
		}
		expect := func(text string) {
			t.Helper()
			for _, target := range []string{"http://127.0.0.1:1234/dashboard/", strings.TrimSuffix(path, "/plan?revision=1")} {
				body := previewPage(t, view, target)
				if !strings.Contains(body, "<span data-work-time>"+text+"</span>") {
					t.Fatalf("%s: expected stopped session clock %q", target, text)
				}
			}
			if !strings.Contains(previewPage(t, view, path), ">Closed · 10s</span>") {
				t.Fatal("corrections changed task duration")
			}
		}
		check(store.ApprovePlan(db, time.Now)(ctx, rpc.PlanDecisionParams{SessionID: id, Revision: 1}, time.Now(), req))
		task := rpc.TaskStartParams{SessionID: id, TaskID: 1, Actor: "agent"}
		session := rpc.SessionChange{SessionID: id, Actor: "agent", Reason: "Hold"}
		start := time.Now()
		check(store.StartTask(db, time.Now)(ctx, task, time.Now(), req))
		time.Sleep(10 * time.Second)
		check(store.CompleteTask(db, time.Now)(ctx, rpc.TaskChange{TaskStartParams: task}, time.Now(), req))
		base, digest := "base", "A"
		review := &rpc.ReviewReport{SourceRevision: &base, SourceDigest: &digest, Decision: "changes_requested", Findings: []string{"Fix"}, Revision: 1, Reporter: "reviewer"}
		var decision rpc.ReviewResult
		if err := json.Unmarshal(check(store.RecordReview(db, time.Now)(ctx, rpc.ReviewParams{SessionID: id, Report: review}, time.Now(), req)), &decision); err != nil {
			t.Fatal(err)
		}
		batch := json.RawMessage(fmt.Sprintf(`{"reporter":"lead","revision":1,"review_id":%d,"corrections":[{"finding":1,"location":"reader.go","trigger":"Resize","check":"Smoke"}]}`, decision.EventID))
		check(store.AddCorrections(db, time.Now)(ctx, rpc.ReviewActivityParams{SessionID: id, Report: batch}, time.Now(), req))
		expect("10s")
		time.Sleep(2 * time.Second)
		check(store.PauseSession(db, time.Now)(ctx, session, time.Now(), req))
		time.Sleep(3 * time.Second)
		check(store.ResumeSession(db, time.Now)(ctx, session, time.Now(), req))
		attempt := func(offset time.Duration, outcome string) {
			report := json.RawMessage(fmt.Sprintf(`{"reporter":"tester","revision":1,"review_id":%d,"finding":1,"name":"Smoke","outcome":"%s","started_at":"%s","finished_at":"%s","source_revision":"base","source_digest":"A"}`, decision.EventID, outcome, start.Add(offset).Format(time.RFC3339Nano), time.Now().Format(time.RFC3339Nano)))
			check(store.CheckCorrection(db, time.Now)(ctx, rpc.ReviewActivityParams{SessionID: id, Report: report}, time.Now(), req))
		}
		time.Sleep(10 * time.Second)
		attempt(8*time.Second, "failed")
		expect("22s")
		time.Sleep(3 * time.Second)
		attempt(20*time.Second, "passed")
		expect("25s")
		review.Decision, review.Findings = "approved", []string{}
		check(store.RecordReview(db, time.Now)(ctx, rpc.ReviewParams{SessionID: id, Report: review}, time.Now(), req))
		check(store.FinishSession(db, time.Now)(ctx, session, time.Now(), req))
		time.Sleep(time.Hour)
		expect("25s")
	})
}
