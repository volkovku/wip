package rpc_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
	"github.com/volkovku/wip/internal/server/store"
)

func TestPlanValidationLocations(t *testing.T) {
	_, db := stepServer(t, time.Now)
	handler := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{
		ImportPlan: store.ImportPlan(db, time.Now), ValidatePlan: store.ValidatePlan(db),
	})
	for _, tc := range []struct {
		body, location, remedy, importMessage string
		code                                  int
	}{
		{"## Task 2 Again", "Task 2", "unique ID", "Duplicate plan ID", rpc.CodeDuplicatePlanID},
		{"### Checks\nplain text", "Task 2 Checks", "list", "Invalid plan Markdown", rpc.CodeInvalidPlan},
		{"### Requires\n- 9", "Task 2 Requires", "correct", "Dependency task not found", rpc.CodeTaskNotFound},
		{"### Requires\n- 2", "Task 2 Requires", "remove", "task cannot require itself", rpc.CodeInvalidDependency},
		{"### Criterion 5\nFirst\n### Criterion 5\nSecond", "Criterion 5", "unique ID", "Duplicate plan ID", rpc.CodeDuplicatePlanID},
	} {
		params, err := json.Marshal(rpc.PlanImportParams{SessionID: stepSession, Markdown: "# Goal\n## Task 2 Resize\n" + tc.body})
		if err != nil {
			t.Fatal(err)
		}
		for _, method := range []string{"plan.validate", "plan.import"} {
			var reply struct{ Error *rpc.Error }
			raw := sendStep(handler, method, string(params)).Body.String()
			if err := json.Unmarshal([]byte(raw), &reply); err != nil || reply.Error == nil || reply.Error.Code != tc.code {
				t.Fatal(method, raw, err)
			}
			message := reply.Error.Message
			if method == "plan.import" && message != tc.importMessage || method == "plan.validate" && (!strings.Contains(message, tc.location) || !strings.Contains(message, tc.remedy)) {
				t.Fatal(method, message)
			}
		}
	}
}

func TestPlanValidationStoredFields(t *testing.T) {
	_, db := stepServer(t, time.Now)
	handler := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{
		ValidatePlan: store.ValidatePlan(db), ImportPlan: store.ImportPlan(db, time.Now),
	})
	for _, field := range []string{`"markdown":null`, `"markdown":""`, `"markdown":" \t"`, `"markdown":false`, `"revision":1`} {
		params := `{"session_id":"` + stepSession + `",` + field + `}`
		var reply struct{ Error *rpc.Error }
		raw := sendStep(handler, "plan.validate", params).Body.String()
		if err := json.Unmarshal([]byte(raw), &reply); err != nil || reply.Error == nil || reply.Error.Code != rpc.CodeInvalidParams {
			t.Fatal(raw, err)
		}
	}
	if raw := sendStep(handler, "plan.import", planThree).Body.String(); !strings.Contains(raw, `"revision":1`) {
		t.Fatal(raw)
	}
	raw := sendStep(handler, "plan.validate", querySession).Body.String()
	if !strings.Contains(raw, `"revision":1,"approval":"pending","status":"ready"`) {
		t.Fatal(raw)
	}
}

