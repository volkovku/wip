package rpc_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

func TestHistoryResponseTooLarge(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "RPC response exceeds 8 MiB", http.StatusRequestEntityTooLarge)
	}))
	defer server.Close()
	if _, err := rpc.GetHistory(t.Context(), server.URL, credential, rpc.HistoryParams{SessionID: stepSession}); err == nil || !strings.Contains(err.Error(), "exceeds 8 MiB") {
		t.Fatal(err)
	}
}
func TestQueryLimits(t *testing.T) {
	t.Parallel()
	writes, db := stepServer(t, time.Now)
	handler := queryServer(db)
	if got := sendStep(writes, "plan.import", planThree).Body.String(); !strings.Contains(got, `"revision":1`) {
		t.Fatal(got)
	}
	const limit = 8 << 20
	const prefix = `{"jsonrpc":"2.0","id":"`
	padding := strings.Repeat("x", limit)
	for _, method := range []string{"session.status", "session.next", "task.list", "task.show"} {
		params := querySession
		if method == "task.show" {
			params = claimThree
		}
		reply := sendStep(handler, method, params)
		if reply.Code != 200 {
			t.Fatal(reply.Code)
		}
		var payload struct{ Result json.RawMessage }
		if err := json.Unmarshal(reply.Body.Bytes(), &payload); err != nil || len(payload.Result) == 0 {
			t.Fatal(reply.Body.String())
		}
		size := limit
		if method == "session.status" {
			var status map[string]json.RawMessage
			if err := json.Unmarshal(payload.Result, &status); err != nil || status["workflow"] == nil {
				t.Fatal(reply.Body.String())
			}
			size += 49 + len(`,"workflow":`) + len(status["workflow"])
		}
		for extra := range 2 {
			request := prefix + padding[:size-reply.Body.Len()-1+extra] + `","method":"` + method + `","params":` + params + `}`
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, signed(request))
			if extra == 0 && (rec.Code != 200 || rec.Body.Len() != size) || extra == 1 && rec.Code != 413 {
				t.Fatalf("%s %d: %d %d", method, extra, rec.Code, rec.Body.Len())
			}
			var outcome string
			var bytes *int
			if err := db.QueryRow("SELECT outcome,response_bytes FROM command_invocations ORDER BY invocation_id DESC LIMIT 1").Scan(&outcome, &bytes); err != nil {
				t.Fatal(err)
			}
			if extra == 0 && (outcome != "succeeded" || bytes == nil || *bytes != len(payload.Result)) || extra == 1 && outcome != "failed" {
				t.Fatal(method, outcome, bytes)
			}
		}
	}
}

