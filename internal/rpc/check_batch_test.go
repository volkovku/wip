package rpc_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

const batchItem = `{"reporter":"Ada","name":"Build","outcome":"passed","started_at":"2026-12-27T09:00:00Z","finished_at":"2026-12-27T09:00:08Z"}`
const batchPrefix = `{"session_id":"` + stepSession + `","report":{"key":"secret","revision":1,"source_revision":"base","source_digest":"B","reports":[`

func TestCheckBatchConcurrentRecovery(t *testing.T) {
	t.Parallel()
	initial, db := stepServer(t, time.Now)
	doc := strings.Replace(planThree, "## Task 3", `## Checks\n- Build\n- Race\n## Task 3`, 1)
	project := strings.Repeat("p", 512)
	if _, err := db.Exec("INSERT INTO projects VALUES (?); UPDATE sessions SET project_id=?", project, project); err != nil {
		t.Fatal(err)
	}
	expectDoneCall(t, initial, "plan.import", doc, `"revision":1`)
	expectDoneCall(t, initial, "plan.approve", `{"session_id":"`+stepSession+`","revision":1}`, `"approved"`)
	expectDoneCall(t, initial, "checkpoint.set", checkpointB, `"event_id":`)
	server := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{RecordCheckBatch: store.RecordCheckBatch(db, time.Now), TrackQuery: store.TrackQuery(db, time.Now), History: store.History(db)})
	params := batchPrefix + batchItem + "," + strings.Replace(batchItem, "Build", "Race", 1) + "]}}"
	history := func() string { return sendStep(server, "session.history", querySession).Body.String() }
	before := history()
	oversize := httptest.NewRecorder()
	server.ServeHTTP(oversize, signed(`{"jsonrpc":"2.0","id":"`+strings.Repeat("a", 8<<20-len(params)-len(`{"jsonrpc":"2.0","id":"","method":"check.batch","params":}`))+`","method":"check.batch","params":`+params+`}`))
	if oversize.Code != http.StatusRequestEntityTooLarge || history() != before {
		t.Fatal("oversized reply changed workflow", oversize.Code)
	}
	if _, err := db.Exec(`CREATE TRIGGER reject_second BEFORE INSERT ON check_reports WHEN NEW.name_key='Race' BEGIN SELECT RAISE(ABORT,'failure'); END`); err != nil {
		t.Fatal(err)
	}
	if got := sendStep(server, "check.batch", params).Body.String(); !hasErrorCode(got, rpc.CodeInternalError) || history() != before {
		t.Fatal(got)
	}
	if _, err := db.Exec("DROP TRIGGER reject_second"); err != nil {
		t.Fatal(err)
	}
	calls := make(chan string, 2)
	for range 2 {
		go func() { calls <- sendStep(server, "check.batch", params).Body.String() }()
	}
	a, b := <-calls, <-calls
	if a != b || !strings.Contains(a, `"items":`) || strings.Count(history(), `"kind":"session-verify"`) != 2 {
		t.Fatal(a, b)
	}
	duplicate := strings.Replace(params, `"name":"Race"`, `"name":"private","name":"Race"`, 1)
	if got := sendStep(server, "check.batch", duplicate).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) || !strings.Contains(got, "item 2") || strings.Contains(got, "private") {
		t.Fatal(got)
	}
	if got := sendStep(server, "check.batch", strings.Replace(params, "Ada", "Ben", 1)).Body.String(); !hasErrorCode(got, rpc.CodeBatchConflict) || strings.Contains(got, "secret") {
		t.Fatal(got)
	}
	log := trackedCalls(t, server, querySession)
	defer func() {
		preview, err := store.SessionDeletion(t.Context(), db, stepSession, "")
		if err != nil {
			t.Fatal(err)
		}
		deleted, err := store.SessionDeletion(t.Context(), db, stepSession, preview.Confirmation)
		if err != nil || !deleted.Deleted {
			t.Fatal(deleted, err)
		}
		if got := sendStep(server, "check.batch", params).Body.String(); !hasErrorCode(got, rpc.CodeSessionNotFound) {
			t.Fatal(got)
		}
	}()
	if log.Work.ByCommand["check-batch"] != 6 || log.Work.ByOutcome["failed"] != 2 || log.Work.ByOutcome["rejected"] != 2 {
		t.Fatal(log)
	}
}

func TestCheckBatchLimit(t *testing.T) {
	t.Parallel()
	initial, db := stepServer(t, time.Now)
	var list strings.Builder
	var reports []string
	for i := range 64 {
		name := fmt.Sprintf("Check %d", i)
		fmt.Fprintf(&list, `- %s\n`, name)
		reports = append(reports, strings.Replace(batchItem, "Build", name, 1))
	}
	doc := strings.Replace(planThree, "## Task 3", `## Checks\n`+list.String()+"## Task 3", 1)
	expectDoneCall(t, initial, "plan.import", doc, `"revision":1`)
	expectDoneCall(t, initial, "plan.approve", `{"session_id":"`+stepSession+`","revision":1}`, `"approved"`)
	expectDoneCall(t, initial, "checkpoint.set", checkpointB, `"event_id":`)
	server := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{RecordCheckBatch: store.RecordCheckBatch(db, time.Now), TrackQuery: store.TrackQuery(db, time.Now)})
	call := func(items string) string {
		return sendStep(server, "check.batch", batchPrefix+items+"]}}").Body.String()
	}
	raw := strings.Join(reports, ",")
	if got := call(raw + "," + batchItem); !hasErrorCode(got, rpc.CodeInvalidParams) {
		t.Fatal(got)
	}
	if got := call(raw); strings.Count(got, `"event_id":`) != 64 || len(got) > 16<<10 {
		t.Fatal(got)
	}
}

