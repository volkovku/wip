package rpc_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

func TestSessionContextViewProtocol(t *testing.T) {
	writes, db := stepServer(t, time.Now)
	old := queryServer(db)
	handler := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{Context: store.SessionContext(db), ContextView: store.SessionContextView(db)})
	for _, view := range []string{`null`, `""`, `3`, `"TASK"`, `"task","task_id":0`, `"task","other":null`} {
		params := strings.TrimSuffix(querySession, "}") + `,"view":` + view + "}"
		if raw := sendStep(handler, "session.context", params).Body.String(); !hasErrorCode(raw, rpc.CodeInvalidParams) {
			t.Fatal(raw)
		}
	}
	params := strings.TrimSuffix(querySession, "}") + `,"view":"task"}`
	if reply := sendStep(old, "session.context", params).Body.String(); !hasErrorCode(reply, rpc.CodeMethodNotFound) {
		t.Fatal(reply)
	}
	if reply := sendStep(handler, "session.context", querySession).Body.String(); reply != sendStep(old, "session.context", querySession).Body.String() || strings.Contains(reply, `"view"`) {
		t.Fatal(reply)
	}
	sendStep(writes, "plan.import", planThree)
	sendStep(writes, "plan.approve", decisionOne)
	reply := sendStep(handler, "session.context", params)
	var body struct{ Result json.RawMessage }
	if err := json.Unmarshal(reply.Body.Bytes(), &body); err != nil || !strings.Contains(string(body.Result), `"contract"`) {
		t.Fatal(reply.Body.String())
	}
	var response map[string]any
	if err := json.Unmarshal(body.Result, &response); err != nil {
		t.Fatal(err)
	}
	view := response["view"].(map[string]any)
	contract := view["contract"].(map[string]any)
	reject := func() {
		t.Helper()
		raw, err := json.Marshal(response)
		if err != nil {
			t.Fatal(err)
		}
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var request struct{ ID json.RawMessage }
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Error(err)
			}
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"jsonrpc":"2.0","id":` + string(request.ID) + `,"result":` + string(raw) + `}`))
		}))
		defer server.Close()
		if _, err := rpc.GetSessionContextView(t.Context(), server.URL, credential, stepSession, nil, "task"); err != rpc.ErrProtocol {
			t.Fatal(string(raw), err)
		}
	}
	for _, key := range []string{"task_id", "revision", "checks", "details", "requirements", "handoff"} {
		saved := contract[key]
		delete(contract, key)
		reject()
		contract[key] = saved
	}
	contract["revision"] = 55
	reject()
	contract["revision"] = 1
	contract["task_id"] = 55
	reject()
	contract["task_id"] = response["task"].(map[string]any)["task_id"]
	contract["details"] = strings.Repeat("<", 3000)
	reject()
	contract["details"] = ""
	view["omitted"] = map[string]int{"details": -1}
	reject()
	delete(view, "omitted")
	task := response["task"].(map[string]any)
	task["unmet_prerequisites"] = []int64{1}
	task["omitted_prerequisites"] = 1
	contract["unmet_prerequisites"] = []int64{1, 2}
	contract["requires"] = []int64{1, 2}
	reject()
	delete(response, "view")
	reject()
}

func TestSessionContextReviewProtocol(t *testing.T) {
	revision := int64(1)
	approval := "approved"
	target := int64(3)
	attempt := &rpc.ReviewAttempt{StepID: 4, Actor: "review", StartedAt: "2026-01-01T10:00:00Z"}
	result := rpc.SessionContext{
		QueryIdentity: rpc.QueryIdentity{StartResult: rpc.StartResult{SessionID: stepSession, ProjectID: "reader"}, Revision: &revision, Approval: &approval},
		State:         "open", Branch: "demo", WorkingTree: "/missing", Goal: "Reader", Completed: 1, Total: 3, Action: "task-review", Actor: "reviewer", Reason: "Review", TaskID: &target, ReviewTaskID: 5,
		Claims: []rpc.ContextClaim{}, Blockers: []rpc.ContextBlock{},
		Task: &rpc.ContextTask{TaskSummary: rpc.TaskSummary{TaskID: 5, Summary: "Focus", Status: "active", ReviewTask: true, ReviewTarget: 3, ReviewAttempt: attempt}, Version: 12, UnmetPrerequisites: []int64{}},
		View: &rpc.ContextView{Review: &rpc.ContextReview{Revision: 1, Target: 3, RequestID: 9, Current: true, Source: &rpc.Source{Revision: "base", Digest: "A"}, Round: &rpc.ContextMarker{TaskID: 5, Summary: "Focus", Status: "active", Attempt: &rpc.ReviewAttempt{StepID: 4, Actor: "review", StartedAt: attempt.StartedAt}}, Findings: []rpc.ContextFinding{}, Verification: []int64{}}},
	}
	check := func(id *int64, want error) {
		t.Helper()
		raw, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var request struct{ ID json.RawMessage }
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Error(err)
			}
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"jsonrpc":"2.0","id":` + string(request.ID) + `,"result":` + string(raw) + `}`))
		}))
		defer server.Close()
		if _, err := rpc.GetSessionContextView(t.Context(), server.URL, credential, stepSession, id, "review"); err != want {
			t.Fatal(string(raw), err)
		}
	}
	check(nil, nil)
	review := result.View.Review
	review.Target = 6
	check(nil, rpc.ErrProtocol)
	review.Target = 3
	review.Round.Attempt.StepID = 8
	check(nil, rpc.ErrProtocol)
	review.Round.Attempt.StepID = 4
	review.Round.Attempt.Actor = "tdd"
	check(nil, rpc.ErrProtocol)
	review.Round.Attempt.Actor = "review"
	result.Task.TaskSummary = rpc.TaskSummary{TaskID: 1, Summary: "Other", Status: "open"}
	check(&result.Task.TaskID, nil)
	review.Target = 6
	check(&result.Task.TaskID, rpc.ErrProtocol)
}