func TestQuerySelectors(t *testing.T) {
	const other = "51a935b3-1f24-4832-92e4-712ce2504918"
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			ID     json.RawMessage
			Method string
			Params json.RawMessage
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
		}
		n := calls.Add(1)
		session := stepSession
		if n%2 == 0 {
			session = other
		}
		if request.Method != "task.show" || string(request.Params) != `{"session_id":"`+session+`","task_id":3}` {
			t.Error(request)
		}
		if n == 5 {
			return
		}
		result := `{"session_id":"` + session + `","project_id":"ader","revision":1,"approval":"approved","task_id":3,"status":"open","summary":"Three","version":1,"details":"","shared_requirements":[],"requirements":[],"examples":null,"criteria":[],"session_checks":null,"checks":null,"claim":null,"block_reason":null,"unmet_prerequisites":[],"handoff":null}`
		if n == 3 {
			result = strings.Replace(result, stepSession, other, 1)
		}
		if n == 4 {
			result = strings.Replace(result, `"task_id":3`, `"task_id":4`, 1)
		}
		if n == 6 {
			result = strings.Replace(result, `"claim":null`, `"claim":{}`, 1)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"jsonrpc":"2.0","id":` + string(request.ID) + `,"result":` + result + `}`))
	}))
	defer server.Close()
	for i, session := range []string{stepSession, other, stepSession, other, stepSession, other} {
		got, err := rpc.GetTaskShow(t.Context(), server.URL+"/rpc", credential, session, 3)
		if i < 2 && (err != nil || got.SessionID != session) || i >= 2 && err == nil || i >= 2 && i != 4 && !errors.Is(err, rpc.ErrProtocol) {
			t.Fatal(i, got, err)
		}
	}
	if calls.Load() != 6 {
		t.Fatal(calls.Load())
	}
}

func TestQuerySnapshot(t *testing.T) {
	t.Parallel()
	writes, db := stepServer(t, time.Now)
	reads := queryServer(db)
	before := db.Stats()
	start := make(chan struct{})
	done := make(chan string, 1)
	go func() {
		<-start
		defer close(done)
		for i := 1; i <= 16; i++ {
			doc := strings.Replace(planThree, "Goal", "Odd", 1)
			if i%2 == 0 {
				doc = strings.Replace(planThree, "Goal", "Even", 1)
			}
			reply, diagnostic := snapshotCall(writes, db, i, "plan.import", doc)
			var result struct{ Result rpc.PlanRevision }
			if json.Unmarshal(reply.Body.Bytes(), &result) != nil || result.Result.Revision != int64(i) ||
				result.Result.ActiveRevision != int64(i-1) || !strings.Contains(reply.Body.String(), `"approval":"pending"`) {
				done <- diagnostic
				return
			}
			params, _ := json.Marshal(rpc.PlanDecisionParams{SessionID: stepSession, Revision: int64(i)})
			reply, diagnostic = snapshotCall(writes, db, i, "plan.approve", string(params))
			result.Result = rpc.PlanRevision{}
			if json.Unmarshal(reply.Body.Bytes(), &result) != nil || result.Result.Revision != int64(i) ||
				result.Result.ActiveRevision != 0 || !strings.Contains(reply.Body.String(), `"approval":"approved"`) {
				done <- diagnostic
				return
			}
		}
	}()
	close(start)
	for i := 1; i <= 32; i++ {
		for _, method := range []string{"session.status", "session.next"} {
			reply, diagnostic := snapshotCall(reads, db, i, method, querySession)
			var result struct {
				Result struct {
					rpc.SessionNext
					Workflow rpc.Workflow
				}
			}
			if err := json.Unmarshal(reply.Body.Bytes(), &result); err != nil {
				t.Fatal(diagnostic)
			}
			next := result.Result.SessionNext
			if method == "session.status" {
				w := result.Result.Workflow
				next.Revision, next.Approval, next.Total, next.Action = w.Revision, w.Approval, w.Total, w.Stage
				next.Draft = w.Draft
			}
			// Status reports the original issue goal. Next uses the active plan
			// when there is one, even while the following draft is pending.
			goal := "goal"
			if method == "session.next" && next.Revision != nil {
				goal = "Even"
				if *next.Revision%2 == 1 {
					goal = "Odd"
				}
			}
			if next.Goal != goal {
				t.Fatal(diagnostic)
			}
			if next.Revision == nil {
				if next.Action != "import" || next.Total != 0 || next.Approval != nil || next.Draft != nil {
					t.Fatal(diagnostic)
				}
				continue
			}
			revision := *next.Revision
			if revision < 1 || revision > 16 || next.Approval == nil || next.Total != 2 ||
				*next.Approval == "approved" && next.Action != "start" ||
				*next.Approval == "pending" && next.Action != "approve" ||
				*next.Approval != "pending" && *next.Approval != "approved" {
				t.Fatal(diagnostic)
			}
			if draft := next.Draft; draft != nil && (*next.Approval != "approved" || draft.Approval != "pending" || draft.Revision != revision+1 || draft.Revision > 16) {
				t.Fatal(diagnostic)
			}
		}
	}
	if got := <-done; got != "" {
		t.Fatal(got)
	}
	if err := snapshotInvocations(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	after := db.Stats()
	t.Logf("96 finished invocations, pool_waits=%d pool_wait=%s", after.WaitCount-before.WaitCount, after.WaitDuration-before.WaitDuration)
}

func TestLongTaskRecommendation(t *testing.T) {
	writes, db := stepServer(t, time.Now)
	reads := queryServer(db)
	// Cross the 1024-byte reason boundary while preserving the complete summary.
	title := "Three " + strings.Repeat("<", 2048)
	doc := strings.Replace(planThree, "Three", title, 1)
	if got := sendStep(writes, "plan.import", doc).Body.String(); !strings.Contains(got, `"revision":1`) {
		t.Fatal(got)
	}
	if got := sendStep(writes, "plan.approve", decisionOne).Body.String(); !strings.Contains(got, `"approval":"approved"`) {
		t.Fatal(got)
	}
	check := func(action, verb string) {
		t.Helper()
		reply := sendStep(reads, "session.next", querySession)
		var payload struct{ Result rpc.SessionNext }
		if reply.Code != http.StatusOK || json.Unmarshal(reply.Body.Bytes(), &payload) != nil {
			t.Fatalf("%s: HTTP %d", action, reply.Code)
		}
		next := payload.Result
		if next.Action != action || next.TaskID == nil || *next.TaskID != 3 || next.Summary == nil || *next.Summary != title || next.Reason != verb+" #3 "+title[:1024]+"…" {
			t.Fatalf("%s: unexpected task recommendation, reason length %d", action, len(next.Reason))
		}
	}
	check("start", "Start")
	if _, err := db.Exec("INSERT INTO task_handoffs(session_id, task_id, reporter, done, remaining, decisions, uncertainties) VALUES (?,3,'Ada','[]','[]','[]','[]')", stepSession); err != nil {
		t.Fatal(err)
	}
	check("resume", "Resume")
	if got := sendStep(writes, "task.start", claimThree).Body.String(); !strings.Contains(got, `"step_id":1`) {
		t.Fatal(got)
	}
	check("continue", "Continue")
}

func TestRecommendationUTF8Bounds(t *testing.T) {
	writes, db := stepServer(t, time.Now)
	reads := queryServer(db)
	if got := sendStep(writes, "plan.import", planFour).Body.String(); !strings.Contains(got, `"revision":1`) {
		t.Fatal(got)
	}
	check := func(next, status string) {
		t.Helper()
		var action struct{ Result rpc.SessionNext }
		var report struct{ Result rpc.SessionStatus }
		if err := json.Unmarshal(sendStep(reads, "session.next", querySession).Body.Bytes(), &action); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(sendStep(reads, "session.status", querySession).Body.Bytes(), &report); err != nil {
			t.Fatal(err)
		}
		if action.Result.Reason != next || report.Result.Workflow.Reason != status {
			t.Fatalf("next %d bytes, status %d bytes, want %d and %d", len(action.Result.Reason), len(report.Result.Workflow.Reason), len(next), len(status))
		}
	}
	const prefix = "Correct revision 1. "
	for _, tc := range []struct{ feedback, next, status string }{
		{strings.Repeat("x", 1001) + "界", strings.Repeat("x", 1001) + "界", strings.Repeat("x", 1001) + "界"},
		{strings.Repeat("x", 1002) + "界", strings.Repeat("x", 1002) + "界", strings.Repeat("x", 1002) + "…"},
		{strings.Repeat("x", 1021) + "界", strings.Repeat("x", 1021) + "界", strings.Repeat("x", 1004) + "…"},
		{strings.Repeat("x", 1023) + "界", strings.Repeat("x", 1023) + "…", strings.Repeat("x", 1004) + "…"},
	} {
		params := strings.Replace(rejectOne, "Specify which occurrence stays selected.", tc.feedback, 1)
		if got := sendStep(writes, "plan.reject", params).Body.String(); !strings.Contains(got, `"approval":"rejected"`) {
			t.Fatal(got)
		}
		check(prefix+tc.next, prefix+tc.status)
	}
	if got := sendStep(writes, "plan.approve", decisionOne).Body.String(); !strings.Contains(got, `"approval":"approved"`) {
		t.Fatal(got)
	}
	for _, tc := range []struct{ reason, excerpt string }{
		{strings.Repeat("x", 157) + "界", strings.Repeat("x", 157) + "界"},
		{strings.Repeat("x", 159) + "界", strings.Repeat("x", 159) + "…"},
	} {
		if _, err := db.Exec("INSERT OR REPLACE INTO task_blocks VALUES (?,4,?)", stepSession, tc.reason); err != nil {
			t.Fatal(err)
		}
		want := "Blocked. #4 " + tc.excerpt + ". See task-show for details"
		check(want, want)
	}
}

func TestQueryRequiredValues(t *testing.T) {
	writes, db := stepServer(t, time.Now)
	reads := queryServer(db)
	if got := sendStep(writes, "plan.import", planThree).Body.String(); !strings.Contains(got, `"revision":1`) {
		t.Fatal(got)
	}
	for _, tc := range []struct {
		method string
		fields []string
	}{
		{"session.next", []string{`"completed":0`, `"total":2`}},
		{"session.status", []string{`"completed":0`, `"total":2`, `"blocked":0`}},
		{"task.show", []string{`"details":""`, `"version":1`}},
	} {
		t.Run(tc.method, func(t *testing.T) {
			for _, field := range append([]string{""}, tc.fields...) {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					var request struct {
						ID     json.RawMessage
						Params json.RawMessage
					}
					if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
						t.Error(err)
						return
					}
					data := sendStep(reads, tc.method, string(request.Params)).Body.String()
					data = strings.Replace(data, `"id":9`, `"id":`+string(request.ID), 1)
					if field != "" {
						if !strings.Contains(data, field) {
							t.Errorf("missing fixture field %s", field)
						}
						key, _, _ := strings.Cut(field, ":")
						data = strings.Replace(data, field, key+":null", 1)
					}
					w.Header().Set("Content-Type", "application/json")
					w.Write([]byte(data))
				}))
				var err error
				switch tc.method {
				case "session.next":
					_, err = rpc.GetSessionNext(t.Context(), server.URL, credential, stepSession)
				case "session.status":
					_, err = rpc.GetSessionStatus(t.Context(), server.URL, credential, stepSession)
				case "task.show":
					_, err = rpc.GetTaskShow(t.Context(), server.URL, credential, stepSession, 3)
				}
				server.Close()
				if field == "" && err != nil || field != "" && !errors.Is(err, rpc.ErrProtocol) {
					t.Errorf("%s: %v", field, err)
				}
			}
		})
	}
}
