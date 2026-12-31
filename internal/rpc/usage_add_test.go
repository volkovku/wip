package rpc_test

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

const sample = `{"actor":"tdd","worker_id":"worker-a","sample_id":"request-42","revision":1,"task_id":3,"step_id":1,"observed_at":"2026-01-02T10:00:00Z","input_tokens":386008,"cached_input_tokens":13184,"output_tokens":37}`

func usageParams(report string) string {
	return `{"session_id":"` + stepSession + `","report":` + report + `}`
}

func TestUsageIngestion(t *testing.T) {
	now := time.UnixMicro(stepEpoch)
	server, db := stepServer(t, func() time.Time { return now })
	call := func(method, params string, parts ...string) string {
		t.Helper()
		return expectDoneCall(t, server, method, params, parts...)
	}
	call("plan.import", planThree, `"revision":1`)
	call("plan.approve", decisionOne, `"approved"`)
	call("task.start", claimThree, `"step_id":1`)
	now = now.Add(10 * time.Second)
	history := call("session.history", querySession)
	status := call("session.status", querySession)
	task := call("task.show", claimThree)
	add := func(report, part string) { t.Helper(); call("usage.add", usageParams(report), part) }
	add(sample, `"replayed":false`)
	equivalent := strings.NewReplacer(`"task_id":3,`, "", "10:00:00Z", "12:00:00.000000+02:00", `"actor":"tdd"`, `"stage":"unclassified","actor":"tdd"`).Replace(sample)
	add(equivalent, `"replayed":true`)
	add(strings.Replace(sample, "worker-a", "worker-b", 1), `"replayed":false`)
	reject := func(report string, code int) {
		t.Helper()
		if got := call("usage.add", usageParams(report)); !hasErrorCode(got, code) {
			t.Fatalf("expected %d in %s", code, got)
		}
	}
	reject(strings.Replace(sample, "386008", "386009", 1), rpc.CodeUsageConflict)
	other := strings.Replace(sample, "request-42", "request-43", 1)
	for _, bad := range []string{
		strings.Replace(other, `"task_id":3`, `"task_id":4`, 1),
		strings.Replace(other, `"task_id":3`, `"task_id":0`, 1),
		strings.Replace(other, `"step_id":1`, `"step_id":-2`, 1),
		strings.Replace(other, `"revision":1`, `"revision":null`, 1),
		strings.Replace(other, `"actor":"tdd"`, `"actor":"a/b"`, 1),
		strings.Replace(other, "worker-a", strings.Repeat("x", 65), 1),
		strings.Replace(other, "request-43", "https://example.invalid", 1),
		strings.Replace(other, "10:00:00Z", "10:00:00.1234567Z", 1),
		strings.Replace(other, "10:00:00Z", "10:00:00+24:00", 1),
		strings.Replace(other, "386008", "386008.0", 1),
		strings.Replace(other, "386008", "-1", 1),
		strings.Replace(other, "386008", "1000000001", 1),
		strings.Replace(other, "13184", "386009", 1),
		strings.Replace(other, "13184", "null", 1),
		strings.Replace(other, "37", "1e3", 1),
		strings.Replace(other, `"input_tokens":386008,`, "", 1),
		strings.Replace(other, `"output_tokens":37`, `"output_tokens":37,"reason":"missing_counters"`, 1),
		strings.TrimSuffix(other, "}") + `,"sample_id":"request-43"}`,
		strings.TrimSuffix(other, "}") + `,"text":"private-token"}`,
		strings.TrimSuffix(other, "}") + `,"stage":"other"}`,
		strings.TrimSuffix(other, "}") + `,"reason":""}`,
	} {
		reject(bad, rpc.CodeInvalidParams)
	}
	reject(strings.Replace(other, `"step_id":1`, `"step_id":2`, 1), rpc.CodeStepNotFound)
	reject(strings.Replace(other, `"revision":1`, `"revision":2`, 1), rpc.CodeStaleRevision)
	reject(strings.Replace(other, `"task_id":3,"step_id":1`, `"task_id":7`, 1), rpc.CodeTaskNotFound)
	exact := strings.Replace(other, "386008", "1000000000", 1)
	exact = strings.Replace(exact, "13184", "1000000000", 1)
	exact = strings.Replace(exact, "37", "1000000000", 1)
	exact = strings.Replace(exact, "worker-a", strings.Repeat("x", 64), 1)
	exact = "{" + strings.Repeat(" ", 4096-len(exact)) + exact[1:]
	reject("{ "+exact[1:], rpc.CodeInvalidParams)
	add(exact, `"replayed":false`)
	if history != call("session.history", querySession) || status != call("session.status", querySession) || task != call("task.show", claimThree) {
		t.Fatal("usage changed workflow")
	}
	log := trackedCalls(t, server, querySession)
	raw, _ := json.Marshal(log)
	for _, secret := range []string{"private-token", "worker-a", "request-42", "386008", "example.invalid"} {
		if strings.Contains(string(raw), secret) {
			t.Fatal(string(raw))
		}
	}
	var count int
	for _, row := range log.Rows {
		if row.Command == "usage-add" && row.Outcome == "succeeded" {
			count++
			if row.TaskID == nil || *row.TaskID != 3 || row.StepID == nil || *row.StepID != 1 || row.Actor != "tdd" || row.ResponseBytes == nil {
				t.Fatal(row)
			}
		}
	}
	if count != 4 {
		t.Fatal(count)
	}
	preview, err := store.SessionDeletion(t.Context(), db, stepSession, "")
	if err != nil {
		t.Fatal(err)
	}
	if deleted, err := store.SessionDeletion(t.Context(), db, stepSession, preview.Confirmation); err != nil || !deleted.Deleted {
		t.Fatal(deleted, err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestUsageConcurrentReplay(t *testing.T) {
	dir := t.TempDir()
	server, db := stepServerIn(t, time.Now, nil, dir)
	expectDoneCall(t, server, "plan.import", planThree, `"revision":1`)
	expectDoneCall(t, server, "plan.approve", decisionOne, `"approved"`)
	expectDoneCall(t, server, "task.start", claimThree, `"step_id":1`)
	var wg sync.WaitGroup
	replies := make(chan string, 12)
	for range cap(replies) {
		wg.Go(func() { replies <- sendStep(server, "usage.add", usageParams(sample)).Body.String() })
	}
	wg.Wait()
	close(replies)
	var stored int
	for got := range replies {
		if strings.Contains(got, `"replayed":false`) {
			stored++
		} else if !strings.Contains(got, `"replayed":true`) {
			t.Fatal(got)
		}
	}
	if stored != 1 {
		t.Fatal(stored)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := store.OpenIn(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	server = rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{TrackQuery: store.TrackQuery(db, time.Now), AddUsage: store.AddUsage(db, time.Now)})
	expectDoneCall(t, server, "usage.add", usageParams(sample), `"replayed":true`)
}

func TestUsageRollback(t *testing.T) {
	server, db := stepServer(t, time.Now)
	expectDoneCall(t, server, "plan.import", planThree, `"revision":1`)
	expectDoneCall(t, server, "plan.approve", decisionOne, `"approved"`)
	expectDoneCall(t, server, "task.start", claimThree, `"step_id":1`)
	if _, err := db.Exec(`CREATE TRIGGER fail_usage BEFORE UPDATE ON command_invocations WHEN NEW.command='usage-add' AND NEW.outcome='succeeded' BEGIN SELECT RAISE(ABORT,'fail'); END`); err != nil {
		t.Fatal(err)
	}
	if got := sendStep(server, "usage.add", usageParams(sample)).Body.String(); !hasErrorCode(got, rpc.CodeInternalError) {
		t.Fatal(got)
	}
	if _, err := db.Exec("DROP TRIGGER fail_usage"); err != nil {
		t.Fatal(err)
	}
	expectDoneCall(t, server, "usage.add", usageParams(sample), `"replayed":false`)
}

func TestUsageFinishRace(t *testing.T) {
	server, db := stepServer(t, time.Now)
	expectDoneCall(t, server, "plan.import", planThree, `"revision":1`)
	expectDoneCall(t, server, "plan.approve", decisionOne, `"approved"`)
	expectDoneCall(t, server, "task.done", claimThree, `"version":`)
	expectDoneCall(t, server, "task.done", strings.Replace(claimThree, ":3", ":4", 1), `"version":`)
	server = rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{TrackQuery: store.TrackQuery(db, time.Now), AddUsage: store.AddUsage(db, time.Now), FinishSession: store.FinishSession(db, time.Now), RecordReview: store.RecordReview(db, time.Now)})
	expectDoneCall(t, server, "session.review", usageParams(`{"reporter":"Lin","revision":1,"decision":"approved","findings":[]}`), `"approved"`)
	closed := strings.Replace(sample, `"step_id":1,`, "", 1)
	expectDoneCall(t, server, "usage.add", usageParams(closed), `"replayed":false`)
	done := make(chan string, 1)
	go func() { done <- sendStep(server, "session.finish", querySession).Body.String() }()
	other := strings.Replace(closed, "request-42", "request-43", 1)
	got := sendStep(server, "usage.add", usageParams(other)).Body.String()
	if finish := <-done; !strings.Contains(finish, `"result"`) {
		t.Fatal(finish)
	}
	expectDoneCall(t, server, "usage.add", usageParams(closed), `"replayed":true`)
	replay := sendStep(server, "usage.add", usageParams(other)).Body.String()
	if strings.Contains(got, `"replayed":false`) {
		if !strings.Contains(replay, `"replayed":true`) {
			t.Fatal(replay)
		}
	} else if !hasErrorCode(got, rpc.CodeScopeClosed) || !hasErrorCode(replay, rpc.CodeScopeClosed) {
		t.Fatal(got, replay)
	}
}

func TestUsageConflictBeforeScope(t *testing.T) {
	server, _ := stepServer(t, time.Now)
	expectDoneCall(t, server, "plan.import", planThree, `"revision":1`)
	expectDoneCall(t, server, "plan.approve", decisionOne, `"approved"`)
	expectDoneCall(t, server, "task.start", claimThree, `"step_id":1`)
	expectDoneCall(t, server, "usage.add", usageParams(sample), `"replayed":false`)
	for _, changed := range []string{
		strings.Replace(sample, `"task_id":3`, `"task_id":4`, 1),
		strings.Replace(sample, `"step_id":1`, `"step_id":98`, 1),
		strings.Replace(sample, `"revision":1`, `"revision":2`, 1),
	} {
		if got := sendStep(server, "usage.add", usageParams(changed)).Body.String(); !hasErrorCode(got, rpc.CodeUsageConflict) {
			t.Fatal(got)
		}
	}
}

func TestUsageOversizedReply(t *testing.T) {
	server, db := stepServer(t, time.Now)
	expectDoneCall(t, server, "plan.import", planThree, `"revision":1`)
	expectDoneCall(t, server, "plan.approve", decisionOne, `"approved"`)
	expectDoneCall(t, server, "task.start", claimThree, `"step_id":1`)
	if _, err := db.Exec("INSERT INTO projects VALUES (?); UPDATE sessions SET project_id=? WHERE project_id='ader'", strings.Repeat("x", 1024), strings.Repeat("x", 1024)); err != nil {
		t.Fatal(err)
	}
	const prefix = `{"jsonrpc":"2.0","id":"`
	suffix := `","method":"usage.add","params":` + usageParams(sample) + "}"
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, signed(prefix+strings.Repeat("x", (8<<20)-len(prefix)-len(suffix))+suffix))
	if rec.Code != 413 {
		t.Fatal(rec.Code)
	}
	expectDoneCall(t, server, "usage.add", usageParams(sample), `"replayed":false`)
}
