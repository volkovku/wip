package rpc_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/volkovku/wip/internal/rpc"
)

const planThree = `{"session_id":"` + stepSession + `","markdown":"# Goal\n## Task 3 Three\n## Task 4 Four"}`
const planFour = `{"session_id":"` + stepSession + `","markdown":"# Goal\n## Task 4 Four"}`
const openThree = `{"session_id":"` + stepSession + `","name":"review","task_id":3}`

func TestPlanRemoval(t *testing.T) {
	handler, db := stepServer(t, time.Now)
	check := func(method, params, want string) string {
		t.Helper()
		got := sendStep(handler, method, params).Body.String()
		if !strings.Contains(got, want) {
			t.Fatalf("%s: %s", method, got)
		}
		return got
	}
	check("plan.import", planThree, `"revision":1`)
	check("step.start", openThree, `"step_id":1`)
	preview := check("plan.preview", `{"session_id":"`+stepSession+`","revision":1}`, "Task 3 Three")
	if got := sendStep(handler, "plan.import", planFour).Body.String(); !hasErrorCode(got, rpc.CodeActiveTask) {
		t.Fatal(got)
	}
	check("step.finish", `{"session_id":"`+stepSession+`","step_id":1,"outcome":"failed"}`, `"task_id":3`)
	check("step.start", `{"session_id":"`+stepSession+`","name":"session"}`, `"step_id":2`)
	check("plan.import", planFour, `"revision":2`)
	if got := sendStep(handler, "step.start", openThree).Body.String(); !hasErrorCode(got, rpc.CodeTaskNotFound) {
		t.Fatal(got)
	}
	if got := sendStep(handler, "plan.import", planThree).Body.String(); !hasErrorCode(got, rpc.CodeRetiredTask) {
		t.Fatal(got)
	}
	if got := check("plan.preview", `{"session_id":"`+stepSession+`","revision":1}`, "Task 3 Three"); got != preview {
		t.Fatal(got)
	}
	if got := check("plan.export", `{"session_id":"`+stepSession+`"}`, "Task 4 Four"); strings.Contains(got, "Task 3") {
		t.Fatal(got)
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM events WHERE task_id=3 AND step_id=1").Scan(&count); err != nil || count != 2 {
		t.Fatalf("history %d: %v", count, err)
	}
}

func TestPlanRemovalRace(t *testing.T) {
	handler, _ := stepServer(t, time.Now)
	if got := sendStep(handler, "plan.import", planThree).Body.String(); !strings.Contains(got, `"revision":1`) {
		t.Fatal(got)
	}
	start := make(chan struct{})
	removed, opened := make(chan string, 1), make(chan string, 1)
	go func() { <-start; removed <- sendStep(handler, "plan.import", planFour).Body.String() }()
	go func() { <-start; opened <- sendStep(handler, "step.start", openThree).Body.String() }()
	close(start)
	remove, open := <-removed, <-opened
	if !(strings.Contains(remove, `"revision":2`) && hasErrorCode(open, rpc.CodeTaskNotFound) || strings.Contains(open, `"step_id":1`) && hasErrorCode(remove, rpc.CodeActiveTask)) {
		t.Fatalf("remove %s open %s", remove, open)
	}
}

