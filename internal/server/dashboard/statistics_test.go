package dashboard_test

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

func TestStatisticsAccess(t *testing.T) {
	view, _, _, path := translationFixture(t, "# Goal\n## Task 1 First\n", nil)
	session := strings.TrimSuffix(path, "/plan?revision=1")
	stats := session + "/stats"
	for _, query := range []string{"?page=0", "?page=-1", "?page=1&page=2", "?page=1.5", "?stage=", "?stage=wrong", "?stage=transfer&stage=corrections", "?task=1", "?page=1;stage=transfer"} {
		w := httptest.NewRecorder()
		view.ServeHTTP(w, httptest.NewRequest("GET", stats+query, nil))
		if w.Code != 400 {
			t.Error(query, w.Code)
		}
	}
	for _, tc := range []struct {
		method, url string
		want        int
	}{{"GET", strings.Replace(stats, "/session/", "/session/invalid/", 1), 400}, {"GET", "http://127.0.0.1:1234/dashboard/session/51a935b3-1f24-4832-92e4-712ce2504917/stats", 404}, {"POST", stats, 405}, {"GET", stats + "?page=99&stage=unclassified", 200}} {
		w := httptest.NewRecorder()
		view.ServeHTTP(w, httptest.NewRequest(tc.method, tc.url, nil))
		if w.Code != tc.want {
			t.Error(tc, w.Code)
		}
	}
	req := httptest.NewRequest("GET", stats, nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	w := httptest.NewRecorder()
	view.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
}

func TestStatisticsClock(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		view, db, id, path := translationFixture(t, "# Goal\n## Task 1 First\n## Task 2 Other\n", nil)
		session := strings.TrimSuffix(path, "/plan?revision=1")
		stats := session + "/stats"
		ctx := t.Context()
		req := json.RawMessage("1")
		call := func(raw json.RawMessage, err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		expect := func(url string, parts ...string) {
			t.Helper()
			body := previewPage(t, view, url)
			for _, s := range parts {
				if !strings.Contains(body, s) {
					t.Fatalf("missing %q in %s", s, url)
				}
			}
			if strings.Contains(body, "PRIVATE") {
				t.Fatal("private body in statistics")
			}
		}
		expect(session, `id="statistics-link"`, `/stats">Statistics`)
		expect(stats, "Active work", "unknown", "Back to Session")
		call(store.ApprovePlan(db, time.Now)(ctx, rpc.PlanDecisionParams{SessionID: id, Revision: 1}, time.Now(), req))
		first := rpc.TaskChange{TaskStartParams: rpc.TaskStartParams{SessionID: id, TaskID: 1, Actor: "Ada"}}
		second := rpc.TaskChange{TaskStartParams: rpc.TaskStartParams{SessionID: id, TaskID: 2, Actor: "Bea"}}
		start := time.Now()
		call(store.StartTask(db, time.Now)(ctx, first.TaskStartParams, time.Now(), req))
		time.Sleep(4 * time.Second)
		notes := "PRIVATE"
		call(store.RecordCheck(db, time.Now)(ctx, rpc.CheckParams{SessionID: id, TaskID: &first.TaskID, Report: rpc.CheckReport{CheckSummary: rpc.CheckSummary{Name: "Smoke", Outcome: "failed", Reporter: "tester", FinishedAt: time.Now().Format(time.RFC3339Nano)}, Revision: 1, StartedAt: start.Add(2 * time.Second).Format(time.RFC3339Nano), Notes: &notes}}, time.Now(), req))
		time.Sleep(3 * time.Second)
		call(store.StartTask(db, time.Now)(ctx, second.TaskStartParams, time.Now(), req))
		time.Sleep(3 * time.Second)
		call(store.CompleteTask(db, time.Now)(ctx, first, time.Now(), req))
		time.Sleep(2 * time.Second)
		expect(stats, `id="stats-active" data-us="12000000"`, time.Now().UTC().Format(time.RFC3339Nano))
		call(store.FinishStep(db, time.Now)(ctx, rpc.StepFinishParams{SessionID: id, StepID: 3, Outcome: "interrupted"}, time.Now(), req))
		hold := rpc.SessionChange{SessionID: id, Actor: "Ada", Reason: "Hold"}
		call(store.PauseSession(db, time.Now)(ctx, hold, time.Now(), req))
		time.Sleep(10 * time.Second)
		call(store.ResumeSession(db, time.Now)(ctx, hold, time.Now(), req))
		call(store.StartTask(db, time.Now)(ctx, second.TaskStartParams, time.Now(), req))
		time.Sleep(8 * time.Second)
		call(store.CompleteTask(db, time.Now)(ctx, second, time.Now(), req))
		expect(session, ">20s</span>")
		expect(stats, `id="stats-wall" data-us="30000000"`, `id="stats-active" data-us="20000000"`, `data-us="10000000"`, "Shared time subtracted", "non-additive", "Focused checks", "Observed end", "Retry of", "CLI activity")
		expect(stats+"?stage=focused_checks", "failed", "/activity?at=", "#event-", "/activity?view=steps&amp;at=2#step-2")
	})
}
