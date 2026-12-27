package rpc_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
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