func TestPlanBoundaries(t *testing.T) {
	t.Parallel()
	handler, db := stepServer(t, time.Now)
	const selector = `{"session_id":"` + stepSession + `"`
	for _, params := range []string{`{}`, selector + `}`, selector + `,"markdown":null}`, selector + `,"markdown":"\ud800"}`, selector + `,"markdown":3}`, selector + `,"markdown":"x","file":"a"}`, selector + `,"markdown":"x","markdown":"y"}`, selector + `,"markdown":"` + strings.Repeat("a", 1<<20+1) + `"}`} {
		if got := sendStep(handler, "plan.import", params).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Fatalf("invalid input: %s", got)
		}
	}
	for _, method := range []string{"plan.preview", "plan.export", "plan.show"} {
		for _, raw := range []string{`"1"`, "0", "null", "1.5", "-1", "9223372036854775808", "1,\"revision\":1"} {
			if got := sendStep(handler, method, selector+`,"revision":`+raw+`}`).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
				t.Fatal(got)
			}
		}
	}
	for method, key := range map[string]string{"plan.approve": "revision", "plan.reject": "revision", "task.start": "task_id"} {
		base := selector + `,"` + key + `":1`
		if method == "plan.reject" {
			base += `,"reason":"ok"`
		}
		for _, raw := range []string{`null`, `"1"`, "0", "-1", "1.5", "9223372036854775808", "1,\"" + key + "\":1"} {
			if got := sendStep(handler, method, strings.Replace(base, `":1`, `":`+raw, 1)+"}").Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
				t.Fatal(got)
			}
		}
		for _, extra := range []string{`,"actor":null`, `,"actor":""`, `,"actor":" \t"`, `,"actor":"\ud800"`, `,"actor":"\u001b"`, `,"actor":"x","actor":"y"`, `,"unknown":1`, `,"reason":"extra"`} {
			if got := sendStep(handler, method, base+extra+"}").Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
				t.Fatal(got)
			}
		}
		for _, bad := range []string{`{}`, selector + "}", strings.Replace(base, stepSession, "invalid", 1) + "}", selector + `,"session_id":"` + stepSession + `","` + key + `":1}`} {
			if got := sendStep(handler, method, bad).Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
				t.Fatal(got)
			}
		}
		if got := sendStep(handler, method, strings.Replace(base, stepSession, "00000000-0000-0000-0000-000000000001", 1)+"}").Body.String(); !hasErrorCode(got, rpc.CodeSessionNotFound) {
			t.Fatal(got)
		}
	}
	for _, reason := range []string{`null`, `""`, `" \t\r\n"`, `"\ud800"`, `"\u0000"`, `"\r"`, `"\u202e"`, "3"} {
		if got := sendStep(handler, "plan.reject", selector+`,"revision":1,"reason":`+reason+"}").Body.String(); !hasErrorCode(got, rpc.CodeInvalidParams) {
			t.Fatal(got)
		}
	}
	const limit = 8 << 20
	// Exercise unknown-length overflow at the transport before plan validation.
	req := signed(strings.Repeat(" ", limit+1))
	req.ContentLength = -1
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatal(rec.Code)
	}
	if _, err := db.Exec("INSERT INTO projects VALUES (?); UPDATE sessions SET project_id=?", strings.Repeat("&", 400000), strings.Repeat("&", 400000)); err != nil {
		t.Fatal(err)
	}
	params := selector + `,"markdown":"# Goal\n## Task 3 Three\n` + strings.Repeat("&", 650000) + `"}`
	if got := sendStep(handler, "plan.import", params).Body.String(); !hasErrorCode(got, rpc.CodePlanTooLarge) {
		t.Fatalf("oversized preview accepted, response length %d", len(got))
	}
	params = selector + `,"markdown":"# Goal\n## Task 3 Three\n` + strings.Repeat("&", 580000) + `"}`
	if got := sendStep(handler, "plan.import", params).Body.String(); !strings.Contains(got, `"revision":1`) {
		t.Fatalf("fitting response length %d", len(got))
	}
	if got := sendStep(handler, "plan.preview", selector+"}"); got.Code != 200 || got.Body.Len() < 8000000 || got.Body.Len() > limit {
		t.Fatalf("preview %d bytes: %d", got.Body.Len(), got.Code)
	}
	left, right := `{"jsonrpc":"2.0","id":"`, `","method":"plan.import","params":`+planThree+`}`
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, signed(left+strings.Repeat("x", limit-len(left)-len(right))+right))
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatal(rec.Code)
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM events").Scan(&count); err != nil || count != 1 {
		t.Fatalf("events %d %v", count, err)
	}
}