func TestCheckBatchResultLimit(t *testing.T) {
	t.Parallel()
	// A single task report follows the import, approval and checkpoint events.
	// Fill the project ID to the requested byte count inside the result only.
	const result = `{"session_id":"` + stepSession + `","project_id":"","revision":1,"task_id":3,"version":4,"items":[{"position":1,"event_id":4,"step_id":1,"outcome":"passed"}]}`
	const params = `{"session_id":"` + stepSession + `","task_id":3,"if_version":3,"report":{"key":"first","revision":1,"source_revision":"base","source_digest":"B","reports":[` + batchItem + `]}}`
	for _, size := range []int{16384, 16385} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			now := time.UnixMicro(stepEpoch)
			clock := func() time.Time { return now }
			initial, db := stepServer(t, clock)
			project := strings.Repeat("p", size-len(result))
			if _, err := db.Exec("INSERT INTO projects VALUES (?); UPDATE sessions SET project_id=?", project, project); err != nil {
				t.Fatal(err)
			}
			doc := strings.Replace(planThree, "## Task 4", `### Checks\n- Build\n## Task 4`, 1)
			expectDoneCall(t, initial, "plan.import", doc, `"revision":1`)
			expectDoneCall(t, initial, "plan.approve", decisionOne, `"approved"`)
			expectDoneCall(t, initial, "checkpoint.set", strings.Replace(checkpointB, `"check_refs"`, `"task_id":3,"task_snapshot":"/missing/start","check_refs"`, 1), `"event_id":3`)
			server := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{RecordCheckBatch: store.RecordCheckBatch(db, clock), TrackQuery: store.TrackQuery(db, clock), History: store.History(db)})
			history := func() string { return sendStep(server, "session.history", querySession).Body.String() }
			before := history()
			status := sendStep(initial, "session.status", querySession).Body.String()
			expectDoneCall(t, initial, "task.show", claimThree, `"version":3`)
			now = now.Add(time.Hour)
			reply := sendStep(server, "check.batch", params).Body.String()
			if size == 16384 {
				var envelope struct{ Result json.RawMessage }
				if err := json.Unmarshal([]byte(reply), &envelope); err != nil || len(envelope.Result) != size || string(envelope.Result) != strings.Replace(result, `"project_id":""`, `"project_id":"`+project+`"`, 1) {
					t.Fatalf("result size %d, error %v", len(envelope.Result), err)
				}
				committed := history()
				if replay := sendStep(server, "check.batch", params).Body.String(); replay != reply || history() != committed || strings.Count(committed, `"kind":"task-check"`) != 1 {
					t.Fatal("replay changed evidence or IDs")
				}
				return
			}
			if !hasErrorCode(reply, rpc.CodeInvalidParams) || history() != before || sendStep(initial, "session.status", querySession).Body.String() != status {
				t.Fatal("oversized result changed workflow or activity")
			}
			expectDoneCall(t, initial, "task.show", claimThree, `"version":3`)
			log := trackedCalls(t, server, querySession)
			if log.Work.ByCommand["check-batch"] != 1 || log.Work.ByOutcome["rejected"] != 1 {
				t.Fatal(log)
			}
			// Reusing the key with a changed report must reach the size guard again.
			// A retained binding would produce a conflict before that guard.
			if got := sendStep(server, "check.batch", strings.Replace(params, "Ada", "Lin", 1)).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
				t.Fatal(got)
			}
			expectDoneCall(t, initial, "step.start", openThree, `"step_id":1`)
		})
	}
}

func TestCheckBatchClientReplies(t *testing.T) {
	t.Parallel()
	const reply = `{"session_id":"` + stepSession + `","project_id":"ader","revision":1,"items":[{"position":1,"event_id":3,"step_id":1,"outcome":"passed"}]}`
	batch, err := rpc.ParseCheckBatch([]byte(strings.SplitN(batchPrefix, `"report":`, 2)[1] + batchItem + "]}"))
	if err != nil {
		t.Fatal(err)
	}
	params := rpc.CheckBatchParams{SessionID: stepSession, Report: batch}
	for _, bad := range []string{strings.Replace(reply, "passed", "failed", 1), strings.Replace(reply, `"position":1`, `"position":2`, 1), strings.Replace(reply, `"event_id":3`, `"event_id":0`, 1), strings.Replace(reply, `"step_id":1`, `"step_id":null`, 1), strings.Replace(reply, `"revision":1`, `"revision":2`, 1), strings.Replace(reply, `"revision":1`, `"revision":1,"task_id":null`, 1), strings.TrimSuffix(reply, "}") + strings.Repeat(" ", 16<<10) + "}"} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req struct {
				ID json.RawMessage `json:"id"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Error(err)
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":%s}`, req.ID, bad)
		}))
		_, err := rpc.SubmitCheckBatch(t.Context(), server.URL, credential, params)
		server.Close()
		if err == nil {
			t.Fatal("accepted malformed reply")
		}
	}
}
