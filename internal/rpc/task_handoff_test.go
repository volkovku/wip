package rpc_test

import (
	"bytes"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

const reportJSON = `{"reporter":"Ada","done":["first","second"],"remaining":[],"decisions":[],"uncertainties":[]}`

func TestTaskHandoffRPC(t *testing.T) {
	server, db := stepServer(t, time.Now)
	check := func(method, params, part string) {
		t.Helper()
		got := sendStep(server, method, params).Body.String()
		if !strings.Contains(got, part) {
			t.Fatal(got)
		}
	}
	check("plan.import", planThree, `"revision":1`)
	const prefix = `{"session_id":"` + stepSession + `","task_id":3,"report":`
	for _, bad := range []string{"null", "[]", `{}`, strings.Replace(reportJSON, `"reporter":"Ada"`, `"reporter":" "`, 1), strings.Replace(reportJSON, `"reporter":"Ada"`, `"reporter":"\ud800"`, 1), strings.Replace(reportJSON, `"remaining":[]`, `"remaining":null`, 1), strings.Replace(reportJSON, `"remaining":[]`, `"remaining":[null]`, 1), strings.Replace(reportJSON, `"remaining":[]`, `"remaining":[false]`, 1), strings.Replace(reportJSON, `"remaining":[]`, `"remaining":["\u001b"]`, 1), strings.Replace(reportJSON, `"remaining":[]`, `"remaining":["\u202e"]`, 1), strings.Replace(reportJSON, `"remaining":[]`, `"remaining":[],"remaining":[]`, 1), strings.Replace(reportJSON, `"remaining":[]`, `"unknown":[]`, 1), strings.TrimSuffix(reportJSON, "}") + `,"extra":[]}`} {
		if got := sendStep(server, "task.handoff", prefix+bad+"}").Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Fatal(got)
		}
	}
	if _, err := db.Exec("INSERT INTO session_pauses VALUES (?,NULL)", stepSession); err != nil {
		t.Fatal(err)
	}
	check("task.handoff", prefix+reportJSON+`,"if_version":1}`, `"revision":1,"version":2`)
	check("task.show", claimThree, `"handoff":`+reportJSON)
	for _, params := range []string{prefix + reportJSON + `,"actor":"other"}`, prefix + reportJSON + `,"if_version":null}`} {
		if got := sendStep(server, "task.handoff", params).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Fatal(got)
		}
	}
	if got := sendStep(server, "task.handoff", prefix+reportJSON+`,"if_version":1}`).Body.String(); !hasErrorCode(got, rpc.CodeStaleTask) {
		t.Fatal(got)
	}
	huge := strings.Replace(reportJSON, "first", strings.Repeat("<", 1400000), 1)
	if got := sendStep(server, "task.handoff", prefix+huge+"}").Body.String(); !hasErrorCode(got, rpc.CodeTaskTooLarge) {
		t.Fatal(len(got), got[:min(200, len(got))])
	}
	check("task.show", claimThree, `"handoff":`+reportJSON)
}