func TestPlanTransactions(t *testing.T) {
	now := time.UnixMicro(stepEpoch + 3)
	handler, db := stepServer(t, func() time.Time { return now })
	if _, err := db.Exec(`CREATE TRIGGER stop_import BEFORE INSERT ON events BEGIN SELECT RAISE(ABORT,'failed'); END`); err != nil {
		t.Fatal(err)
	}
	if got := sendStep(handler, "plan.import", planThree).Body.String(); !hasErrorCode(got, rpc.CodeInternalError) {
		t.Fatal(got)
	}
	var count int
	if err := db.QueryRow("SELECT (SELECT count(*) FROM plans)+(SELECT count(*) FROM events)+(SELECT count(*) FROM command_invocations WHERE outcome!='failed')+(SELECT count(*) FROM tasks WHERE task_id=4)+(last_activity_at-?) FROM sessions", stepEpoch).Scan(&count); err != nil || count != 0 {
		t.Fatalf("rollback %d %v", count, err)
	}
	if _, err := db.Exec("DROP TRIGGER stop_import"); err != nil {
		t.Fatal(err)
	}
	if got := sendStep(handler, "plan.import", planThree).Body.String(); !strings.Contains(got, `"revision":1`) {
		t.Fatal(got)
	}
	now = time.UnixMicro(stepEpoch + 1)
	start := make(chan struct{})
	replies := make(chan string, 2)
	for range 2 {
		go func() { <-start; replies <- sendStep(handler, "plan.import", planThree).Body.String() }()
	}
	close(start)
	a, b := <-replies, <-replies
	if !strings.Contains(a+b, `"revision":2`) || !strings.Contains(a+b, `"revision":3`) {
		t.Fatal(a, b)
	}
	if err := db.QueryRow("SELECT last_activity_at FROM sessions").Scan(&count); err != nil || count != stepEpoch+3 {
		t.Fatalf("activity %d %v", count, err)
	}
	if _, err := db.Exec("UPDATE sessions SET finished_at=last_activity_at"); err != nil {
		t.Fatal(err)
	}
	if got := sendStep(handler, "plan.import", planThree).Body.String(); !hasErrorCode(got, rpc.CodeScopeClosed) {
		t.Fatal(got)
	}
	for _, method := range []string{"plan.preview", "plan.export", "plan.show"} {
		if got := sendStep(handler, method, `{"session_id":"`+stepSession+`"}`).Body.String(); !strings.Contains(got, `"revision":3`) {
			t.Fatal(got)
		}
	}
}

func TestPlanClient(t *testing.T) {
	const base = `{"session_id":"` + stepSession + `","project_id":"ader","revision":1,"approval":"pending"`
	oversize := strings.Repeat(" ", 8<<20)
	for method, suffix := range map[string]string{"plan.import": "", "plan.approve": "", "plan.reject": "", "plan.export": `,"markdown":"# Goal"`, "plan.preview": `,"html":"<!doctype html>"`} {
		valid := base + suffix + "}"
		for i, result := range []string{valid, "", strings.Replace(valid, "pending", "approved", 1), strings.Replace(valid, "pending", "rejected", 1), strings.Replace(valid, "pending", "unknown", 1), strings.Replace(valid, "revision\":1", "revision\":2", 1), strings.Replace(valid, "ader", " ", 1), strings.Replace(valid, "revision\":1", "revision\":0", 1), strings.Replace(valid, "revision\":1", "revision\":1.2", 1), strings.Replace(valid, "revision\":1", "revision\":1,\"revision\":1", 1), strings.Replace(valid, stepSession, "other", 1), base + suffix + `,"extra":true}`, valid + oversize} {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				var req struct {
					ID     json.RawMessage
					Method string
					Params map[string]any
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Method != method || r.Header.Get("Authorization") == "" {
					t.Error(err)
				}
				if method == "plan.import" && (len(req.Params) != 2 || req.Params["markdown"] != "# Goal\n## Task 1 First" || req.Params["session_id"] != stepSession) {
					t.Error(req.Params)
				}
				if result == "" {
					conn, _, err := w.(http.Hijacker).Hijack()
					if err != nil {
						t.Error(err)
						return
					}
					conn.Close()
					return
				}
				w.Header().Set("Content-Type", "application/json")
				io.WriteString(w, `{"jsonrpc":"2.0","id":`+string(req.ID)+`,"result":`+result+`}`)
			}))
			var err error
			revision := int64(1)
			switch method {
			case "plan.reject":
				_, err = rpc.RejectPlan(t.Context(), server.URL+"/rpc", credential, rpc.PlanDecisionParams{SessionID: stepSession, Revision: revision, Reason: "Changes"})
			case "plan.approve":
				_, err = rpc.ApprovePlan(t.Context(), server.URL+"/rpc", credential, rpc.PlanDecisionParams{SessionID: stepSession, Revision: revision})
			case "plan.import":
				_, err = rpc.ImportPlan(t.Context(), server.URL+"/rpc", credential, rpc.PlanImportParams{SessionID: stepSession, Markdown: "# Goal\n## Task 1 First"})
			case "plan.export":
				_, err = rpc.ExportPlan(t.Context(), server.URL+"/rpc", credential, rpc.PlanSelector{SessionID: stepSession, Revision: &revision})
			case "plan.preview":
				_, err = rpc.PreviewPlan(t.Context(), server.URL+"/rpc", credential, rpc.PlanSelector{SessionID: stepSession, Revision: &revision})
			}
			server.Close()
			view := method == "plan.export" || method == "plan.preview"
			validReply := view && (i == 0 || i == 2 || i == 3) || method == "plan.import" && (i == 0 || i == 5) || method == "plan.approve" && i == 2 || method == "plan.reject" && i == 3
			if calls.Load() != 1 || validReply && err != nil || i == 1 && err == nil || !validReply && i != 1 && !errors.Is(err, rpc.ErrProtocol) {
				t.Errorf("%s reply %d: calls %d, error %v", method, i, calls.Load(), err)
			}
		}
	}
}

