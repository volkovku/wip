package rpc_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

const verifyPrefix = `{"session_id":"` + stepSession + `","report":`

func TestSessionVerify(t *testing.T) {
	server, db := stepServer(t, time.Now)
	reads := queryServer(db)
	call := func(method, params string, parts ...string) string {
		t.Helper()
		got := sendStep(server, method, params).Body.String()
		for _, part := range parts {
			if !strings.Contains(got, part) {
				t.Fatal(got)
			}
		}
		return got
	}
	seed := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	check := func(stage string) rpc.Workflow {
		t.Helper()
		var status struct{ Result rpc.SessionStatus }
		var next struct{ Result rpc.SessionNext }
		response := sendStep(reads, "session.status", querySession)
		if err := json.Unmarshal(response.Body.Bytes(), &status); err != nil {
			t.Fatal(response.Code, err)
		}
		if err := json.Unmarshal(sendStep(reads, "session.next", querySession).Body.Bytes(), &next); err != nil {
			t.Fatal(err)
		}
		w := status.Result.Workflow
		if w.Stage != stage || w.Stage != next.Result.Action {
			t.Fatal(w, next)
		}
		return w
	}
	verify := func(report string) string { return verifyPrefix + report + "}" }
	reject := func(params string, code int) {
		t.Helper()
		if got := call("session.verify", params); !hasErrorCode(got, code) {
			t.Fatal(got)
		}
	}
	reject(verify(checkInput), rpc.CodePlanNotFound)
	call("plan.import", planThree, `"revision":1`)
	call("session.verify", verify(checkInput), `"outcome":"failed"`)
	check("approve")
	call("plan.reject", rejectOne, `"approval":"rejected"`)
	call("session.verify", verify(checkInput), `"outcome":"failed"`)
	check("correct")
	call("plan.approve", decisionOne, `"approval":"approved"`)
	seed("UPDATE tasks SET state='closed'")
	check("review")
	doc := strings.Replace(planThree, "## Task", `## Checks\n1. go test\n   ./...\n2. go test  ./...\n3. **Review**\n## Task`, 1)
	call("plan.import", doc, `"revision":2`)
	check("review")
	report := strings.Replace(checkInput, `"revision":1`, `"revision":2`, 1)
	reject(verify(report), rpc.CodeStaleRevision)
	reject(verify(strings.Replace(report, `"revision":2`, `"revision":3`, 1)), rpc.CodeStaleRevision)
	for _, arg := range []string{`"actor":"Ada"`, `"task_id":3`, `"if_version":1`} {
		reject(verifyPrefix+report+","+arg+"}", rpc.CodeInvalidParams)
	}
	call("plan.approve", strings.Replace(decisionOne, ":1", ":2", 1), `"approval":"approved"`)
	reject(verify(checkInput), rpc.CodeStaleRevision)
	check("start")
	call("task.done", claimThree, `"revision":2`)
	call("task.done", strings.Replace(claimThree, ":3", ":4", 1), `"revision":2`)
	if got := check("verify"); len(got.LatestReports) != 0 {
		t.Fatal(got)
	}
	call("session.verify", verify(report), `"outcome":"failed"`)
	pass := strings.Replace(report, "failed", "passed", 1)
	for _, name := range []string{"go vet ./...", "Review", "GO TEST ./...", "**Review**"} {
		call("session.verify", verify(strings.Replace(pass, "go test ./...", name, 1)), `"outcome":"passed"`)
	}
	check("verify")
	seed("INSERT INTO session_pauses VALUES (?,NULL)", stepSession)
	call("session.verify", verify(strings.Replace(pass, "go test ./...", `  go test\t./...  `, 1)), `"outcome":"passed"`)
	check("session-resume")
	seed("DELETE FROM session_pauses")
	if got := check("review"); len(got.LatestReports) != 5 || got.LatestReports[0].Name != "  go test\t./...  " {
		t.Fatal(got)
	}
	call("session.verify", verify(strings.Replace(pass, "passed", "invalidated", 1)), `"outcome":"invalidated"`)
	check("verify")
	seed("UPDATE sessions SET finished_at=last_activity_at")
	reject(verify(pass), rpc.CodeScopeClosed)
	check("finished")
}