func TestHandoffDisplayBoundary(t *testing.T) {
	t.Parallel()
	now := time.UnixMicro(stepEpoch)
	server, _ := stepServer(t, func() time.Time { return now })
	check := func(method, params, part string) string {
		t.Helper()
		got := sendStep(server, method, params).Body.String()
		if !strings.Contains(got, part) {
			t.Fatal(method, len(got), got[:min(200, len(got))])
		}
		return got
	}
	check("plan.import", planThree, `"revision":1`)
	handoff := func(size int) string {
		// Each escaped less-than sign consumes six response bytes. Keep the
		// exact public boundary while reducing input and database traffic.
		text := strings.Repeat("<", size/6) + strings.Repeat("x", size%6)
		report := strings.Replace(reportJSON, "first", text, 1)
		return sendStep(server, "task.handoff", strings.TrimSuffix(claimThree, "}")+`,"report":`+report+"}").Body.String()
	}
	show := func() []byte {
		t.Helper()
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, signed(`{"jsonrpc":"2.0","id":"`+stepSession+`","method":"task.show","params":`+claimThree+"}"))
		if rec.Code != 200 {
			t.Fatal(rec.Code)
		}
		return rec.Body.Bytes()
	}
	if got := handoff(1); !strings.Contains(got, `"version":2`) {
		t.Fatal(got)
	}
	// The pending display would fit exactly, but the next approval is longer.
	exact := 1 + (8 << 20) - len(show())
	if got := handoff(exact); !hasErrorCode(got, rpc.CodeTaskTooLarge) {
		t.Fatal("pending display accepted", got)
	}
	// Leave room for the historical events while forcing a larger claim.
	if got := handoff(exact - 1024); !strings.Contains(got, `"version":3`) {
		t.Fatal(got)
	}
	check("plan.approve", decisionOne, `"approval":"approved"`)
	before := show()
	if len(before) != (8<<20)-1023 {
		t.Fatal(len(before))
	}
	status := check("session.status", querySession, `"last_activity_at"`)
	history := check("session.history", querySession, `"event_id":4`)
	now = now.Add(time.Second)
	body := strings.Repeat("x", 2048)
	for method, params := range map[string]string{
		"task.edit":       strings.TrimSuffix(claimThree, "}") + `,"details":"` + body + `"}`,
		"requirement.add": strings.TrimSuffix(querySession, "}") + `,"text":"` + body + `"}`,
	} {
		if got := sendStep(server, method, params).Body.String(); !hasErrorCode(got, rpc.CodeTaskTooLarge) {
			t.Fatal(method, got)
		}
		if status != check("session.status", querySession, `"last_activity_at"`) || history != check("session.history", querySession, `"event_id":4`) {
			t.Fatal(method, "changed workflow")
		}
	}
	edits := check("session.history", strings.TrimSuffix(querySession, "}")+`,"commands":true}`, `"task-edit":1`)
	if !strings.Contains(edits, `"requirement-add":1`) || !strings.Contains(edits, `"command":"task-edit","origin":"server","outcome":"rejected"`) || !strings.Contains(edits, `"command":"requirement-add","origin":"server","outcome":"rejected"`) {
		t.Fatal(edits)
	}
	// Compare the complete 8 MiB detail after all rejected writes. The status
	// and history above still check each rejection independently.
	actor := strings.Repeat("A", 1024)
	if got := sendStep(server, "task.start", strings.TrimSuffix(claimThree, "}")+`,"actor":"`+actor+`"}`).Body.String(); !hasErrorCode(got, rpc.CodeTaskTooLarge) {
		t.Fatal(got)
	}
	if !bytes.Equal(before, show()) || status != check("session.status", querySession, `"last_activity_at"`) || history != check("session.history", querySession, `"event_id":4`) {
		t.Fatal("claim changed workflow")
	}
	calls := check("session.history", strings.TrimSuffix(claimThree, "}")+`,"commands":true}`, `"task-start":1`)
	if !strings.Contains(calls, `"command":"task-start","actor_id":"`+actor+`","origin":"server","outcome":"rejected"`) {
		t.Fatal(calls)
	}
	if got := handoff(1); !strings.Contains(got, `"version":5`) {
		t.Fatal(got)
	}
	check("task.start", claimThree, `"step_id":1`)
	check("step.finish", `{"session_id":"`+stepSession+`","step_id":1,"outcome":"failed"}`, `"outcome":"failed"`)
	// A replacement import may precede a large live handoff. Approval must
	// check the projected detail against that new handoff and roll back.
	check("plan.import", strings.Replace(planThree, "Three", "Three\\n"+body, 1), `"revision":2`)
	if got := handoff(exact - 1024); !strings.Contains(got, `"revision":1`) {
		t.Fatal(got)
	}
	before = show()
	if got := sendStep(server, "plan.approve", strings.Replace(decisionOne, ":1", ":2", 1)).Body.String(); !hasErrorCode(got, rpc.CodeTaskTooLarge) {
		t.Fatal(got)
	}
	if !bytes.Equal(before, show()) {
		t.Fatal("failed activation changed the active task")
	}
}
