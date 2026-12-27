package rpc_test

import (
	"github.com/volkovku/wip/internal/rpc"
	"strings"
	"testing"
	"time"
)

func TestPlanEditRPC(t *testing.T) {
	server, _ := stepServer(t, time.Now)
	const params = `{"session_id":"` + stepSession + `","goal":"Resize","description":"Keep selection"}`
	if got := sendStep(server, "plan.edit", params).Body.String(); !strings.Contains(got, `"revision":1,"approval":"pending"`) {
		t.Fatal(got)
	}
	if got := sendStep(server, "session.history", `{"session_id":"`+stepSession+`"}`).Body.String(); !strings.Contains(got, `"kind":"plan-edited"`) {
		t.Fatal(got)
	}
	if got := sendStep(server, "session.history", `{"session_id":"`+stepSession+`","commands":true}`).Body.String(); !strings.Contains(got, `"command":"plan-edit"`) || !strings.Contains(got, `"succeeded":2`) || strings.Contains(got, "Keep selection") {
		t.Fatal(got)
	}
}

func TestPlanEditInvalidFields(t *testing.T) {
	server, _ := stepServer(t, time.Now)
	const session = `{"session_id":"` + stepSession + `"`
	for _, fields := range []string{"", `,"goal":" "`, `,"goal":"First\nSecond"`, `,"goal":null`, `,"description":null`, `,"goal":"One","summary":"Extra"`, `,"goal":"One","task_id":3`, `,"goal":"One","other":true`, `,"goal":"One","description":"\u0000"`} {
		if got := sendStep(server, "plan.edit", session+fields+"}").Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Fatal(got)
		}
	}
	if got := sendStep(server, "task.add", session+`,"summary":"One","goal":"Extra"}`).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
		t.Fatal(got)
	}
	if got := sendStep(server, "plan.edit", session+`,"goal":"First"}`).Body.String(); !strings.Contains(got, `"revision":1`) {
		t.Fatal(got)
	}
	if got := sendStep(server, "session.history", session+`,"commands":true}`).Body.String(); !strings.Contains(got, `"rejected":10`) || !strings.Contains(got, `"succeeded":1`) || strings.Contains(got, "Extra") {
		t.Fatal(got)
	}
}
