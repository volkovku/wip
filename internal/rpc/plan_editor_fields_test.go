package rpc_test

import (
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

// A field valid on another editor command must not be silently ignored.
// This matters when an agent submits a change to the wrong resource.
func TestPlanEditorRejectsMixedFields(t *testing.T) {
	server, _ := stepServer(t, time.Now)
	const session = `{"session_id":"` + stepSession + `"`
	history := func() string {
		return sendStep(server, "session.history", session+"}").Body.String()
	}
	before := history()
	for _, tc := range []struct{ method, fields string }{
		{"plan.edit", `"goal":"Read","name":"Build"`},
		{"plan.edit", `"description":"Scope","new_name":"Build"`},
		{"plan.edit", `"goal":"Read","example_id":1`},
		{"check.add", `"name":"Build","goal":"Read"`},
		{"check.edit", `"name":"Build","new_name":"Run","example_id":1`},
		{"check.delete", `"name":"Build","description":"Scope"`},
		{"example.add", `"task_id":3,"text":"First","name":"Build"`},
		{"example.edit", `"example_id":1,"text":"Second","goal":"Read"`},
		{"example.delete", `"example_id":1,"new_name":"Build"`},
		{"criterion.edit", `"criterion_id":1,"text":"Pass","example_id":1`},
		{"task.add", `"summary":"Title","description":"Scope"`},
	} {
		got := sendStep(server, tc.method, session+","+tc.fields+"}").Body.String()
		if !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Errorf("%s with %s: %s", tc.method, tc.fields, got)
		}
	}
	if history() != before {
		t.Fatal("mixed editor parameters changed the session")
	}
}