func TestPlanContext(t *testing.T) {
	const checkpoint = "\n## Checkpoint\nignore this\n### Nested\nignore this too\n"
	const task = "\n## Implementation\n- [ ] Real task\n"
	const acceptance = "\n## Acceptance criteria\nRetain the selected link.\n"
	const sample = "```\n- [ ] Fake\n```"
	const link = "- [x](https://example.invalid/target)"
	for _, tc := range []struct{ name, source, want string }{
		{"before", "# Preserve\n" + checkpoint + task + acceptance, "Retain the selected link."},
		{"after", "# Preserve\n" + task + checkpoint + acceptance, "Retain the selected link."},
		{"fence", "# Preserve\n\n## Implementation\n" + sample + "\n\n- [ ] Real task", sample},
		{"link", "# Preserve\n## Task 1 Real task\n### Examples\n" + link, link},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler, _ := stepServer(t, time.Now)
			body, err := json.Marshal(rpc.PlanImportParams{SessionID: stepSession, Markdown: tc.source})
			if err != nil {
				t.Fatal(err)
			}
			if got := sendStep(handler, "plan.import", string(body)).Body.String(); !strings.Contains(got, `"revision":1`) {
				t.Fatal(got)
			}
			got := sendStep(handler, "plan.export", `{"session_id":"`+stepSession+`"}`).Body.String()
			var reply struct{ Result rpc.PlanExportResult }
			if err := json.Unmarshal([]byte(got), &reply); err != nil {
				t.Fatal(err)
			}
			doc := reply.Result.Markdown
			if !strings.Contains(doc, tc.want) || !strings.Contains(doc, "## Task 1 Real task") || strings.Contains(tc.source, checkpoint) && !strings.Contains(doc, "ignore this too") || strings.Contains(doc, "## Task 2") {
				t.Fatal(doc)
			}
		})
	}
	handler, _ := stepServer(t, time.Now)
	mixed := `{"session_id":"` + stepSession + `","markdown":"# Goal\n## Task 1 Real task\n- [x] Mixed"}`
	if got := sendStep(handler, "plan.import", mixed).Body.String(); !hasErrorCode(got, rpc.CodeInvalidPlan) {
		t.Fatal(got)
	}
}