func TestSessionReportBudget(t *testing.T) {
	server, db := stepServer(t, time.Now)
	sendStep(server, "plan.import", strings.Replace(planThree, "## Task", `## Checks\n- go test ./...\n## Task`, 1))
	sendStep(server, "plan.approve", decisionOne)
	if _, err := db.Exec("UPDATE tasks SET state='closed'"); err != nil {
		t.Fatal(err)
	}
	write := func(report string) {
		t.Helper()
		if got := sendStep(server, "session.verify", verifyPrefix+report+"}").Body.String(); !strings.Contains(got, `"event_id":`) {
			t.Fatal(len(got), got[:min(100, len(got))])
		}
	}
	write(checkInput)
	for _, name := range []string{strings.Repeat("x", 700), strings.Repeat("<", 1200), "newest"} {
		write(strings.Replace(checkInput, "go test ./...", name, 1))
	}
	read := func(stage string) rpc.Workflow {
		t.Helper()
		var status struct{ Result rpc.SessionStatus }
		reply := sendStep(server, "session.status", querySession)
		if err := json.Unmarshal(reply.Body.Bytes(), &status); err != nil {
			t.Fatal(reply.Code, err)
		}
		w := status.Result.Workflow
		if !strings.Contains(reply.Body.String(), "session-history") || w.Stage != stage || w.OmittedReports != 2 || len(w.LatestReports) != 2 || w.LatestReports[0].Name != "newest" || w.LatestReports[1].Name != strings.Repeat("<", 1200) {
			t.Fatal(w.Stage, w.OmittedReports, len(w.LatestReports))
		}
		if got := sendStep(queryServer(db), "session.next", querySession).Body.String(); !strings.Contains(got, `"action":"`+stage+`"`) {
			t.Fatal(got)
		}
		return w
	}
	read("verify")
	if _, err := db.Exec("INSERT INTO session_pauses VALUES (?,?)", stepSession, strings.Repeat("<", 1400)); err != nil {
		t.Fatal(err)
	}
	var status struct{ Result rpc.SessionStatus }
	reply := sendStep(server, "session.status", querySession)
	if err := json.Unmarshal(reply.Body.Bytes(), &status); err != nil || status.Result.Workflow.OmittedReports != 3 || len(status.Result.Workflow.LatestReports) != 1 {
		t.Fatal(reply.Code, err, status.Result.Workflow.OmittedReports)
	}
}
func TestSessionCheckListItems(t *testing.T) {
	for _, test := range []struct{ list, name string }{
		{"- go test\n- go vet", "go vet"},
		{"- go test\n-\n  go vet", "go vet"},
		{"- go test\n- > go vet", "> go vet"},
		{"- go test\n- ```\n  go vet\n  ```", "``` go vet ```"},
		{"- go test\n- go vet\n  - extra", "go vet - extra"},
		{"1. go test\n2. go\n   vet", "go vet"},
	} {
		t.Run(test.name, func(t *testing.T) {
			server, db := stepServer(t, time.Now)
			call := func(method, params, part string) string {
				t.Helper()
				got := sendStep(server, method, params).Body.String()
				if !strings.Contains(got, part) {
					t.Fatal(got)
				}
				return got
			}
			doc := strings.Replace(planThree, "## Task", `## Checks\n`+strings.ReplaceAll(test.list, "\n", `\n`)+`\n## Task`, 1)
			call("plan.import", doc, `"revision":1`)
			call("plan.approve", decisionOne, `"approval":"approved"`)
			if _, err := db.Exec("UPDATE tasks SET state='closed'"); err != nil {
				t.Fatal(err)
			}
			var exported struct{ Result rpc.PlanExportResult }
			if err := json.Unmarshal([]byte(call("plan.export", querySession, `"markdown"`)), &exported); err != nil || !strings.Contains(exported.Result.Markdown, test.list) {
				t.Fatal(exported, err)
			}
			for _, name := range []string{"go test", test.name} {
				report := strings.Replace(strings.Replace(checkInput, "failed", "passed", 1), "go test ./...", name, 1)
				call("session.verify", verifyPrefix+report+"}", `"outcome":"passed"`)
			}
			if got := sendStep(queryServer(db), "session.next", querySession).Body.String(); !strings.Contains(got, `"action":"review"`) {
				t.Errorf("%q: %s", test.list, got)
			}
		})
	}
}
func TestSessionBlankCheckName(t *testing.T) {
	server, db := stepServer(t, time.Now)
	call := func(method, params, part string) string {
		t.Helper()
		got := sendStep(server, method, params).Body.String()
		if !strings.Contains(got, part) {
			t.Fatal(got)
		}
		return got
	}
	call("plan.import", `{"session_id":"`+stepSession+`","markdown":"# Goal\n## Implementation\n- [x] Done"}`, `"revision":1`)
	call("plan.import", `{"session_id":"`+stepSession+`","markdown":"# Goal\n## Checks\n- go test\n- \u00a0\n## Task 1 Done"}`, `"revision":2`)
	call("plan.approve", strings.Replace(decisionOne, ":1", ":2", 1), `"approval":"approved"`)
	call("task.done", strings.Replace(claimThree, ":3", ":1", 1), `"revision":2`)
	var exported struct{ Result rpc.PlanExportResult }
	if err := json.Unmarshal([]byte(call("plan.export", querySession, `"markdown"`)), &exported); err != nil || !strings.Contains(exported.Result.Markdown, "- go test\n- \u00a0\n") {
		t.Fatal(exported, err)
	}
	reads := queryServer(db)
	check := func(stage string) {
		t.Helper()
		status := sendStep(reads, "session.status", querySession).Body.String()
		next := sendStep(reads, "session.next", querySession).Body.String()
		if !strings.Contains(status, `"completed":1,"total":1`) || !strings.Contains(status, `"stage":"`+stage+`"`) || !strings.Contains(next, `"action":"`+stage+`"`) {
			t.Fatal(status, next)
		}
	}
	check("verify")
	report := strings.NewReplacer(`"revision":1`, `"revision":2`, "go test ./...", "go test", "failed", "passed").Replace(checkInput)
	call("session.verify", verifyPrefix+report+"}", `"outcome":"passed"`)
	check("review")
}