func TestPlanValidationStoredClient(t *testing.T) {
	const prefix = `{"session_id":"` + stepSession + `","project_id":"ader","status":"ready","tasks":[{"task_id":1,"summary":"One","criteria":[],"checks":[],"requires":[2]}],"session_checks":[]`
	for _, suffix := range []string{
		`,"revision":3,"approval":"pending"}`,
		`,"revision":3,"approval":"approved","active_revision":2}`,
		`,"revision":3,"approval":"discarded","active_revision":2}`,
		`,"revision":3,"approval":"pending","unknown":true}`,
		`,"revision":0,"approval":"pending"}`,
		`}`,
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req struct {
				ID     json.RawMessage
				Params map[string]any
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Params) != 1 || req.Params["session_id"] != stepSession {
				t.Error(req, err)
			}
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"jsonrpc":"2.0","id":` + string(req.ID) + `,"result":` + prefix + suffix + `}`))
		}))
		_, err := rpc.ValidatePlan(t.Context(), server.URL+"/rpc", credential, rpc.PlanValidationParams{SessionID: stepSession})
		server.Close()
		if !errors.Is(err, rpc.ErrProtocol) {
			t.Error(suffix, err)
		}
	}
}

func TestPlanValidationDraftRemoval(t *testing.T) {
	_, db := stepServer(t, time.Now)
	handler := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{
		ImportPlan: store.ImportPlan(db, time.Now), EditPlan: store.EditPlan(db, time.Now),
		ApprovePlan: store.ApprovePlan(db, time.Now), ValidatePlan: store.ValidatePlan(db),
		StartStep: store.StartStep(db, time.Now), FinishStep: store.FinishStep(db, time.Now),
		TrackQuery: store.TrackQuery(db, time.Now), History: store.History(db), Status: store.SessionStatus(db),
	})
	call := func(method, params, want string) string {
		t.Helper()
		raw := sendStep(handler, method, params).Body.String()
		if !strings.Contains(raw, want) {
			t.Fatalf("%s: %s", method, raw)
		}
		return raw
	}
	const original = `{"session_id":"` + stepSession + `","markdown":"# Goal\n## Task 4 Reader\n## Task 5 Resize"}`
	const candidate = `{"session_id":"` + stepSession + `","markdown":"# Goal\n## Task 4 Reader"}`
	const approval = `{"session_id":"` + stepSession + `","revision":2}`
	call("plan.import", original, `"revision":1`)
	call("plan.approve", decisionOne, `"approval":"approved"`)
	call("task.delete", `{"session_id":"`+stepSession+`","task_id":5}`, `"revision":2`)
	ready := call("plan.validate", querySession, `"revision":2,"approval":"pending","active_revision":1,"status":"ready"`)
	call("step.start", `{"session_id":"`+stepSession+`","task_id":5,"name":"Investigation"}`, `"step_id":1`)
	history := call("session.history", querySession, `"events"`)
	status := call("session.status", querySession, `"workflow"`)
	for _, params := range []string{candidate, querySession} {
		raw := call("plan.validate", params, "Task 5. Keep the active task")
		if !hasErrorCode(raw, rpc.CodeActiveTask) {
			t.Fatal(raw)
		}
	}
	if raw := call("plan.approve", approval, "unfinished step"); !hasErrorCode(raw, rpc.CodeActiveTask) {
		t.Fatal(raw)
	}
	if history != call("session.history", querySession, `"events"`) || status != call("session.status", querySession, `"workflow"`) {
		t.Fatal("the rejected operations changed workflow state")
	}
	call("step.finish", `{"session_id":"`+stepSession+`","step_id":1,"outcome":"succeeded"}`, `"task_id":5`)
	if got := call("plan.validate", querySession, `"status":"ready"`); got != ready {
		t.Fatal(got)
	}
	call("plan.approve", approval, `"approval":"approved"`)

	var outcomes []string
	for _, row := range trackedCalls(t, handler, querySession).Rows {
		if row.Command == "plan-validate" {
			outcomes = append(outcomes, row.Outcome)
		}
	}
	if strings.Join(outcomes, ",") != "succeeded,rejected,rejected,succeeded" {
		t.Fatal(outcomes)
	}
}

func TestPlanValidationLargeCriterionHeading(t *testing.T) {
	_, db := stepServer(t, time.Now)
	handler := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{
		ValidatePlan: store.ValidatePlan(db), ImportPlan: store.ImportPlan(db, time.Now),
	})
	source := "# Goal\n## Acceptance criteria\n### " + strings.Repeat("x", 100<<10) + "\n" +
		strings.Repeat("- Repeat\n", 90) + "## Implementation\n- [ ] Prepare"
	params, err := json.Marshal(rpc.PlanImportParams{SessionID: stepSession, Markdown: source})
	if err != nil {
		t.Fatal(err)
	}
	if raw := sendStep(handler, "plan.import", string(params)).Body.String(); !strings.Contains(raw, `"revision":1`) {
		t.Fatal(raw)
	}
	if got := sendStep(handler, "plan.validate", querySession).Body.String(); !hasErrorCode(got, rpc.CodePlanTooLarge) {
		t.Fatalf("unexpected validation response, %d bytes", len(got))
	}
}

func TestPlanValidationGroupedHeadingBudget(t *testing.T) {
	_, db := stepServer(t, time.Now)
	handler := rpc.Handler(endpoint, credential, func() {}, rpc.SessionMethods{
		ValidatePlan: store.ValidatePlan(db), ImportPlan: store.ImportPlan(db, time.Now), EditPlan: store.EditPlan(db, time.Now),
	})
	// This fixture would expand to 48 MiB if every sibling copied the parent.
	source := "# Goal\n## Acceptance criteria\n### " + strings.Repeat("x", 128<<10) + "\n" +
		strings.Repeat("#### Group\n- Repeat\n", 384) + "## Implementation\n- [ ] Prepare"
	params, err := json.Marshal(rpc.PlanImportParams{SessionID: stepSession, Markdown: source})
	if err != nil {
		t.Fatal(err)
	}
	if raw := sendStep(handler, "plan.import", string(params)).Body.String(); !strings.Contains(raw, `"revision":1`) {
		t.Fatal(raw)
	}
	check := func(method, params string) string {
		t.Helper()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		raw := sendStep(handler, method, params).Body.String()
		runtime.ReadMemStats(&after)
		if delta := after.TotalAlloc - before.TotalAlloc; delta > 40<<20 {
			t.Fatalf("%s allocated %d bytes for a single request", method, delta)
		}
		return raw
	}
	if got := check("plan.validate", querySession); !hasErrorCode(got, rpc.CodePlanTooLarge) || strings.Contains(got, "unmapped_items") {
		t.Fatal(got)
	}
	if got := check("criterion.map", `{"session_id":"`+stepSession+`","revision":1,"item":384,"task_id":1}`); !strings.Contains(got, `"criterion_id":1`) || !strings.Contains(got, `"revision":2`) {
		t.Fatal(got)
	}
}
