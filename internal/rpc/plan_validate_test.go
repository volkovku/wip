package rpc_test

import (
	"encoding/json"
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