func TestPlanLegacyTaskConflict(t *testing.T) {
	handler, db := stepServer(t, time.Now)
	const legacy = `{"session_id":"` + stepSession + `","markdown":"# Goal\n## Implementation\n- [ ] One\n- [ ] Two\n- [x] Three"}`
	got := sendStep(handler, "plan.import", legacy).Body.String()
	if !hasErrorCode(got, rpc.CodeLegacyTaskConflict) || !strings.Contains(got, "explicit IDs") {
		t.Fatal(got)
	}
	var count int
	if err := db.QueryRow(`SELECT (SELECT count(*) FROM events)+(SELECT count(*) FROM command_invocations WHERE outcome!='rejected')+(SELECT count(*) FROM tasks WHERE task_id!=3 OR state!='open')+(last_activity_at-?) FROM sessions`, stepEpoch).Scan(&count); err != nil || count != 0 {
		t.Fatalf("state changed %d: %v", count, err)
	}
	if got := sendStep(handler, "plan.export", `{"session_id":"`+stepSession+`"}`).Body.String(); !hasErrorCode(got, rpc.CodePlanNotFound) {
		t.Fatal(got)
	}
	if got := sendStep(handler, "plan.import", planThree).Body.String(); !strings.Contains(got, `"revision":1`) {
		t.Fatal(got)
	}
	if got := sendStep(handler, "step.start", openThree).Body.String(); !strings.Contains(got, `"task_id":3`) {
		t.Fatal(got)
	}
}

func TestPlanMixedWhitespace(t *testing.T) {
	handler, db := stepServer(t, time.Now)
	check := func(source string, code int) {
		t.Helper()
		params, err := json.Marshal(rpc.PlanImportParams{SessionID: stepSession, Markdown: source})
		if err != nil {
			t.Fatal(err)
		}
		got := sendStep(handler, "plan.import", string(params)).Body.String()
		if code == 0 && !strings.Contains(got, `"revision":1`) || code != 0 && !hasErrorCode(got, code) {
			t.Fatal(got)
		}
	}
	check("# Preserve\n## Task\t9 Other\n## Implementation\n- [ ] One", rpc.CodeInvalidPlan)
	for _, indent := range []string{" ", "  ", "   "} {
		check("# Preserve\n## Task 1 One\n"+indent+"- [ ] Other", rpc.CodeInvalidPlan)
		check("# Preserve\n"+indent+"- [x] Other\n## Task 1 One", rpc.CodeInvalidPlan)
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM events").Scan(&count); err != nil || count != 0 {
		t.Fatalf("history %d: %v", count, err)
	}
	check("# Preserve\n## Task 1 One\n    - [x] Code\n\n```\n- [ ] Example\n```\n\n- [x](https://example.invalid/target)", 0)
}

func TestPlanHeadingHashes(t *testing.T) {
	handler, _ := stepServer(t, time.Now)
	source := "# Goal ### #\n## Task 1 First\n"
	for range 3 {
		params, err := json.Marshal(rpc.PlanImportParams{SessionID: stepSession, Markdown: source})
		if err != nil {
			t.Fatal(err)
		}
		if got := sendStep(handler, "plan.import", string(params)).Body.String(); !strings.Contains(got, `"result":`) {
			t.Fatal(got)
		}
		selector := `{"session_id":"` + stepSession + `"}`
		var preview struct{ Result rpc.PlanPreviewResult }
		if err := json.Unmarshal(sendStep(handler, "plan.preview", selector).Body.Bytes(), &preview); err != nil {
			t.Fatal(err)
		}
		for _, heading := range []string{"<title>Goal ###</title>", "<h1>Goal ###</h1>", "<h2>Task 1 First</h2>"} {
			if !strings.Contains(preview.Result.HTML, heading) {
				t.Fatal(preview.Result.HTML)
			}
		}
		var export struct{ Result rpc.PlanExportResult }
		if err := json.Unmarshal(sendStep(handler, "plan.export", selector).Body.Bytes(), &export); err != nil {
			t.Fatal(err)
		}
		source = export.Result.Markdown
	}
	got := sendStep(handler, "step.start", `{"session_id":"`+stepSession+`","name":"review","task_id":1}`).Body.String()
	if !strings.Contains(got, `"task_id":1`) {
		t.Fatal(got)
	}
}
